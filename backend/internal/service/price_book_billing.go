package service

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"
)

// A managed card replaces the entire text tariff. Never fill in a missing
// CNY field with dollar amounts from the directory, including priority tiers.
func (s *BillingService) bookPrice(name string, t time.Time) (*ModelPricing, bool) {
	v := s.Book.at(t)
	if v == nil {
		return nil, false
	}
	c, managed := v.lookup(name)
	if c == nil {
		return nil, managed
	}
	r := c.Rates
	p := &ModelPricing{PricingCurrency: c.Currency, DeepSeekPeakPricingEnabled: c.Peak != "",
		priceOverrides: tokenPriceOverrides{true, true, true}, bookCard: c, bookVersion: v,
		InputPricePerToken: r.Input / 1e6, OutputPricePerToken: r.Output / 1e6,
		CacheReadPricePerToken: r.Read / 1e6, CacheCreationPricePerToken: r.Write / 1e6,
		CacheCreation5mPrice: r.Write / 1e6, CacheCreation1hPrice: r.Hour / 1e6, CacheCreationPriceExplicit: true,
		SupportsCacheBreakdown: r.Hour != r.Write}
	// Same-currency explicit local tiers and non-monetary context thresholds
	// can be retained. USD ladders cannot silently enter a CNY price.
	if s.pricingService != nil {
		s.pricingService.mu.RLock()
		ref := s.pricingService.pricingData[c.Model]
		s.pricingService.mu.RUnlock()
		if ref != nil && (strings.EqualFold(ref.PricingCurrency, c.Currency) || (c.Currency == "USD" && ref.PricingCurrency == "")) {
			p.LongContextInputThreshold = ref.LongContextInputTokenThreshold
			p.LongContextInputMultiplier = ref.LongContextInputCostMultiplier
			p.LongContextOutputMultiplier = ref.LongContextOutputCostMultiplier
		}
	}
	return p, true
}
func pricedAt(p *ModelPricing, t time.Time) *ModelPricing {
	if p == nil || p.bookCard == nil {
		return p
	}
	m := p.bookVersion.peak(p.bookCard, t)
	if m == 1 {
		return p
	}
	cp := *p
	cp.InputPricePerToken *= m
	cp.OutputPricePerToken *= m
	cp.CacheCreationPricePerToken *= m
	cp.CacheCreation5mPrice *= m
	cp.CacheCreation1hPrice *= m
	cp.CacheReadPricePerToken *= m
	return &cp
}

type usageQuote struct {
	Version  int64     `json:"version"`
	At       time.Time `json:"at"`
	Currency string    `json:"currency"`
	Model    string    `json:"model"`
	Card     string    `json:"card,omitempty"`
	Source   string    `json:"source"`
	Rate     float64   `json:"rate"`
	Peak     float64   `json:"peak"`
	Cost     *float64  `json:"purchase,omitempty"`
	Issue    string    `json:"issue,omitempty"`
}

func (r BookRates) cost(l *UsageLog) float64 {
	return (r.Input*float64(l.InputTokens) + r.Output*float64(l.OutputTokens) + r.Read*float64(l.CacheReadTokens) +
		r.Write*float64(max(0, l.CacheCreationTokens-l.CacheCreation1hTokens)) + r.Hour*float64(l.CacheCreation1hTokens)) / 1e6
}

