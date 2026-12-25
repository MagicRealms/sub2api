package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
)

type BookLine struct {
	Account     int64      `json:"account"`
	AccountName string     `json:"account_name"`
	Group       int64      `json:"group"`
	GroupName   string     `json:"group_name"`
	Rate        float64    `json:"rate"`
	Model       string     `json:"model"`
	Upstream    string     `json:"upstream"`
	Currency    string     `json:"currency"`
	Source      string     `json:"source"`
	Card        string     `json:"card"`
	Rates       *BookRates `json:"rates"`
	Issue       string     `json:"issue"`
}

func (b *PriceBook) inventory(ctx context.Context) ([]BookLine, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT a.id,a.name,g.id,g.name,g.rate_multiplier,g.platform,coalesce(g.model_pricing,'[]'::jsonb),m.key,m.value
 FROM accounts a JOIN account_groups ag ON ag.account_id=a.id JOIN groups g ON g.id=ag.group_id
 CROSS JOIN LATERAL jsonb_each_text(CASE WHEN jsonb_typeof(a.credentials->'model_mapping')='object' THEN a.credentials->'model_mapping' ELSE '{}'::jsonb END) m
 WHERE a.deleted_at IS NULL AND g.deleted_at IS NULL AND a.status='active' AND g.status='active'
 ORDER BY a.id,g.id,m.key LIMIT 10000`)
	if err != nil {
		return nil, err
	}
	defer closeBookResource(rows)
	v := b.at(time.Time{})
	out := []BookLine{}
	resolver := b.resolver.Load()
	now := time.Now()
	for rows.Next() {
		var l BookLine
		var group Group
		var data []byte
		if err = rows.Scan(&l.Account, &l.AccountName, &l.Group, &l.GroupName, &l.Rate, &group.Platform, &data, &l.Model, &l.Upstream); err != nil {
			return nil, err
		}
		group.ID = l.Group
		if err = json.Unmarshal(data, &group.ModelPricing); err != nil {
			return nil, err
		}
		l = b.describe(ctx, l, group, v, resolver, now)
		out = append(out, l)
	}
	return out, rows.Err()
}
func (b *PriceBook) note(model, msg string) {
	n := bookName(model)
	if !bookModelName.MatchString(n) {
		n = "其他型号"
	}
	key := n + " · " + msg
	// Request model names are untrusted. Keep at most 128 recent unique events.
	b.noteMu.Lock()
	defer b.noteMu.Unlock()
	now := time.Now()
	if b.notes == nil {
		b.notes = make(map[string]time.Time)
	}
	if _, seen := b.notes[key]; !seen {
		if len(b.notes) >= 128 {
			return
		}
		slog.Warn("billing.pricing_risk", "model", n, "reason", msg)
	}
	b.notes[key] = now
}
func (b *PriceBook) Risks() []string {
	var r []string
	if p := b.risks.Load(); p != nil {
		r = append(r, (*p)...)
	}
	b.noteMu.Lock()
	for k, at := range b.notes {
		if time.Since(at) > 15*time.Minute {
			delete(b.notes, k)
		} else {
			r = append(r, k)
		}
	}
	b.noteMu.Unlock()
	sort.Strings(r)
	if r == nil {
		return []string{}
	}
	return r
}
func (b *PriceBook) review(lines []BookLine, refs []priceReference) {
	v := b.at(time.Time{})
	unique := map[string]bool{}
	for _, l := range lines {
		if l.Issue != "" {
			unique[l.Model+" · "+l.Issue] = true
		}
	}
	for _, ref := range refs {
		if ref.Failed != nil {
			unique[ref.Provider+" · 官网同步失败，保留上次参考价"] = true
		}
		for name, r := range ref.Rates {
			if c, _ := v.lookup(name); c != nil && c.Currency == "CNY" && differs(c.Rates, r) {
				reason := "官网价格变化待审核"
				if lowerPrice(c.Rates, r) {
					reason = "官网价降幅超过 30%，暂缓更新"
				}
				unique[name+" · "+reason] = true
			}
		}
	}
	out := make([]string, 0, len(unique))
	for k := range unique {
		out = append(out, k)
	}
	b.risks.Store(&out)
}
func (b *PriceBook) check(ctx context.Context) error {
	var id int64
	if err := b.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM billing_price_versions").Scan(&id); err != nil {
		return err
	}
	if id != b.at(time.Time{}).ID {
		b.mu.Lock()
		err := b.reload(ctx)
		b.mu.Unlock()
		if err != nil {
			return err
		}
	}
	lines, err := b.inventory(ctx)
	if err != nil {
		return err
	}
	refs, err := b.references(ctx)
	if err != nil {
		return err
	}
	b.review(lines, refs)
	return nil
}
func (b *PriceBook) watch(stop <-chan struct{}) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	syncAt := time.Now()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		if len(b.at(time.Time{}).Config.Protected) > 0 && !time.Now().Before(syncAt) {
			if err := b.Sync(ctx); err != nil {
				slog.Warn("pricing.sync", "error", err)
			}
			syncAt = time.Now().Add(24 * time.Hour)
		}
		if err := b.check(ctx); err != nil {
			slog.Warn("pricing.audit", "error", err)
			b.note("pricing", "定价巡检失败")
		}
		cancel()
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}
func (b *PriceBook) Start(resolver *ModelPricingResolver) {
	b.resolver.Store(resolver)
	p := b.billing.pricingService
	p.wg.Add(1)
	go func() { defer p.wg.Done(); b.watch(p.stopCh) }()
}

// Keep unknown upstream cost out of the margin denominator. Subscriptions are
// consumption of allowance, not revenue. Aggregate before returning to admin.
func (b *PriceBook) summary(ctx context.Context) ([]map[string]any, error) {
	t := time.Now().In(bookZone)
	from := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, bookZone)
	rows, err := b.db.QueryContext(ctx, `SELECT coalesce(price_snapshot->>'model',model), account_id, billing_type, coalesce(price_snapshot->>'currency',''), count(*),
 sum(actual_cost),sum(coalesce((price_snapshot->>'purchase')::numeric,0)),coalesce(sum(actual_cost) FILTER (WHERE price_snapshot ? 'purchase'),0),
 count(*) FILTER (WHERE price_snapshot ? 'purchase'),count(*) FILTER (WHERE price_snapshot->>'issue' IS NOT NULL)
 FROM usage_logs WHERE created_at >= $1 AND price_snapshot IS NOT NULL GROUP BY 1,2,3,4 ORDER BY 2,1`, from)
	if err != nil {
		return nil, err
	}
	defer closeBookResource(rows)
	list := []map[string]any{}
	for rows.Next() {
		var name, cur string
		var acc, kind, hits, known, issues int64
		var amount, cost, covered float64
		if err := rows.Scan(&name, &acc, &kind, &cur, &hits, &amount, &cost, &covered, &known, &issues); err != nil {
			return nil, err
		}
		list = append(list, map[string]any{"model": name, "account": acc, "type": kind, "currency": cur, "count": hits, "amount": amount, "purchase": cost, "covered": covered, "known": known, "issues": issues})
	}
	return list, rows.Err()
}
func (b *PriceBook) Overview(ctx context.Context) (map[string]any, error) {
	lines, err := b.inventory(ctx)
	if err != nil {
		return nil, err
	}
	refs, err := b.references(ctx)
	if err != nil {
		return nil, err
	}
	b.review(lines, refs)
	stats, err := b.summary(ctx)
	if err != nil {
		return nil, err
	}
	history := []map[string]any{}
	for _, v := range b.history.Load().versions {
		history = append(history, map[string]any{"id": v.ID, "at": v.At, "actor": v.Actor, "reason": v.Reason})
	}
	rows, err := b.db.QueryContext(ctx, `SELECT id,created_at,account_id,user_id,group_id,actual_cost,price_snapshot FROM usage_logs WHERE created_at>=now()-interval '24 hours' AND price_snapshot IS NOT NULL ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer closeBookResource(rows)
	recent := []map[string]any{}
	for rows.Next() {
		var id, aid, uid int64
		var gid *int64
		var at time.Time
		var amount float64
		var quote []byte
		if err := rows.Scan(&id, &at, &aid, &uid, &gid, &amount, &quote); err != nil {
			return nil, err
		}
		recent = append(recent, map[string]any{"id": id, "at": at, "account": aid, "user": uid, "group": gid, "amount": amount, "quote": json.RawMessage(quote)})
	}
	return map[string]any{"current": b.at(time.Time{}), "history": history, "lines": lines, "references": refs, "risks": b.Risks(), "stats": stats, "recent": recent}, rows.Err()
}
func (b *PriceBook) Restore(ctx context.Context, actor, expected, target int64) (int64, error) {
	var data []byte
	if err := b.db.QueryRowContext(ctx, "SELECT config FROM billing_price_versions WHERE id=$1", target).Scan(&data); err != nil {
		return 0, errors.New("价格版本不存在")
	}
	var cfg BookConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return 0, err
	}
	return b.Save(ctx, actor, expected, cfg, fmt.Sprintf("回滚至版本 %d", target), true)
}

