package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChannelMonitorV2GroupCardsSelectionAndPrivacy(t *testing.T) {
	group, empty, failures := int64(7), int64(8), int64(9)
	p50 := int64(1234)
	row := func(id *int64, model string, rate float64, requests, denominator int64) ChannelMonitorV2MatrixRow {
		metric := ChannelMonitorV2Metric{RequestCount: requests, SuccessRequests: requests, CacheRate: rate, CacheRateNumerator: 90, CacheRateDenominator: denominator, RPM: 3, TPM: 120,
			TTFT: ChannelMonitorV2Latency{SampleCount: requests, P50Ms: &p50}}
		return ChannelMonitorV2MatrixRow{GroupID: id, GroupName: model, Platform: "openai", Model: model, Metrics: metric,
			Buckets: []ChannelMonitorV2TrendPoint{{BucketStart: time.Now(), Metrics: metric}}}
	}
	matrix := &ChannelMonitorV2Matrix{Items: []ChannelMonitorV2MatrixRow{
		row(&group, "low-cache", .3, 1000, 10000),
		row(&group, "unlisted-model", .9, 3, 1000),
		row(&group, "tie-less-traffic", .9, 2, 1000),
		row(&group, "no-cache-denominator", 1, 2000, 0),
		row(&empty, "unused-configured-model", 0, 0, 0),
		row(&failures, "failed-model", 0, 5, 0),
		row(nil, "no-group", 1, 10000, 100000),
	}}
	matrix.Items[1].Metrics.SuccessRequests = 2
	matrix.Items[1].Metrics.ErrorRequests = 1
	matrix.Items[1].Metrics.SuccessRate = 2.0 / 3
	matrix.HistoryByGroup = map[int64][]ChannelMonitorV2TrendPoint{
		group: {
			{BucketStart: time.Now(), Metrics: ChannelMonitorV2Metric{RequestCount: 3004, SuccessRequests: 3004, SuccessRate: 1}},
			{BucketStart: time.Now().Add(time.Hour), Metrics: ChannelMonitorV2Metric{RequestCount: 1, ErrorRequests: 1}},
			{BucketStart: time.Now().Add(2 * time.Hour)},
		},
		failures: {{BucketStart: time.Now(), Metrics: ChannelMonitorV2Metric{RequestCount: 5, ErrorRequests: 5, ErrorRate: 1}}},
	}
	repo := &channelMonitorV2RepoStub{config: ChannelMonitorV2Config{Enabled: true, Platforms: []ChannelMonitorV2PlatformConfig{{Platform: "openai", Models: []string{"listed-model"}}}}, matrix: matrix}
	svc := NewChannelMonitorV2Service(repo)
	filter := ChannelMonitorV2Filter{RestrictGroups: true, AllowedGroupIDs: []int64{7, 8, 9}, Models: []string{ChannelMonitorV2OtherModel}}
	result, err := svc.GroupCards(context.Background(), filter, false)
	require.NoError(t, err)
	require.Len(t, result.Items, 3)
	require.True(t, repo.matrixFilter.ExpandModels)
	require.Equal(t, filter.AllowedGroupIDs, repo.matrixFilter.AllowedGroupIDs)
	require.Equal(t, filter.Models, repo.matrixFilter.Models)
	require.Equal(t, []string{"listed-model"}, repo.matrixConfig.Platforms[0].Models)
	require.False(t, repo.admin)
	byID := map[int64]ChannelMonitorV2GroupCard{}
	for _, card := range result.Items {
		byID[*card.GroupID] = card
	}
	card := byID[group]
	require.Equal(t, "unlisted-model", card.Model)
	require.True(t, card.HasTraffic)
	require.True(t, card.HasCacheSamples)
	require.NotNil(t, card.GroupSuccessRate)
	require.Equal(t, 3004.0/3005, *card.GroupSuccessRate)
	require.Equal(t, 2.0/3, card.Metrics.SuccessRate)
	require.Equal(t, .9, card.Metrics.CacheRate)
	require.Equal(t, &p50, card.Metrics.TTFT.P50Ms)
	require.Zero(t, card.Metrics.RequestCount)
	require.Zero(t, card.Metrics.CacheRateDenominator)
	require.Zero(t, card.Metrics.TTFT.SampleCount)
	require.Zero(t, card.Metrics.RPM)
	require.Zero(t, card.Buckets[0].Metrics.RequestCount)
	require.Len(t, card.Buckets, 2)
	require.Equal(t, float64(1), card.Buckets[0].Metrics.SuccessRate)
	require.Zero(t, card.Buckets[1].Metrics.SuccessRate)
	require.Zero(t, card.Buckets[1].Metrics.ErrorRate)
	require.True(t, card.Health.SampleLimited)
	require.NotEqual(t, "unknown", card.Buckets[0].Health.Overall)
	require.True(t, card.Buckets[1].Health.SampleLimited)
	require.Empty(t, matrix.Items[1].Buckets[0].Health.Overall)
	require.Equal(t, int64(3004), matrix.HistoryByGroup[group][0].Metrics.RequestCount)
	require.Equal(t, int64(3), matrix.Items[1].Metrics.RequestCount)
	require.Equal(t, int64(3), matrix.Items[1].Buckets[0].Metrics.RequestCount)
	require.False(t, byID[empty].HasTraffic)
	require.Empty(t, byID[empty].Model)
	require.Nil(t, byID[empty].GroupSuccessRate)
	require.True(t, byID[failures].HasTraffic)
	require.False(t, byID[failures].HasCacheSamples)
	require.NotNil(t, byID[failures].GroupSuccessRate)
	require.Zero(t, *byID[failures].GroupSuccessRate)
	require.Equal(t, "critical", byID[failures].Buckets[0].Health.ErrorRate)
	admin, err := svc.GroupCards(context.Background(), filter, true)
	require.NoError(t, err)
	for _, card := range admin.Items {
		if *card.GroupID == group {
			require.Equal(t, int64(3), card.Metrics.RequestCount)
			require.Equal(t, int64(3004), card.Buckets[0].Metrics.RequestCount)
			require.Equal(t, byID[group].GroupSuccessRate, card.GroupSuccessRate)
		}
	}
}

