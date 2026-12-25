package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// Values are per million tokens in the approved nominal billing currency.
// An explicit zero is different from a field missing from an imported tariff.
type BookRates struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
	Read   float64 `json:"read"`
	Write  float64 `json:"write"`
	Hour   float64 `json:"hour"`
}

// Cache fields may intentionally be zero. Omitting one must not silently
// change an existing charge to zero during a full-card replacement.
func (r *BookRates) UnmarshalJSON(raw []byte) error {
	var values map[string]*float64
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	if len(values) != 5 {
		return errors.New("需要五项完整单价")
	}
	for k, dst := range map[string]*float64{"input": &r.Input, "output": &r.Output, "read": &r.Read, "write": &r.Write, "hour": &r.Hour} {
		if values[k] == nil {
			return errors.New("缺少单价 " + k)
		}
		*dst = *values[k]
	}
	return nil
}

type BookCard struct {
	Model    string    `json:"model"`
	Aliases  []string  `json:"aliases"`
	Dates    bool      `json:"dates"`
	Currency string    `json:"currency"`
	Rates    BookRates `json:"rates"`
	Peak     string    `json:"peak"`
	Factor   float64   `json:"factor"`
	Free     bool      `json:"free"`
}
type PurchaseRate struct {
	Account int64  `json:"account"`
	Model   string `json:"model"`
	// Without a custom rate the factor applies to the nominal price before customer discounts.
	Rates    *BookRates `json:"rates,omitempty"`
	Factor   float64    `json:"factor"`
	Currency string     `json:"currency"`
}
type BookConfig struct {
	Cards     []BookCard     `json:"cards"`
	Costs     []PurchaseRate `json:"costs"`
	Protected []string       `json:"protected"`
}
type PriceVersion struct {
	ID      int64      `json:"id"`
	At      time.Time  `json:"at"`
	Actor   int64      `json:"actor"`
	Reason  string     `json:"reason"`
	Config  BookConfig `json:"config"`
	index   map[string]*BookCard
	windows map[string][][2]int
}
type priceHistory struct{ versions []*PriceVersion }
type PriceBook struct {
	db       *sql.DB
	billing  *BillingService
	history  atomic.Pointer[priceHistory]
	mu       sync.Mutex
	risks    atomic.Pointer[[]string]
	noteMu   sync.Mutex
	notes    map[string]time.Time
	resolver atomic.Pointer[ModelPricingResolver]
	syncMu   sync.Mutex
	lastSync time.Time
}