func (s *BillingService) stampUsage(l *UsageLog, name string, t time.Time, cost *CostBreakdown) {
	if s == nil || l == nil {
		return
	}
	v := s.Book.at(t)
	if v == nil {
		return
	}
	if t.IsZero() {
		t = time.Now()
	}
	q := usageQuote{Version: v.ID, At: t, Currency: "USD", Model: name, Source: "catalog", Rate: l.RateMultiplier, Peak: 1}
	if cost != nil {
		if cost.priceModel != "" {
			q.Model = cost.priceModel
		}
		if cost.priceSource != "" {
			q.Source = cost.priceSource
		}
	}
	if q.Model == "" {
		q.Model = l.Model
	}
	c, protected := v.lookup(q.Model)
	custom := q.Source == PricingSourceChannel || q.Source == PricingSourceGroup
	token := l.BillingMode == nil || *l.BillingMode == "" || *l.BillingMode == string(BillingModeToken)
	plain := token && l.ImageInputTokens == 0 && l.ImageOutputTokens == 0 && l.CacheCreation12hTokens == 0 && l.CacheCreation30mTokens == 0
	if c != nil {
		q.Card = c.Model
		q.Currency = c.Currency
		if !custom {
			q.Source = "exact"
			if c.Model != bookName(q.Model) {
				q.Source = "series"
			}
			q.Peak = v.peak(c, t)
			if plain && !l.LongContextBillingApplied && l.ServiceTier == nil && cost != nil && cost.RoutingRateMultiplier == nil && math.Abs(c.Rates.cost(l)*q.Peak*l.RateMultiplier-l.ActualCost) > 1e-7 {
				q.Issue = "扣费与价卡不符"
			}
		}
	} else if protected && token && !custom {
		q.Issue = "未匹配批准价卡"
	}
	if plain && l.RateMultiplier > 0 && l.ActualCost == 0 && l.InputTokens+l.OutputTokens > 0 && !custom && (c == nil || !c.Free) {
		q.Issue = "异常零扣费"
	}
	up := bookName(q.Model)
	if l.UpstreamModel != nil && *l.UpstreamModel != "" {
		up = bookName(*l.UpstreamModel)
	}
	var buy *PurchaseRate
	for i := range v.Config.Costs {
		p := &v.Config.Costs[i]
		if p.Account != l.AccountID || p.Currency != q.Currency {
			continue
		}
		if p.Model == up {
			buy = p
			break
		}
		if p.Model == "" {
			buy = p
		}
	}
	if buy != nil && plain {
		var amount float64
		known := true
		switch {
		case buy.Rates != nil:
			amount = buy.Rates.cost(l) * buy.Factor
		case c != nil:
			upstream, _ := v.lookup(up)
			if upstream != nil && upstream.Currency == q.Currency {
				amount = upstream.Rates.cost(l) * v.peak(upstream, t) * buy.Factor
			} else {
				known = false
			}
		case custom || up != bookName(q.Model):
			known = false
		default:
			amount = l.TotalCost * buy.Factor
		}
		if known {
			q.Cost = &amount
			if l.BillingType == BillingTypeBalance && amount > l.ActualCost+1e-9 && q.Issue == "" {
				q.Issue = "折后低于采购成本"
			}
		}
	}
	if q.Issue != "" {
		s.Book.note(q.Model, q.Issue)
	}
	if buf, err := json.Marshal(q); err == nil {
		x := string(buf)
		l.PriceSnapshot = &x
	}
}

// Hold only the affected mapping. Keep explicit group/channel media prices
// and unrelated models on the same upstream available.
func (s *BillingService) pendingCard(ctx context.Context, model string, g *Group, resolver *ModelPricingResolver) bool {
	if s == nil || s.Book == nil || isMiMoASRModel(model) || strings.HasSuffix(bookName(model), "-tts") {
		return false
	}
	v := s.Book.at(RequestPricingAtFromContext(ctx))
	if v == nil {
		return false
	}
	c, guarded := v.lookup(model)
	if !guarded || c != nil {
		return false
	}
	if g != nil && resolver != nil {
		r := resolver.Resolve(ctx, PricingInput{Model: model, Group: g, GroupID: &g.ID})
		if r.Source == PricingSourceChannel || r.Source == PricingSourceGroup {
			if r.Mode != BillingModeToken {
				return false
			}
			card := r.channelPricing
			if card != nil && card.InputPrice != nil && card.OutputPrice != nil && card.CacheReadPrice != nil && card.CacheWritePrice != nil {
				return false
			}
		}
	}
	return true
}
