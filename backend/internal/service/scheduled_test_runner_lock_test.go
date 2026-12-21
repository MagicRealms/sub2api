//go:build unit

package service

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type countingPlanRepo struct {
	ScheduledTestPlanRepository
	listDue   atomic.Int64
	onListDue func()
}

func (r *countingPlanRepo) ListDue(context.Context, time.Time) ([]*ScheduledTestPlan, error) {
	r.listDue.Add(1)
	if r.onListDue != nil {
		r.onListDue()
	}
	return nil, nil
}

type countingIQResultRepo struct {
	ScheduledTestResultRepository
	recoveries atomic.Int64
}

func (r *countingIQResultRepo) FailStaleChannelIQRunning(context.Context, time.Time) (int64, error) {
	r.recoveries.Add(1)
	return 0, nil
}

func TestScheduledTestRunner_SkipsWhilePeerRuns(t *testing.T) {
	ctx := context.Background()
	cache := &fakeLeaderLockCache{}
	repo := &countingPlanRepo{}
	results := &countingIQResultRepo{}
	runner := NewScheduledTestRunnerService(repo, NewScheduledTestService(repo, results), nil, nil, nil)
	runner.SetLeaderLock(cache, nil)

	ok, err := cache.TryAcquireLeaderLock(ctx, scheduledTestRunnerLeaderLockKey, "peer", time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	runner.runDuePlans()
	require.Zero(t, results.recoveries.Load(), "a peer holds the lock: stale IQ results must not be changed")
	require.Zero(t, repo.listDue.Load(), "a peer holds the lock: due plans must not be scanned")

	require.NoError(t, cache.ReleaseLeaderLock(ctx, scheduledTestRunnerLeaderLockKey, "peer"))
	repo.onListDue = func() {
		require.Equal(t, runner.instanceID, cache.heldBy(scheduledTestRunnerLeaderLockKey))
	}
	runner.runDuePlans()
	require.EqualValues(t, 1, results.recoveries.Load())
	require.EqualValues(t, 1, repo.listDue.Load())
	require.Empty(t, cache.heldBy(scheduledTestRunnerLeaderLockKey))
}

func TestScheduledTestRunner_NoLockRunsUngated(t *testing.T) {
	repo := &countingPlanRepo{}
	results := &countingIQResultRepo{}
	runner := NewScheduledTestRunnerService(repo, NewScheduledTestService(repo, results), nil, nil, nil)
	runner.runDuePlans()
	require.EqualValues(t, 1, results.recoveries.Load())
	require.EqualValues(t, 1, repo.listDue.Load())
}
