package service

import (
	"context"
	"math"
	"time"
)

// Compare complete customer charges, not just nominal group multipliers. This
// also protects custom model prices, peak periods and independent image rates.
func higherOrderedRouteCost(actual, floor *CostBreakdown, rate, imageRate float64) *CostBreakdown {
	if floor == nil {
		return actual
	}
	// A discount may change which route sets the floor. Compare the two
	// customer charges both before and after applying each group's benefit.
	if actual != nil && (actual.beforeMembership > 0 || floor.beforeMembership > 0) {
		before := math.Max(math.Max(actual.beforeMembership, floor.beforeMembership), math.Max(actual.ActualCost, floor.ActualCost))
		if actual.ActualCost >= floor.ActualCost {
			actual.beforeMembership = before
		} else {
			floor.beforeMembership = before
		}
	}
	if actual != nil && actual.ActualCost >= floor.ActualCost {
		return actual
	}
	if floor.RoutingRateMultiplier == nil {
		floor.RoutingRateMultiplier = &rate
	}
	floor.RoutingImageMultiplier = &imageRate
	if actual != nil {
		upstreamTotal := actual.TotalCost
		floor.RoutingUpstreamTotalCost = &upstreamTotal
	}
	return floor
}

func orderedRouteAccountTotal(cost *CostBreakdown) float64 {
	if cost == nil {
		return 0
	}
	if cost.RoutingUpstreamTotalCost != nil {
		return *cost.RoutingUpstreamTotalCost
	}
	return cost.TotalCost
}

func orderedRoutingRecordedMultipliers(cost *CostBreakdown, rate, imageRate float64) (float64, float64) {
	if cost != nil && cost.RoutingRateMultiplier != nil {
		rate = *cost.RoutingRateMultiplier
	}
	if cost != nil && cost.RoutingImageMultiplier != nil {
		imageRate = *cost.RoutingImageMultiplier
	}
	return rate, imageRate
}

func (s *GatewayService) calculateRecordUsageCost(ctx context.Context, result *ForwardResult, key *APIKey, model string, rate, imageRate float64, at time.Time) *CostBreakdown {
	actual := s.calculateRecordUsageCostForGroup(ctx, result, key, model, rate, imageRate, at)
	media := result != nil && (result.ImageCount > 0 || result.Usage.ImageOutputTokens > 0 || result.AudioUsage != nil || result.CacheStorageTokenHours > 0 || result.SearchCount > 0)
	key.applyMemberCharge(actual, rate, media, at)
	floor := orderedRoutingFloorKey(key)
	if floor == nil {
		return actual
	}
	base := s.ResolveUserGroupRateMultiplier(ctx, key.UserID, *floor.GroupID, floor.Group.RateMultiplier)
	floorRate, floorImageRate := computePeakAwareMultipliers(floor, base, at)
	if key.RoutingModel != "" {
		model = key.RoutingModel
	}
	floorCost := s.calculateRecordUsageCostForGroup(ctx, result, floor, model, floorRate, floorImageRate, at)
	floor.applyMemberCharge(floorCost, floorRate, media, at)
	return higherOrderedRouteCost(actual, floorCost, floorRate, floorImageRate)
}

func (s *OpenAIGatewayService) calculateOpenAIRecordUsageCost(
	ctx context.Context, result *OpenAIForwardResult, key *APIKey, models []string,
	rate, imageRate, videoRate, searchRate float64, tokens UsageTokens,
	tier string, longContextGate *bool, longContextExempt bool, at time.Time,
) (*CostBreakdown, error) {
	actual, err := s.calculateOpenAIRecordUsageCostForGroup(ctx, result, key, models, rate, imageRate, videoRate, searchRate, tokens, tier, longContextGate, longContextExempt, at)
	if err != nil {
		return nil, err
	}
	media := result != nil && (result.ImageCount > 0 || result.Usage.ImageOutputTokens > 0 || result.VideoCount > 0 || result.AudioUsage != nil || result.WebSearchCalls > 0 || result.SearchCount > 0)
	floor := orderedRoutingFloorKey(key)
	if floor == nil {
		key.applyMemberCharge(actual, rate, media, at)
		return actual, nil
	}
	// Each group's Fast policy is evaluated independently before comparing.
	if groupBillsOpenAIFastAtStandard(key, &Account{Platform: PlatformOpenAI}, tier) {
		standard, e := s.calculateOpenAIRecordUsageCostForGroup(ctx, result, key, models, rate, imageRate, videoRate, searchRate, tokens, "", longContextGate, longContextExempt, at)
		if e != nil {
			return nil, e
		}
		actual.ActualCost = standard.ActualCost
	}
	base := s.ResolveUserGroupRateMultiplier(ctx, key.UserID, *floor.GroupID, floor.Group.RateMultiplier)
	floorRate, floorImageRate := computePeakAwareMultipliers(floor, base, at)
	floorVideoRate := resolveVideoRateMultiplier(floor, base)
	floorModels := models
	if key.RoutingModel != "" {
		floorModels = usageBillingModelCandidates(key.RoutingModel, models...)
	}
	floorCost, err := s.calculateOpenAIRecordUsageCostForGroup(ctx, result, floor, floorModels, floorRate, floorImageRate, floorVideoRate, base, tokens, tier, longContextGate, longContextExempt, at)
	if err != nil {
		return nil, err
	}
	if groupBillsOpenAIFastAtStandard(floor, &Account{Platform: PlatformOpenAI}, tier) {
		standard, e := s.calculateOpenAIRecordUsageCostForGroup(ctx, result, floor, floorModels, floorRate, floorImageRate, floorVideoRate, base, tokens, "", longContextGate, longContextExempt, at)
		if e != nil {
			return nil, e
		}
		floorCost.ActualCost = standard.ActualCost
	}
	key.applyMemberCharge(actual, rate, media, at)
	floor.applyMemberCharge(floorCost, floorRate, media, at)
	return higherOrderedRouteCost(actual, floorCost, floorRate, floorImageRate), nil
}