var bookModelName = regexp.MustCompile(`^[a-z0-9][a-z0-9_./:+-]{0,159}$`)
var bookWindow = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]-([01][0-9]|2[0-3]):[0-5][0-9]$`)
var bookZone = time.FixedZone("CST", 8*3600)

const deepSeekHours = "09:00-12:00,14:00-18:00"

func bookName(n string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(n)), "models/")
}
func (r BookRates) valid() bool {
	for _, n := range []float64{r.Input, r.Output, r.Read, r.Write, r.Hour} {
		if n < 0 || n > 1e7 || math.IsNaN(n) {
			return false
		}
	}
	return true
}
func (v *PriceVersion) prepare() error {
	v.index = make(map[string]*BookCard)
	v.windows = make(map[string][][2]int)
	if len(v.Config.Cards) > 2000 || len(v.Config.Costs) > 5000 || len(v.Config.Protected) > 100 {
		return errors.New("定价条目过多")
	}
	for _, prefix := range v.Config.Protected {
		if !bookModelName.MatchString(prefix) || !strings.HasSuffix(prefix, "-") {
			return errors.New("受保护系列前缀须以连字符结尾")
		}
	}
	for i := range v.Config.Cards {
		c := &v.Config.Cards[i]
		if (c.Currency != "CNY" && c.Currency != "USD") || !c.Rates.valid() || c.Factor < 1 || c.Factor > 100 || len(c.Aliases) > 100 ||
			(c.Free && c.Rates != (BookRates{})) || (!c.Free && (c.Rates.Input <= 0 || c.Rates.Output <= 0)) {
			return fmt.Errorf("%s 的币种、倍率或单价无效，免费需明确勾选", c.Model)
		}
		for _, n := range append([]string{c.Model}, c.Aliases...) {
			if !bookModelName.MatchString(n) || v.index[n] != nil || bookName(n) != n {
				return fmt.Errorf("重复或无效模型名 %s", n)
			}
			v.index[n] = c
		}
		if c.Peak != "" {
			last := -1
			for _, w := range strings.Split(c.Peak, ",") {
				if !bookWindow.MatchString(w) {
					return errors.New("高峰时段请填写 HH:mm-HH:mm，用英文逗号分隔")
				}
				var a, b, x, y int
				if _, err := fmt.Sscanf(w, "%d:%d-%d:%d", &a, &b, &x, &y); err != nil {
					return err
				}
				start, end := 60*a+b, 60*x+y
				if start < last || end <= start {
					return errors.New("时段必须按顺序排列且不能重叠")
				}
				last = end
				v.windows[c.Model] = append(v.windows[c.Model], [2]int{start, end})
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range v.Config.Costs {
		k := fmt.Sprintf("%d:%s", p.Account, p.Model)
		if seen[k] || p.Account <= 0 || p.Factor <= 0 || p.Factor > 100 || p.Model != "" && !bookModelName.MatchString(p.Model) || (p.Currency != "CNY" && p.Currency != "USD") ||
			(p.Rates != nil && (!p.Rates.valid() || p.Model == "" || p.Rates.Input <= 0 || p.Rates.Output <= 0)) {
			return errors.New("采购价或倍率无效，同账号同模型仅能设置一条")
		}
		seen[k] = true
	}
	return nil
}

// Only accept a valid -MMDD or -YYYYMMDD suffix on an explicitly opted-in
// model. Never strip release numbers, reasoning tiers, Pro or Vision suffixes.
func endsInBookDate(n string) bool {
	if i := strings.LastIndexByte(n, '-'); i >= 0 {
		d := n[i+1:]
		if len(d) == 4 {
			d = "2000" + d
		}
		if len(d) == 8 {
			_, err := time.Parse("20060102", d)
			return err == nil
		}
	}
	return false
}

func (v *PriceVersion) lookup(name string) (*BookCard, bool) {
	n := bookName(name)
	if c := v.index[n]; c != nil {
		return c, true
	}
	if i := strings.LastIndexByte(n, '-'); i > 0 {
		if c := v.index[n[:i]]; c != nil && c.Dates && !endsInBookDate(n[:i]) {
			d := n[i+1:]
			if len(d) == 4 {
				d = "2000" + d
			}
			if len(d) == 8 {
				if _, err := time.Parse("20060102", d); err == nil {
					return c, true
				}
			}
		}
	}
	for _, p := range v.Config.Protected {
		if strings.HasPrefix(n, p) {
			return nil, true
		}
	}
	return nil, false
}
func (v *PriceVersion) peak(c *BookCard, t time.Time) float64 {
	if t.IsZero() {
		t = time.Now()
	}
	t = t.In(bookZone)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return 1
	}
	m := t.Hour()*60 + t.Minute()
	for _, w := range v.windows[c.Model] {
		if m >= w[0] && m < w[1] {
			return c.Factor
		}
	}
	return 1
}
func (b *PriceBook) at(at time.Time) *PriceVersion {
	if b == nil {
		return nil
	}
	h := b.history.Load()
	if h == nil || len(h.versions) == 0 {
		return nil
	}
	for _, v := range h.versions {
		if at.IsZero() || !v.At.After(at) {
			return v
		}
	}
	return h.versions[len(h.versions)-1]
}

func (b *PriceBook) initial() (BookConfig, error) {
	var cfg BookConfig
	path := strings.TrimSpace(b.billing.pricingService.cfg.Pricing.OverrideFile)
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("configured price override unavailable: %w", err)
	}
	if err != nil {
		return cfg, err
	}
	var entries map[string]LiteLLMRawEntry
	if err = json.Unmarshal(data, &entries); err != nil {
		return cfg, err
	}
	for name, p := range entries {
		if p.PricingCurrency != "CNY" {
			continue
		}
		if p.InputCostPerToken == nil || p.OutputCostPerToken == nil || p.CacheReadInputTokenCost == nil {
			return cfg, fmt.Errorf("人民币价卡 %s 不完整", name)
		}
		unit := func(x *float64) float64 {
			if x == nil {
				return 0
			}
			return math.Round(*x*1e14) / 1e8
		}
		c := BookCard{Model: bookName(name), Currency: "CNY", Factor: 1, Rates: BookRates{unit(p.InputCostPerToken), unit(p.OutputCostPerToken), unit(p.CacheReadInputTokenCost), unit(p.CacheCreationInputTokenCost), unit(p.CacheCreationInputTokenCostAbove1hr)}}
		if p.CacheCreationInputTokenCostAbove1hr == nil {
			c.Rates.Hour = c.Rates.Write
		}
		if p.DeepSeekPeakPricingEnabled {
			c.Peak = deepSeekHours
			c.Factor = 2
		}
		cfg.Cards = append(cfg.Cards, c)
	}
	if len(cfg.Cards) == 0 {
		return cfg, nil
	}
	cfg.Protected = []string{"deepseek-", "glm-", "kimi-", "minimax-", "mimo-"}
	// Merge only aliases with identical approved prices. Distinct operator overrides survive.
	for _, name := range []string{"deepseek-v4.1-flash", "deepseek-v4-pro", "deepseek-v4-flash", "deepseek-v4-flash-vision"} {
		var parent *BookCard
		for i := range cfg.Cards {
			if cfg.Cards[i].Model == name {
				parent = &cfg.Cards[i]
				break
			}
		}
		if parent == nil {
			continue
		}
		parent.Dates = true
		if name == "deepseek-v4.1-flash" {
			if _, ok := entries["deepseek-v4-1-flash"]; !ok {
				parent.Aliases = []string{"deepseek-v4-1-flash"}
			}
		}
		for i := range cfg.Cards {
			other := &cfg.Cards[i]
			if other == parent || other.Rates != parent.Rates || other.Peak != parent.Peak || other.Factor != parent.Factor {
				continue
			}
			if (name == "deepseek-v4.1-flash" && (other.Model == "deepseek-v4.1-flash-1017" || other.Model == "deepseek-v4.1-flash-1214" || other.Model == "deepseek-v4-1-flash-1214")) ||
				(name == "deepseek-v4-flash" && other.Model == "deepseek-v4-flash-0731") || (name == "deepseek-v4-pro" && other.Model == "deepseek-v4-pro-0813") {
				parent.Aliases = append(parent.Aliases, other.Model)
				other.Model = ""
			}
		}
		sort.Strings(parent.Aliases)
	}
	cards := cfg.Cards[:0]
	for _, c := range cfg.Cards {
		if c.Model != "" {
			cards = append(cards, c)
		}
	}
	cfg.Cards = cards
	for name, r := range map[string]BookRates{"glm-5.4": {8, 28, 2, 0, 0}, "kimi-k3.2-flash": {2, 8, 0.04, 2, 4}} {
		if _, ok := entries[name]; !ok {
			cfg.Cards = append(cfg.Cards, BookCard{Model: name, Rates: r, Currency: "CNY", Factor: 1})
		}
	}
	sort.Slice(cfg.Cards, func(i, j int) bool { return cfg.Cards[i].Model < cfg.Cards[j].Model })
	return cfg, nil
}

func ProvideBookBilling(cfg *config.Config, p *PricingService, db *sql.DB) (*BillingService, error) {
	s := NewBillingService(cfg, p)
	b := &PriceBook{billing: s, db: db}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := b.reload(ctx); err != nil {
		return nil, err
	}
	if b.at(time.Time{}) == nil {
		c, err := b.initial()
		if err != nil {
			return nil, err
		}
		if _, err = b.Save(ctx, 0, 0, c, "初始价卡", true); err != nil {
			// A second worker may have acquired the first version lock first.
			if b.reload(ctx) != nil || b.at(time.Time{}) == nil {
				return nil, err
			}
		}
	}
	s.Book = b

	return s, nil
}

// A close failure must not mask a query, scan or upstream read error.
func closeBookResource(resource io.Closer) {
	if err := resource.Close(); err != nil {
		slog.Warn("billing.price_book_close", "resource", fmt.Sprintf("%T", resource), "error", err)
	}
}

func (b *PriceBook) reload(ctx context.Context) error {
	// Keep recent revisions so a long stream can settle against its starting tariff.
	rows, err := b.db.QueryContext(ctx, "SELECT id,created_at,actor_id,reason,config FROM billing_price_versions ORDER BY id DESC LIMIT 64")
	if err != nil {
		return err
	}
	defer closeBookResource(rows)
	var h priceHistory
	for rows.Next() {
		v := new(PriceVersion)
		var data []byte
		if err := rows.Scan(&v.ID, &v.At, &v.Actor, &v.Reason, &data); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &v.Config); err != nil {
			return err
		}
		if err := v.prepare(); err != nil {
			return err
		}
		h.versions = append(h.versions, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(h.versions) == 0 && b.history.Load() != nil {
		return errors.New("价格版本表为空，保留上次有效价卡")
	}
	b.history.Store(&h)
	return nil
}
func lowerPrice(old, now BookRates) bool {
	return now.Input < old.Input*.7 || now.Output < old.Output*.7 || now.Read < old.Read*.7 || now.Write < old.Write*.7 || now.Hour < old.Hour*.7
}
func (b *PriceBook) Save(ctx context.Context, actor, expected int64, c BookConfig, reason string, confirmed bool) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := &PriceVersion{Config: c}
	if err := v.prepare(); err != nil {
		return 0, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 240 {
		return 0, errors.New("请填写变更原因，限 240 字")
	}
	if prev := b.at(time.Time{}); prev != nil {
		if len(prev.Config.Cards) > 0 && len(c.Cards) == 0 {
			return 0, errors.New("不能清空全部价卡")
		}
		if !confirmed {
			for n, old := range prev.index {
				cur, _ := v.lookup(n)
				if cur == nil || cur.Currency != old.Currency || lowerPrice(old.Rates, cur.Rates) || cur.Peak != old.Peak || cur.Factor < old.Factor {
					return 0, fmt.Errorf("%s 删除、降价超过 30%%、币种或峰谷变化，请复核并确认", n)
				}
			}
			if strings.Join(c.Protected, ",") != strings.Join(prev.Config.Protected, ",") {
				return 0, errors.New("调整币种保护范围需要复核")
			}
			for _, card := range c.Cards {
				_, protected := v.lookupProtected(card.Model)
				if protected && card.Currency != "CNY" {
					return 0, errors.New("人民币系列设置美元价需确认")
				}
			}
		}
	}
	buf, err := json.Marshal(c)
	if err != nil {
		return 0, err
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.Error("billing.price_book_rollback", "error", err)
		}
	}()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE billing_price_versions IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, err
	}
	var id int64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM billing_price_versions").Scan(&id); err != nil {
		return 0, err
	}
	if id != expected {
		return 0, errors.New("价格版本已更新，请刷新后重新核对")
	}
	if err = tx.QueryRowContext(ctx, "INSERT INTO billing_price_versions(actor_id,reason,config) VALUES ($1,$2,$3) RETURNING id,created_at", actor, reason, string(buf)).Scan(&v.ID, &v.At); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	v.Actor = actor
	v.Reason = reason
	list := []*PriceVersion{v}
	if prev := b.history.Load(); prev != nil {
		list = append(list, prev.versions...)
	}
	b.history.Store(&priceHistory{versions: list[:min(len(list), 64)]})
	b.noteMu.Lock()
	b.notes = nil
	b.noteMu.Unlock()
	slog.Info("billing.price_commit", "version", v.ID, "actor", actor)
	return v.ID, nil
}
func (v *PriceVersion) lookupProtected(n string) (string, bool) {
	for _, p := range v.Config.Protected {
		if strings.HasPrefix(bookName(n), p) {
			return p, true
		}
	}
	return "", false
}
