//go:build unit

package service

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testPriceVersion(t *testing.T) (*BillingService, *PriceVersion) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Pricing.OverrideFile = filepath.Join("..", "..", "..", "deploy", "model-pricing-cny-nominal.json")
	ps := NewPricingService(cfg, nil)
	s := NewBillingService(cfg, ps)
	b := &PriceBook{billing: s}
	cfg0, err := b.initial()
	require.NoError(t, err)
	v := &PriceVersion{ID: 18, At: time.Date(2026, 12, 21, 8, 0, 0, 0, bookZone), Config: cfg0}
	require.NoError(t, v.prepare())
	b.history.Store(&priceHistory{versions: []*PriceVersion{v}})
	s.Book = b
	return s, v
}
func TestPriceBookAdmissionAndPeak(t *testing.T) {
	s, v := testPriceVersion(t)
	res := NewModelPricingResolver(nil, s)
	for _, name := range []string{"deepseek-v4.1-flash-1214", "DEEPSEEK-V4-1-FLASH-1226", "models/deepseek-v4.1-flash-20261227", "deepseek-v4.1-flash-1230", "deepseek-v4-flash-vision-1231"} {
		for _, h := range []int{8, 9, 11, 12, 14, 17, 18} {
			at := time.Date(2026, 12, 25, h, 0, 0, 0, bookZone)
			cost, err := s.CalculateTokenCostForRequest(TokenCostRequest{Ctx: context.Background(), Group: &Group{ID: 27}, Model: name, PricingAt: at, RateMultiplier: 0.3, Tokens: UsageTokens{InputTokens: 1000000, OutputTokens: 1000000, CacheReadTokens: 1000000}, Resolver: res})
			require.NoError(t, err)
			require.InDelta(t, 5.02*deepseekPeakMultiplierAt(at)*0.3, cost.ActualCost, 1e-9, name)
		}
	}
	for _, name := range []string{"deepseek-v4.1-flash-0230", "deepseek-v4.1-flash-1214-1230", "deepseek-v4.1-flash-1230-new", "deepseek-v4.1-flash-pro", "deepseek-v4.2-flash-1230", "deepseek-unknown", "kimi-k3.6", "glm-9.0"} {
		_, err := s.GetModelPricing(name)
		require.ErrorIs(t, err, ErrModelPricingUnavailable)
		require.False(t, s.HasIdentifiedTokenPricing(name))
	}
	for name, want := range map[string]float64{"deepseek-v4-pro-1231": 4.5, "kimi-k3.2-flash": 2, "glm-5.4": 8} {
		p, err := s.GetModelPricing(name)
		require.NoError(t, err)
		require.InDelta(t, want, p.InputPricePerToken*1e6, 1e-8)
		require.Equal(t, "CNY", p.PricingCurrency)
	}
	val := 0.000009
	grp := &Group{ID: 1, ModelPricing: []ChannelModelPricing{{Models: []string{"deepseek-v4.1-flash-1214"}, InputPrice: &val}}}
	cost, err := s.CalculateTokenCostForRequest(TokenCostRequest{Ctx: context.Background(), Group: grp, Model: "deepseek-v4.1-flash-1214", PricingAt: v.At.Add(time.Hour), RateMultiplier: 1, Tokens: UsageTokens{InputTokens: 1e6}, Resolver: res})
	require.NoError(t, err)
	require.InDelta(t, 9., cost.ActualCost, 1e-9)
}
func TestPriceBookStableQuoteAndPurchase(t *testing.T) {
	s, v := testPriceVersion(t)
	model := "deepseek-v4.1-flash-1214"
	t0 := v.At
	log := &UsageLog{AccountID: 1, Model: model, InputTokens: 1000000, RateMultiplier: .3, TotalCost: 1, ActualCost: .3}
	s.stampUsage(log, model, t0, nil)
	require.NotNil(t, log.PriceSnapshot)
	require.NotContains(t, *log.PriceSnapshot, "purchase")
	v.Config.Costs = []PurchaseRate{{Account: 1, Factor: .5, Currency: "CNY"}}
	s.stampUsage(log, model, t0, nil)
	require.Contains(t, *log.PriceSnapshot, `"purchase":0.5`)
	require.Contains(t, *log.PriceSnapshot, "折后低于采购成本")
	log.BillingType = BillingTypeSubscription
	s.stampUsage(log, model, t0, nil)
	require.NotContains(t, *log.PriceSnapshot, "低于")
	next := &PriceVersion{ID: 19, At: t0.Add(time.Minute), Config: BookConfig{Cards: []BookCard{{Model: model, Currency: "CNY", Factor: 1, Rates: BookRates{Input: 5, Output: 20}}}}}
	require.NoError(t, next.prepare())
	s.Book.history.Store(&priceHistory{versions: []*PriceVersion{next, v}})
	for _, at := range []time.Time{t0, next.At} {
		cost, err := s.CalculateTokenCostForRequest(TokenCostRequest{Ctx: context.Background(), Model: model, Group: &Group{ID: 1}, Tokens: UsageTokens{InputTokens: 1000000}, PricingAt: at, RateMultiplier: 1, Resolver: NewModelPricingResolver(nil, s)})
		require.NoError(t, err)
		if at == t0 {
			require.InDelta(t, 1., cost.ActualCost, 1e-9)
		} else {
			require.InDelta(t, 5., cost.ActualCost, 1e-9)
		}
	}
}
func TestPriceBookValidation(t *testing.T) {
	var partial BookRates
	require.Error(t, json.Unmarshal([]byte(`{"input":1,"output":4,"read":0.02}`), &partial))
	require.NoError(t, json.Unmarshal([]byte(`{"input":1,"output":4,"read":0.02,"write":0,"hour":0}`), &partial))

	_, v := testPriceVersion(t)
	v.Config.Cards[0].Aliases = []string{v.Config.Cards[1].Model}
	require.Error(t, v.prepare())
	v.Config.Cards[0].Aliases = nil
	for _, bad := range []string{"11:00-09:00", "24:05-25:00", "01:30-04:00,03:30-05:05"} {
		v.Config.Cards[0].Peak = bad
		require.Error(t, v.prepare())
	}
	require.True(t, lowerPrice(BookRates{Read: 0.02}, BookRates{Read: 0.003}))
	require.False(t, lowerPrice(BookRates{Output: 10}, BookRates{Output: 7}))
}
func TestPriceBookReference(t *testing.T) {
	for _, id := range []string{"deepseek", "glm", "kimi"} {
		_, err := parseBookFeed(id, "<html>Unavailable</html>")
		require.Error(t, err)
	}
	root := os.Getenv("PRICE_BOOK_DOCUMENT_FIXTURES")
	if root == "" {
		return
	}
	for id, model := range map[string]string{"ds": "deepseek-v4.1-flash", "glm": "glm-5.4", "kimi": "kimi-k3.2-flash"} {
		data, err := os.ReadFile(filepath.Join(root, id+".html"))
		require.NoError(t, err)
		if id == "ds" {
			id = "deepseek"
		}
		refs, err := parseBookFeed(id, string(data))
		require.NoError(t, err, id)
		_, v := testPriceVersion(t)
		require.Equal(t, v.index[model].Rates, refs[model])
	}
}