func TestChannelMonitorV2GroupCardsStableTiesAndEmptyScope(t *testing.T) {
	id := int64(1)
	a := ChannelMonitorV2MatrixRow{GroupID: &id, Model: "a", Metrics: ChannelMonitorV2Metric{RequestCount: 2, CacheRateDenominator: 100, CacheRate: .5}}
	b := a
	b.Model = "b"
	for _, rows := range [][]ChannelMonitorV2MatrixRow{{a, b}, {b, a}} {
		result := selectChannelMonitorV2GroupCards(&ChannelMonitorV2Matrix{Items: rows})
		require.Equal(t, "a", result.Items[0].Model)
	}
	result := selectChannelMonitorV2GroupCards(&ChannelMonitorV2Matrix{})
	require.NotNil(t, result.Items)
	require.Empty(t, result.Items)
}

func TestChannelMonitorV2ObservedHealthSparseAndMissingSignals(t *testing.T) {
	thresholds := DefaultChannelMonitorV2HealthThresholds()
	thresholds.WarningCacheRate, thresholds.CriticalCacheRate = .2, .05
	for _, tt := range []struct {
		name                                        string
		requests, successes, p50, latencySamples    int64
		errorRate, cacheRate                        float64
		cacheTokens                                 int64
		wantOverall, wantError, wantTTFT, wantCache string
	}{
		{"single-success", 1, 1, 1000, 1, 0, .8, 100, "healthy", "healthy", "healthy", "healthy"},
		{"single-failure", 1, 0, 0, 0, 1, 0, 0, "critical", "critical", "unknown", "unknown"},
		{"degraded", 10, 9, 1000, 9, .1, .8, 100, "warning", "warning", "healthy", "healthy"},
		{"sync-success", 1, 1, 0, 0, 0, 0, 0, "healthy", "healthy", "unknown", "unknown"},
		{"slow-stream", 1, 1, 15000, 1, 0, 0, 0, "warning", "healthy", "critical", "unknown"},
		{"cache-miss", 1, 1, 1000, 1, 0, 0, 100, "healthy", "healthy", "healthy", "critical"},
		{"empty-or-ignored-only", 0, 0, 0, 0, 0, 0, 0, "unknown", "unknown", "unknown", "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := ChannelMonitorV2Metric{RequestCount: tt.requests, SuccessRequests: tt.successes, ErrorRate: tt.errorRate, CacheRate: tt.cacheRate, CacheRateDenominator: tt.cacheTokens,
				TTFT: ChannelMonitorV2Latency{SampleCount: tt.latencySamples}}
			if tt.latencySamples > 0 {
				m.TTFT.P50Ms = &tt.p50
			}
			h := channelMonitorV2ObservedHealth(m, thresholds)
			require.Equal(t, tt.wantOverall, h.Overall)
			require.Equal(t, tt.wantError, h.ErrorRate)
			require.Equal(t, tt.wantTTFT, h.TTFT)
			require.Equal(t, tt.wantCache, h.Cache)
			require.Equal(t, tt.requests > 0, h.SampleLimited)
			require.Equal(t, thresholds, h.Thresholds)
			require.Equal(t, thresholds.MinimumSample, h.MinimumSample)
			// The strict aggregate API still enforces the operator's minimum.
			require.Equal(t, "unknown", ChannelMonitorV2HealthForWithThresholds(m, thresholds).Overall)
		})
	}
}

