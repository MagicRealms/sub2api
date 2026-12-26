//go:build unit

package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNanoBanana3CatalogAndImageAlias(t *testing.T) {
	const alias = "nano-banana-3"
	standard := &LiteLLMModelPricing{InputCostPerToken: 1.5e-6, OutputCostPerToken: 7.5e-6, OutputCostPerImageToken: 30e-6}
	catalog := &PricingService{pricingData: map[string]*LiteLLMModelPricing{"gemini-nano-banana-3": standard}}
	for _, name := range []string{alias, "models/NANO-BANANA-3", "gemini-nano-banana-3"} {
		require.Same(t, standard, catalog.GetIdentifiedModelPricing(name))
		require.Same(t, standard, catalog.GetModelPricing(name))
		require.True(t, IsGeminiNanoBanana3Model(name))
		require.True(t, isImageGenerationModel(name))
		require.True(t, GeminiImageGenerationDenied(&Group{Platform: PlatformGemini}, nil, name))
	}
	for _, name := range []string{"nano-banana-30", "nano-banana-3-extra", "non-nano-banana-3"} {
		require.False(t, IsGeminiNanoBanana3Model(name))
		require.False(t, isImageGenerationModel(name))
		require.Nil(t, catalog.GetIdentifiedModelPricing(name))
	}
	override := &LiteLLMModelPricing{InputCostPerToken: 2e-6}
	catalog.pricingData[alias] = override
	require.Same(t, override, catalog.GetModelPricing("models/"+alias))
}

func TestNanoBanana3ImageSizesAndOutput(t *testing.T) {
	require.Empty(t, geminiCompatImageSize([]byte(`{"input":"generate an 8K image","size":"32K"}`)))
	require.Equal(t, "4K", geminiCompatImageSize([]byte(`{"generationConfig":{"imageConfig":{"imageSize":"4K"}}}`)))
	require.Equal(t, "8K", geminiCompatImageSize([]byte(`{"image_config":{"image_size":"8k"}}`)))
	require.Equal(t, "1K", geminiCompatImageSize([]byte(`{"size":"1K"}`)))
	state := new(geminiBananaImages)
	for i := range 2 {
		response := map[string]any{}
		err := json.Unmarshal([]byte(geminiImageResponse(`{"thought":true,"inlineData":{"mimeType":"image/png","data":"d2VicA=="}},{"inline_data":{"mime_type":"image/png","data":"aW1hZ2U="}},{"inlineData":{"mimeType":"image/png","data":"!!!"}}`)), &response)
		require.NoError(t, err)
		state.prepare(response)
		require.Len(t, state.seen, 1)
		parts := extractGeminiParts(response)
		require.Nil(t, parts[0]["text"])
		require.Nil(t, parts[2]["text"])
		if i == 0 {
			require.Equal(t, "![image](data:image/png;base64,aW1hZ2U=)", parts[1]["text"])
		} else {
			require.Nil(t, parts[1]["text"])
		}
	}
}

func TestNanoBanana3GroupImageRates(t *testing.T) {
	const model = "nano-banana-3"
	group := &Group{ID: 49, Platform: PlatformGemini, RateMultiplier: .2, ImageRateIndependent: true, ImageRateMultiplier: 1,
		ModelPricing: []ChannelModelPricing{{Platform: PlatformGemini, Models: []string{model}, BillingMode: BillingModeToken, InputPrice: f64p(1.5e-6), OutputPrice: f64p(7.5e-6), CacheReadPrice: f64p(.15e-6), ImageOutputPrice: f64p(30e-6)}}}
	key := &APIKey{GroupID: &group.ID, Group: group}
	service := newGatewayRecordUsageServiceForTest(&openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
	service.resolver = NewModelPricingResolver(nil, service.billingService)
	require.NoError(t, service.ValidateOrderedGroupModelPricing(t.Context(), group, model, "/v1/responses"))
	for _, tc := range []struct {
		tier                       string
		count, reported, aggregate int
		bill                       float64
		observed                   bool
	}{
		{"1K", 1, 0, 1120, .0336, true},
		{"2K", 1, 1680, 1680, .0504, true},
		{"4K", 1, 0, 3780, .1134, true},
		{"8K", 1, 0, 11340, .3402, true},
		{"4K", 2, 0, 7560, .2268, true},
		{"4K", 1, 1120, 1120, .0336, true},
		{"8K", 0, 0, 0, 0, false},
		{"8K", 1, 0, 0, 0, false},
	} {
		r := &ForwardResult{Model: model, ImageCount: tc.count, ImageSize: tc.tier, ImageEndpoint: tc.count > 0, geminiImageOutputObserved: tc.observed,
			Usage: ClaudeUsage{InputTokens: 10, OutputTokens: tc.aggregate + 20, CacheReadInputTokens: 5, ImageOutputTokens: tc.reported}}
		cost := service.calculateRecordUsageCostForGroup(t.Context(), r, key, model, .2, 1, time.Now())
		require.InDelta(t, tc.bill, cost.ImageOutputCost, 1e-12)
		require.InDelta(t, tc.bill+.2*(10*1.5e-6+20*7.5e-6+5*.15e-6), cost.ActualCost, 1e-12)
		require.Equal(t, tc.reported, r.Usage.ImageOutputTokens)
	}
}

func TestNanoBanana3DefaultSizes(t *testing.T) {
	const model = "nano-banana-3"
	for _, tc := range []struct {
		model  string
		tokens int
		size   string
	}{
		{model, 0, "1K"}, {model, 1680, "2K"}, {model, 3780, "4K"}, {model, 11340, "8K"}, {"other", 0, "2K"},
	} {
		r := &ForwardResult{Model: tc.model, ImageCount: 1, Usage: ClaudeUsage{ImageOutputTokens: tc.tokens}}
		ApplyForwardImageBillingResolution(r)
		require.Equal(t, tc.size, r.ImageSize)
	}
	require.Equal(t, "2K", geminiImageSizeForModel([]byte(`{"image_config":{"task":"UPSCALE"}}`), model))
}
