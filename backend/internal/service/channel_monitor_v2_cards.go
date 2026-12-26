package service

import (
	"context"
	"sort"
)

// Group cards use the same V2 facts, histograms, coverage and health thresholds.
// Observed health is shown even for sparse traffic, with confidence marked separately.
// Presence flags survive volume redaction without exposing absolute counts.
type ChannelMonitorV2GroupCard struct {
	ChannelMonitorV2MatrixRow
	GroupSuccessRate *float64                           `json:"group_success_rate"`
	HasTraffic       bool                               `json:"has_traffic"`
	HasCacheSamples  bool                               `json:"has_cache_samples"`
	ProbeHistory     []ChannelMonitorV2ProbeObservation `json:"probe_history,omitempty"`
}

type ChannelMonitorV2GroupCards struct {
	CheckStatuses       map[string]string                            `json:"check_statuses,omitempty"`
	ModelItems          []ChannelMonitorV2GroupCard                  `json:"model_items,omitempty"`
	Coverage            ChannelMonitorV2Coverage                     `json:"coverage"`
	Items               []ChannelMonitorV2GroupCard                  `json:"items"`
	ProbeHistoryByGroup map[int64][]ChannelMonitorV2ProbeObservation `json:"probe_history_by_group,omitempty"`
}

func (s *ChannelMonitorV2Service) GroupCards(ctx context.Context, filter ChannelMonitorV2Filter, admin bool) (*ChannelMonitorV2GroupCards, error) {
	cfg, err := s.getEnabledConfig(ctx)
	if err != nil {
		return nil, err
	}
	// Expand presentation names while keeping the original model-filter semantics
	// (including the configured "Other models" selection) and viewer scope.
	filter.ExpandModels = true
	matrix, err := s.repo.GetMatrix(ctx, filter, *cfg, ChannelMonitorV2GroupByPlatformGroupModel, admin)
	if err != nil || matrix == nil {
		return nil, err
	}
	result := selectChannelMonitorV2GroupCards(matrix)
	if filter.ModelView {
		// Each group/model pair keeps its own buckets. Never turn the cross-product
		// of configured models and groups into claims of available routes.
		for _, row := range matrix.Items {
			if row.GroupID == nil || *row.GroupID <= 0 || row.Model == "" || row.Metrics.RequestCount <= 0 {
				continue
			}
			result.ModelItems = append(result.ModelItems, ChannelMonitorV2GroupCard{
				ChannelMonitorV2MatrixRow: row, HasTraffic: true, HasCacheSamples: row.Metrics.CacheRateDenominator > 0,
			})
		}
	}
	if historyRepo, ok := s.repo.(ChannelMonitorV2ProbeHistoryRepository); ok {
		history, err := historyRepo.ListProbeHistory(ctx, filter, *cfg)
		if err != nil {
			return nil, err
		}
		if len(history) > 0 {
			result.ProbeHistoryByGroup = history
			for i := range result.Items {
				if result.Items[i].GroupID != nil {
					result.Items[i].ProbeHistory = history[*result.Items[i].GroupID]
				}
			}
		}
	}
	hideTP := !admin && s.hideThroughputForViewer(ctx, admin)
	for _, cards := range [][]ChannelMonitorV2GroupCard{result.Items, result.ModelItems} {
		for i := range cards {
			card := &cards[i]
			card.Health = channelMonitorV2ObservedHealth(card.Metrics, cfg.HealthThresholds)
			if !admin {
				redactChannelMonitorV2Metric(&card.Metrics, hideTP)
			}
			for j := range card.Buckets {
				bucket := &card.Buckets[j]
				bucket.Health = channelMonitorV2ObservedHealth(bucket.Metrics, cfg.HealthThresholds)
				if !admin {
					redactChannelMonitorV2Metric(&bucket.Metrics, hideTP)
				}
			}
		}
	}
	if filter.ModelView && s.checks != nil {
		result.CheckStatuses = s.checks.statuses(ctx, result)
	}
	return result, nil
}