func TestChannelMonitorV2ObservedHealthKeepsConfiguredThresholdsAndConfidence(t *testing.T) {
	thresholds := DefaultChannelMonitorV2HealthThresholds()
	thresholds.WarningErrorRate, thresholds.CriticalErrorRate = .01, .04
	p50 := int64(1000)
	m := ChannelMonitorV2Metric{RequestCount: 50, ErrorRate: .04, CacheRateDenominator: 100, CacheRate: .8,
		TTFT: ChannelMonitorV2Latency{SampleCount: 50, P50Ms: &p50}}
	h := channelMonitorV2ObservedHealth(m, thresholds)
	require.False(t, h.SampleLimited)
	require.Equal(t, ChannelMonitorV2HealthForWithThresholds(m, thresholds), h)
	require.Equal(t, "critical", h.ErrorRate)
	m.TTFT.SampleCount = 1
	require.True(t, channelMonitorV2ObservedHealth(m, thresholds).SampleLimited)
}

func TestChannelMonitorV2ModelViewKeepsIndependentSeries(t *testing.T) {
	group := int64(7)
	metric := ChannelMonitorV2Metric{RequestCount: 4, SuccessRequests: 3, ErrorRequests: 1, SuccessRate: 0.75, CacheRateDenominator: 200, CacheRate: 0.32}
	failures := ChannelMonitorV2Metric{RequestCount: 2, ErrorRequests: 2, ErrorRate: 1}
	matrix := &ChannelMonitorV2Matrix{Items: []ChannelMonitorV2MatrixRow{
		{GroupID: &group, Model: "model-a", Metrics: metric, Buckets: []ChannelMonitorV2TrendPoint{{Metrics: metric}}},
		{GroupID: &group, Model: "model-b", Metrics: failures, Buckets: []ChannelMonitorV2TrendPoint{{Metrics: failures}}},
		{GroupID: &group, Model: "empty"},
		{Model: "unscoped", Metrics: metric},
	}, HistoryByGroup: map[int64][]ChannelMonitorV2TrendPoint{group: {{Metrics: metric}, {Metrics: failures}}}}
	repo := &channelMonitorV2RepoStub{config: ChannelMonitorV2Config{Enabled: true}, matrix: matrix}
	svc := NewChannelMonitorV2Service(repo)
	result, err := svc.GroupCards(context.Background(), ChannelMonitorV2Filter{ModelView: true, RestrictGroups: true, AllowedGroupIDs: []int64{group}}, false)
	require.NoError(t, err)
	require.True(t, repo.matrixFilter.ModelView)
	require.True(t, repo.matrixFilter.RestrictGroups)
	require.Len(t, result.Items, 1)
	require.Equal(t, 0.5, *result.Items[0].GroupSuccessRate)
	require.Len(t, result.ModelItems, 2)
	a, b := result.ModelItems[0], result.ModelItems[1]
	require.True(t, a.HasCacheSamples)
	require.False(t, b.HasCacheSamples)
	require.True(t, b.HasTraffic)
	require.Zero(t, b.Metrics.SuccessRate)
	require.Len(t, a.Buckets, 1)
	require.Equal(t, 0.75, a.Buckets[0].Metrics.SuccessRate)
	require.NotEqual(t, a.Buckets[0].Health.ErrorRate, b.Buckets[0].Health.ErrorRate)
	require.Zero(t, a.Buckets[0].Metrics.RequestCount)
	require.Zero(t, a.Metrics.CacheRateDenominator)
	require.Zero(t, b.Metrics.ErrorRequests)
}
