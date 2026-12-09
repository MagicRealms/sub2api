//go:build unit

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type homeUsageFunc func(context.Context, time.Time, time.Time) (HomeUsageMetrics, error)

func (load homeUsageFunc) DailyUsage(ctx context.Context, start, end time.Time) (HomeUsageMetrics, error) {
	return load(ctx, start, end)
}

func TestHomeMetricsCacheUsesBeijingDay(t *testing.T) {
	beforeMidnight := time.Date(2026, time.December, 9, 15, 59, 55, 0, time.UTC)
	now := beforeMidnight
	var bounds []time.Time
	repo := homeUsageFunc(func(_ context.Context, start, end time.Time) (HomeUsageMetrics, error) {
		bounds = append(bounds, start.UTC(), end.UTC())
		return HomeUsageMetrics{Requests: int64(len(bounds) / 2), Tokens: 100}, nil
	})
	plaza := newPlazaService(
		[]Channel{plazaPricedChannel(1, "active", []int64{10}, PlatformOpenAI, "public-model")},
		[]Group{{ID: 10, Platform: PlatformOpenAI}}, nil)
	svc := NewHomeMetricsService(repo, plaza)
	svc.now = func() time.Time { return now }
	ctx := context.Background()
	for _, step := range []struct {
		elapsed  time.Duration
		requests int64
	}{
		{0, 1},
		{time.Second, 1},
		{5 * time.Second, 2},
		{4*time.Second + homeMetricsTTL, 2},
		{5*time.Second + homeMetricsTTL, 3},
	} {
		now = beforeMidnight.Add(step.elapsed)
		metrics, err := svc.Get(ctx)
		require.NoError(t, err)
		require.Equal(t, step.requests, metrics.Requests)
		require.Equal(t, int64(100), metrics.Tokens)
		require.Equal(t, 1, metrics.ModelCount)
		require.Nil(t, metrics.FirstTokenP50MS)
		require.Nil(t, metrics.FirstTokenAvgMS)
	}
	previousDay := time.Date(2026, time.December, 8, 16, 0, 0, 0, time.UTC)
	currentDay := previousDay.AddDate(0, 0, 1)
	nextDay := currentDay.AddDate(0, 0, 1)
	require.Equal(t, []time.Time{previousDay, currentDay, currentDay, nextDay, currentDay, nextDay}, bounds)
}

func TestHomeMetricsRefreshSurvivesCanceledViewer(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var loads atomic.Int64
	repo := homeUsageFunc(func(ctx context.Context, _, _ time.Time) (HomeUsageMetrics, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		select {
		case <-ctx.Done():
			return HomeUsageMetrics{}, ctx.Err()
		case <-release:
			return HomeUsageMetrics{Requests: 42}, nil
		}
	})
	svc := NewHomeMetricsService(repo, newPlazaService(nil, nil, nil))
	svc.now = func() time.Time { return time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	firstResult := make(chan error, 1)
	go func() {
		_, err := svc.Get(ctx)
		firstResult <- err
	}()
	<-started
	cancel()
	require.ErrorIs(t, <-firstResult, context.Canceled)
	close(release)
	metrics, err := svc.Get(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(42), metrics.Requests)
	require.Equal(t, int64(1), loads.Load())
}

func TestHomeMetricsCachesTransientErrorsBriefly(t *testing.T) {
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	queryError := errors.New("usage storage unavailable")
	loads := 0
	repo := homeUsageFunc(func(_ context.Context, _, _ time.Time) (HomeUsageMetrics, error) {
		loads++
		if loads == 1 {
			return HomeUsageMetrics{}, queryError
		}
		return HomeUsageMetrics{}, nil
	})
	svc := NewHomeMetricsService(repo, newPlazaService(nil, nil, nil))
	svc.now = func() time.Time { return now }
	ctx := context.Background()
	_, err := svc.Get(ctx)
	require.ErrorIs(t, err, queryError)
	_, err = svc.Get(ctx)
	require.ErrorIs(t, err, queryError)
	require.Equal(t, 1, loads)
	now = now.Add(homeMetricsErrorTTL)
	metrics, err := svc.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, HomeMetrics{}, metrics)
	require.Equal(t, 2, loads)
}
