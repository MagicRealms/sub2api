package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Pinned public documents only. Never follow a link supplied by an administrator
// or automatically publish numbers scraped from a document.
var bookFeeds = map[string]string{
	"deepseek": "https://api-docs.deepseek.com/zh-cn/quick_start/pricing/",
	"kimi":     "https://platform.kimi.com/docs/pricing/chat",
	"glm":      "https://docs.bigmodel.cn/cn/guide/start/pricing",
}

func parseBookFeed(provider, body string) (map[string]BookRates, error) {
	result := make(map[string]BookRates)
	invalid := errors.New("无法核对官网价表或单位")
	n := func(s string) float64 {
		a, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return -1
		}
		return a
	}
	text := func(s string) string {
		return strings.Join(strings.Fields(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, " ")), " ")
	}
	switch provider {
	case "deepseek":
		t := text(body)
		if !strings.Contains(t, "deepseek-flash (1) deepseek-v4-pro") && !strings.Contains(t, "deepseek-flash deepseek-v4-pro") {
			return nil, invalid
		}
		cells := regexp.MustCompile(`空闲时段 ([0-9.]+)元 ([0-9.]+)元 高峰时段 ([0-9.]+)元 ([0-9.]+)元`).FindAllStringSubmatch(t, -1)
		if len(cells) != 3 || !strings.Contains(t, "缓存命中） 空闲时段") || !strings.Contains(t, "缓存未命中） 空闲时段") || !strings.Contains(t, "百万tokens输出 空闲时段") {
			return nil, invalid
		}
		for i, model := range []string{"deepseek-v4.1-flash", "deepseek-v4-pro"} {
			for _, row := range cells {
				if n(row[i+1])*2 != n(row[i+3]) {
					return nil, invalid
				}
			}
			result[model] = BookRates{Input: n(cells[1][i+1]), Output: n(cells[2][i+1]), Read: n(cells[0][i+1])}
		}
		for _, id := range []string{"deepseek-flash", "deepseek-v4-flash", "deepseek-v4-flash-vision", "deepseek-v4-flash-vision-exp"} {
			result[id] = result["deepseek-v4.1-flash"]
		}
	case "glm":
		if !strings.Contains(text(body), "输入单价（元/百万 Tokens） 输出单价（元/百万 Tokens） 缓存存储（元/百万 Tokens/小时） 缓存命中（元/百万 Tokens）") {
			return nil, invalid
		}
		for _, row := range strings.Split(body, "</tr>") {
			fields := strings.Fields(text(row))
			if len(fields) < 6 || !strings.HasPrefix(fields[0], "GLM-5") || fields[4] != "限时免费" {
				continue
			}
			id := bookName(fields[0])
			if bookModelName.MatchString(id) {
				result[id] = BookRates{Input: n(fields[2]), Output: n(fields[3]), Read: n(fields[5])}
			}
		}
		if _, ok := result["glm-5.4"]; !ok {
			return nil, invalid
		}
	case "kimi":
		if !strings.Contains(body, "缓存写入（5min）") || !strings.Contains(body, "缓存写入（1h）") {
			return nil, invalid
		}
		for _, row := range regexp.MustCompile("children:\x60(kimi-k3[a-z0-9.-]*)\x60[}][)],([^]]{1,220})[]]").FindAllStringSubmatch(body, -1) {
			prices := regexp.MustCompile(`¥([0-9.]+) / MTok`).FindAllStringSubmatch(row[2], -1)
			if len(prices) != 5 {
				continue
			}
			result[row[1]] = BookRates{n(prices[0][1]), n(prices[1][1]), n(prices[2][1]), n(prices[3][1]), n(prices[4][1])}
		}
		if _, ok := result["kimi-k3.2-flash"]; !ok {
			return nil, invalid
		}
	}
	if len(result) == 0 {
		return nil, invalid
	}
	for _, r := range result {
		if !r.valid() || r.Input == 0 || r.Output == 0 {
			return nil, invalid
		}
	}
	return result, nil
}

func fetchBookFeed(ctx context.Context, id string) (map[string]BookRates, error) {
	client := http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bookFeeds[id], nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer closeBookResource(res.Body)
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("定价来源返回 %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if err != nil || len(data) >= 3<<20 {
		return nil, errors.New("官网响应异常")
	}
	return parseBookFeed(id, string(data))
}
func (b *PriceBook) Sync(ctx context.Context) error {
	if !b.syncMu.TryLock() {
		return errors.New("正在同步，请稍后重试")
	}
	defer b.syncMu.Unlock()
	if time.Since(b.lastSync) < time.Minute {
		return errors.New("请在一分钟后再次同步")
	}
	b.lastSync = time.Now()
	for id := range bookFeeds {
		rates, err := fetchBookFeed(ctx, id)
		if err != nil {
			_, err = b.db.ExecContext(ctx, "INSERT INTO billing_price_references(provider,failed_at) VALUES ($1,now()) ON CONFLICT(provider) DO UPDATE SET failed_at=now()", id)
		} else {
			buf, _ := json.Marshal(rates)
			_, err = b.db.ExecContext(ctx, "INSERT INTO billing_price_references(provider,rates,fetched_at) VALUES($1,$2,now()) ON CONFLICT(provider) DO UPDATE SET rates=excluded.rates, fetched_at=now(),failed_at=NULL", id, string(buf))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

type priceReference struct {
	Provider string               `json:"provider"`
	URL      string               `json:"url"`
	Fetched  *time.Time           `json:"fetched"`
	Failed   *time.Time           `json:"failed"`
	Rates    map[string]BookRates `json:"rates"`
}

func (b *PriceBook) references(ctx context.Context) ([]priceReference, error) {
	rows, err := b.db.QueryContext(ctx, "SELECT provider,rates,fetched_at,failed_at FROM billing_price_references ORDER BY provider")
	if err != nil {
		return nil, err
	}
	defer closeBookResource(rows)
	out := []priceReference{}
	for rows.Next() {
		var ref priceReference
		var buf []byte
		if err = rows.Scan(&ref.Provider, &buf, &ref.Fetched, &ref.Failed); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(buf, &ref.Rates); err != nil {
			return nil, err
		}
		ref.URL = bookFeeds[ref.Provider]
		out = append(out, ref)
	}
	return out, rows.Err()
}
func differs(r, p BookRates) bool {
	for _, v := range []float64{r.Input - p.Input, r.Output - p.Output, r.Read - p.Read, r.Write - p.Write, r.Hour - p.Hour} {
		if math.Abs(v) > 1e-8 {
			return true
		}
	}
	return false
}