// A card describes observed requests, not statistical certainty. Reuse the
// configured scoring budgets/weights while allowing one real sample to be
// displayed. Retain the configured minimum and flag low confidence explicitly.
// Empty/ignored-only buckets stay unknown, as do absent TTFT/cache measurements.
func channelMonitorV2ObservedHealth(metrics ChannelMonitorV2Metric, thresholds ChannelMonitorV2HealthThresholds) ChannelMonitorV2Health {
	thresholds = NormalizeChannelMonitorV2HealthThresholds(thresholds)
	observed := thresholds
	observed.MinimumSample = 1
	health := ChannelMonitorV2HealthForWithThresholds(metrics, observed)
	health.MinimumSample = thresholds.MinimumSample
	health.Thresholds = thresholds
	if metrics.RequestCount > 0 {
		health.SampleLimited = metrics.RequestCount < thresholds.MinimumSample ||
			(health.TTFTScore != nil && metrics.TTFT.SampleCount < thresholds.MinimumSample) ||
			(health.CacheScore != nil && metrics.CacheRateDenominator < thresholds.MinimumSample)
	}
	return health
}

func selectChannelMonitorV2GroupCards(matrix *ChannelMonitorV2Matrix) *ChannelMonitorV2GroupCards {
	groups := make(map[int64]ChannelMonitorV2MatrixRow)
	for _, row := range matrix.Items {
		if row.GroupID == nil || *row.GroupID <= 0 {
			continue
		}
		current, ok := groups[*row.GroupID]
		if !ok || betterChannelMonitorV2CardModel(row, current) {
			groups[*row.GroupID] = row
		}
	}
	result := &ChannelMonitorV2GroupCards{Coverage: matrix.Coverage, Items: make([]ChannelMonitorV2GroupCard, 0, len(groups))}
	for _, row := range groups {
		hasTraffic := row.Metrics.RequestCount > 0
		if !hasTraffic {
			row.Model = ""
		}
		history := matrix.HistoryByGroup[*row.GroupID]
		row.Buckets = make([]ChannelMonitorV2TrendPoint, 0, len(history))
		var successes, requests int64
		for _, bucket := range history {
			if bucket.Metrics.RequestCount > 0 {
				row.Buckets = append(row.Buckets, bucket)
				successes += bucket.Metrics.SuccessRequests
				requests += bucket.Metrics.RequestCount
			}
		}
		var groupSuccessRate *float64
		if requests > 0 {
			rate := float64(successes) / float64(requests)
			groupSuccessRate = &rate
		}
		result.Items = append(result.Items, ChannelMonitorV2GroupCard{
			ChannelMonitorV2MatrixRow: row,
			GroupSuccessRate:          groupSuccessRate,
			HasTraffic:                hasTraffic,
			HasCacheSamples:           hasTraffic && row.Metrics.CacheRateDenominator > 0,
		})
	}
	sort.Slice(result.Items, func(i, j int) bool {
		a, b := result.Items[i], result.Items[j]
		if a.Platform != b.Platform {
			return a.Platform < b.Platform
		}
		if a.GroupName != b.GroupName {
			return a.GroupName < b.GroupName
		}
		return *a.GroupID < *b.GroupID
	})
	return result
}

func betterChannelMonitorV2CardModel(a, b ChannelMonitorV2MatrixRow) bool {
	// A sampled model always beats an empty configured placeholder. Prefer a
	// meaningful cache denominator, then highest cache rate. Ties favor more
	// traffic, then model name, so refreshes cannot randomly shuffle the choice.
	aTraffic, bTraffic := a.Metrics.RequestCount > 0, b.Metrics.RequestCount > 0
	if aTraffic != bTraffic {
		return aTraffic
	}
	aCache, bCache := a.Metrics.CacheRateDenominator > 0, b.Metrics.CacheRateDenominator > 0
	if aCache != bCache {
		return aCache
	}
	if aCache && a.Metrics.CacheRate != b.Metrics.CacheRate {
		return a.Metrics.CacheRate > b.Metrics.CacheRate
	}
	if a.Metrics.RequestCount != b.Metrics.RequestCount {
		return a.Metrics.RequestCount > b.Metrics.RequestCount
	}
	return a.Model < b.Model
}
