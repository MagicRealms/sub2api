package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

const balancedModel = "gpt-6.3-astra"

type balancedSlots struct{ strictPriorityAtomicSlots }

func (c *balancedSlots) GetAccountsLoadBatch(_ context.Context, accounts []AccountWithConcurrency) (map[int64]*AccountLoadInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[int64]*AccountLoadInfo)
	for _, a := range accounts {
		out[a.ID] = &AccountLoadInfo{AccountID: a.ID, CurrentConcurrency: c.active[a.ID]}
	}
	return out, nil
}

func balancedTestService(t *testing.T) (*OpenAIGatewayService, []Account, context.Context) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	svc, accounts := strictPriorityTestService()
	svc.cfg.Gateway.OpenAIWS.LBTopK = 1
	svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("false")
	svc.rateLimitService.SetAccountRuntimeBlocker(svc)
	svc.ensureOpenAIAccountScheduler()
	for i := range accounts {
		accounts[i].Concurrency = 5
	}
	g := &Group{ID: strictPriorityTestGroup, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, BalancedSchedulingEnabled: true}
	return svc, accounts, context.WithValue(context.Background(), ctxkey.Group, g)
}

func balancedPick(ctx context.Context, svc *OpenAIGatewayService, excluded map[int64]struct{}) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	id := strictPriorityTestGroup
	return svc.SelectAccountWithScheduler(ctx, &id, "", "one-session", balancedModel, excluded, OpenAIUpstreamTransportAny, false)
}

func TestOpenAIBalancedConcurrentReservations(t *testing.T) {
	svc, accounts, ctx := balancedTestService(t)
	slots := &balancedSlots{strictPriorityAtomicSlots{active: map[int64]int{}, peak: map[int64]int{}}}
	svc.concurrencyService = NewConcurrencyService(slots)
	for i := range accounts {
		accounts[i].Extra = map[string]any{"codex_usage_updated_at": time.Now().Format(time.RFC3339), "codex_5h_used_percent": float64(i * 20)}
	}
	results := make(chan *AccountSelectionResult, 6)
	for range 6 {
		go func() {
			sel, d, err := balancedPick(ctx, svc, nil)
			if err != nil || d.Layer != openAIAccountScheduleLayerBalanced || !d.PreferOrderedFailover() {
				t.Errorf("selection: %v, %v", d, err)
			}
			results <- sel
		}()
	}
	for range 6 {
		r := <-results
		require.NotNil(t, r)
		require.True(t, r.Acquired)
		defer r.ReleaseFunc()
	}
	for _, a := range accounts {
		require.Equal(t, 2, slots.active[a.ID])
	}
}

func TestOpenAIBalancedRotatesAfterCapacityWithoutClearingOtherGroups(t *testing.T) {
	svc, accounts, ctx := balancedTestService(t)
	for _, a := range accounts {
		svc.handleOpenAIAccountUpstreamError(ctx, &a, 503, http.Header{"Retry-After": {"304"}}, []byte(`{"error":{"message":"Our servers are currently overloaded. Please try again later."}}`), balancedModel)
		require.True(t, svc.isOpenAIAccountRequestRuntimeBlocked(&a, balancedModel))
	}
	hints := svc.rateLimitService.OpenAIModelCapacityUntil([]int64{accounts[0].ID})
	require.Len(t, hints, 1)
	require.True(t, hints[accounts[0].ID][balancedModel].After(time.Now()))
	for i := range 6 {
		sel, _, err := balancedPick(ctx, svc, nil)
		require.NoError(t, err)
		require.Equal(t, accounts[i%3].ID, sel.Account.ID)
		sel.ReleaseFunc()
	}
	excluded := map[int64]struct{}{}
	for range 3 {
		sel, _, err := balancedPick(ctx, svc, excluded)
		require.NoError(t, err)
		require.NotContains(t, excluded, sel.Account.ID)
		excluded[sel.Account.ID] = struct{}{}
		sel.ReleaseFunc()
	}
	_, _, err := balancedPick(ctx, svc, excluded)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
	_, _, err = balancedPick(context.Background(), svc, nil)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
	svc.ReportOpenAIAccountScheduleResult(&accounts[0], balancedModel, true, nil)
	require.True(t, svc.isOpenAIAccountRequestRuntimeBlocked(&accounts[0], balancedModel))
}

func TestOpenAIBalancedPartialCapacityDoesNotPinRemainingAccount(t *testing.T) {
	svc, accounts, ctx := balancedTestService(t)
	for _, a := range accounts[:2] {
		svc.getOpenAIAccountModelTransientState().recordCapacityHint(a.ID, balancedModel, time.Now(), 5*time.Minute)
	}
	for i := range 6 {
		sel, _, err := balancedPick(ctx, svc, nil)
		require.NoError(t, err)
		require.Equal(t, accounts[i%3].ID, sel.Account.ID)
		sel.ReleaseFunc()
	}
}

func TestOpenAIBalancedHeadroomAndHardLimits(t *testing.T) {
	svc, accounts, ctx := balancedTestService(t)
	for i, used := range []float64{91, 60, 18} {
		accounts[i].Extra = map[string]any{"codex_usage_updated_at": time.Now().Format(time.RFC3339), "codex_5h_used_percent": used, "codex_7d_used_percent": float64(2)}
	}
	sel, _, err := balancedPick(ctx, svc, nil)
	require.NoError(t, err)
	require.Equal(t, accounts[2].ID, sel.Account.ID)
	sel.ReleaseFunc()
	until := time.Now().Add(time.Hour)
	accounts[2].RateLimitResetAt = &until
	accounts[1].Schedulable = false
	sel, _, err = balancedPick(ctx, svc, nil)
	require.NoError(t, err)
	require.Equal(t, accounts[0].ID, sel.Account.ID)
	sel.ReleaseFunc()
	for range 2 {
		svc.recordOpenAIAccountModelTransientFailure(&accounts[0], balancedModel, time.Now())
	}
	_, _, err = balancedPick(ctx, svc, nil)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
}

func TestOpenAIBalancedScopeAndRequiredOwner(t *testing.T) {
	svc, accounts, ctx := balancedTestService(t)
	id := strictPriorityTestGroup
	policy := svc.withOpenAIGroupPrivacyRequirement(ctx, &id)
	require.True(t, useOpenAIBalancedScheduling(policy, &id, PlatformOpenAI, "", true))
	require.False(t, useOpenAIBalancedScheduling(policy, &id, PlatformGrok, "", true))
	require.False(t, useOpenAIBalancedScheduling(policy, &id, PlatformOpenAI, OpenAIImagesCapabilityNative, true))
	require.False(t, useOpenAIBalancedScheduling(policy, &id, PlatformOpenAI, "", false))
	require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, id, "resp_bound", accounts[2].ID, time.Hour))
	sel, d, err := svc.SelectAccountWithScheduler(ctx, &id, "resp_bound", "", balancedModel, nil, OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, accounts[2].ID, sel.Account.ID)
	require.Equal(t, openAIAccountScheduleLayerPreviousResponse, d.Layer)
	sel.ReleaseFunc()
	_, _, err = svc.SelectAccountWithScheduler(ctx, &id, "resp_bound", "", balancedModel, map[int64]struct{}{accounts[2].ID: {}}, OpenAIUpstreamTransportAny, false)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
}