func (b *PriceBook) describe(ctx context.Context, l BookLine, group Group, v *PriceVersion, resolver *ModelPricingResolver, now time.Time) BookLine {
	n := l.Upstream
	if n == "" {
		n = l.Model
	}
	if strings.Contains(n, "*") {
		l.Source = "wildcard"
		return l
	}
	c, protected := v.lookup(n)
	l.Currency = "USD"
	l.Source = "catalog"
	if protected {
		l.Currency = "CNY"
	}
	if c != nil {
		l.Currency = c.Currency
		l.Card = c.Model
		l.Source = "exact"
		if bookName(n) != c.Model {
			l.Source = "series"
		}
	}
	r := resolver.Resolve(ctx, PricingInput{GroupID: &l.Group, Group: &group, Model: n})
	p := r.BasePricing
	if r.Source == PricingSourceChannel || r.Source == PricingSourceGroup {
		l.Source = r.Source
	} else {
		p = pricedAt(p, now)
	}
	if r.Mode != BillingModeToken || isMiMoASRModel(n) || strings.Contains(n, "-tts") || strings.HasPrefix(n, "gpt-image-") {
		l.Source = "media"
	} else if p == nil {
		l.Issue = "缺少有效价卡"
	} else {
		rates := BookRates{p.InputPricePerToken * 1e6, p.OutputPricePerToken * 1e6, p.CacheReadPricePerToken * 1e6, p.CacheCreationPricePerToken * 1e6, p.CacheCreation1hPrice * 1e6}
		l.Rates = &rates
		if p.PricingCurrency != "" {
			l.Currency = p.PricingCurrency
		}
		if protected && c == nil && b.billing.pendingCard(ctx, n, &group, resolver) {
			l.Issue = "未批准的币种或型号"
		}
	}

	return l
}
func (b *PriceBook) Preview(ctx context.Context, models []string, groups []int64) ([]BookLine, error) {
	var gs []Group
	if len(groups) > 0 {
		buf, _ := json.Marshal(groups)
		rows, err := b.db.QueryContext(ctx, "SELECT id,platform,name,rate_multiplier,model_pricing FROM groups WHERE deleted_at IS NULL AND id IN (SELECT jsonb_array_elements_text($1::jsonb)::bigint)", string(buf))
		if err != nil {
			return nil, err
		}
		defer closeBookResource(rows)
		for rows.Next() {
			var g Group
			var data []byte
			if err = rows.Scan(&g.ID, &g.Platform, &g.Name, &g.RateMultiplier, &data); err != nil {
				return nil, err
			}
			if len(data) > 0 {
				if err = json.Unmarshal(data, &g.ModelPricing); err != nil {
					return nil, err
				}
			}
			gs = append(gs, g)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(gs) == 0 {
		gs = []Group{{RateMultiplier: 1}}
	}
	now := time.Now()
	v := b.at(now)
	resolver := b.resolver.Load()
	out := []BookLine{}
	for _, g := range gs {
		for _, m := range models {
			if !bookModelName.MatchString(bookName(m)) {
				continue
			}
			out = append(out, b.describe(ctx, BookLine{Model: m, Group: g.ID, GroupName: g.Name, Rate: g.RateMultiplier}, g, v, resolver, now))
		}
	}
	return out, nil
}
