package service

import (
	"context"
	"sort"
	"time"
)

// Restrict this policy to ordinary OpenAI text selection. A continuation with
// an owner and the final fallback pool must keep their original checks.
func useOpenAIBalancedScheduling(ctx context.Context, groupID *int64, platform string, images OpenAIImagesCapability, text bool) bool {
	policy, ok := ctx.Value(openAIGroupPrivacyRequirementContextKey{}).(openAIGroupPrivacyRequirement)
	_, media := ctx.Value(openAIProfitControlSuppressCtxKey{}).(struct{})
	return ok && policy.balanced && groupID != nil && *groupID > 0 && policy.groupID == *groupID &&
		platform == PlatformOpenAI && images == "" && text && !media && !IsAccountFinalFallbackAttempt(ctx)
}

type balancedSelectionKey struct{}

// Serialize the short read-and-reserve step per group, never the upstream call
// or a wait for a slot. Concurrent arrivals then see the preceding reservation.
// Redis still enforces the hard limit across processes.
type balancedGroupTurn struct {
	busy chan struct{}
	last int64
}

func (s *defaultOpenAIAccountScheduler) selectBalanced(ctx context.Context, req OpenAIAccountScheduleRequest, accounts []*Account, budget *openAISelectionProbeBudget, stats openAISelectionFilterStats) (*AccountSelectionResult, int, int, float64, error) {
	key := derefGroupID(req.GroupID)
	value, ok := s.balancedTurns.Load(key)
	if !ok {
		value, _ = s.balancedTurns.LoadOrStore(key, &balancedGroupTurn{busy: make(chan struct{}, 1)})
	}
	turn := value.(*balancedGroupTurn)
	select {
	case turn.busy <- struct{}{}:
		defer func() { <-turn.busy }()
	case <-ctx.Done():
		return nil, 0, 0, 0, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, 0, 0, err
	}
	req.balancedAfter = turn.last
	var loads map[int64]*AccountLoadInfo
	if concurrency := s.service.concurrencyService; concurrency != nil {
		loads, _ = concurrency.GetAccountsLoadBatchFresh(ctx, buildOpenAIAccountLoadRequest(accounts))
	}
	budget.enableLimit()
	attempt := s.trySelectByLoadBalancePool(ctx, req, accounts, loads, budget)
	result, count, k, skew, err := attempt.result, attempt.candidateCount, attempt.topK, attempt.loadSkew, attempt.err
	if result == nil && err == nil {
		result, count, k, skew, err = s.finishLoadBalanceSelectionFallback(ctx, req, attempt, budget, stats)
	}
	if err == nil && result != nil && result.Account != nil {
		turn.last = result.Account.ID
	}
	return result, count, k, skew, err
}

// Compare the tighter of the two observed windows. Missing or stale data
// gets a neutral estimate, not a fictitious full allowance.
func balancedHeadroom(a *Account, now time.Time) float64 {
	if len(a.Extra) == 0 || openAIQuotaHeadroomSnapshotStale(a.Extra, now) {
		return openAIQuotaHeadroomNeutralFactor
	}
	short, long := openAICanonicalQuotaWindows(a.Extra, now)
	used := -1.0
	for _, w := range []openAICanonicalQuotaWindow{short, long} {
		if w.hasUsed && !w.reset && w.usedPercent > used {
			used = w.usedPercent
		}
	}
	if used < 0 {
		return openAIQuotaHeadroomNeutralFactor
	}
	return 1 - clamp01(used/100)
}

func (s *defaultOpenAIAccountScheduler) balancedOrder(req OpenAIAccountScheduleRequest, plan openAIAccountLoadPlan) []openAIAccountCandidateScore {
	order := append([]openAIAccountCandidateScore(nil), plan.candidates...)
	now := time.Now()
	// Once an upstream has signalled capacity pressure, use round-robin at
	// equal load. Ranking cooling accounts last would keep sending every
	// serial request to the only account without a hint.
	rotate := false
	for i := range order {
		c := &order[i]
		c.score = balancedHeadroom(c.account, now)
		if !rotate && s.service.isOpenAIAccountModelRuntimeBlocked(c.account, req.RequestedModel) {
			rotate = true
		}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if req.RequireCompact {
			x, y := openAICompactSupportTier(a.account), openAICompactSupportTier(b.account)
			if x != y {
				return x > y
			}
		}
		if a.loadInfo.CurrentConcurrency != b.loadInfo.CurrentConcurrency {
			return a.loadInfo.CurrentConcurrency < b.loadInfo.CurrentConcurrency
		}
		if a.loadInfo.WaitingCount != b.loadInfo.WaitingCount {
			return a.loadInfo.WaitingCount < b.loadInfo.WaitingCount
		}
		if !rotate && a.score != b.score {
			return a.score > b.score
		}
		x, y := a.account.ID, b.account.ID
		if (x > req.balancedAfter) != (y > req.balancedAfter) {
			return x > req.balancedAfter
		}
		return x < y
	})
	if req.RequireCompact && s.service.schedulerSnapshot != nil {
		order = append(order, sortOpenAICompactRetryCandidates(plan.staleSnapshotCompactRetry)...)
	}
	return order
}
