package service

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/singleflight"
)

const (
	homeMetricsTTL      = time.Minute
	homeMetricsErrorTTL = 15 * time.Second
	homeMetricsTimeout  = 5 * time.Second
)

type HomeUsageMetrics struct {
	Requests        int64  `json:"today_requests"`
	Tokens          int64  `json:"today_tokens"`
	FirstTokenP50MS *int64 `json:"today_first_token_p50_ms"`
	FirstTokenAvgMS *int64 `json:"today_first_token_avg_ms"`
}

type HomeMetrics struct {
	HomeUsageMetrics
	ModelCount int `json:"model_count"`
}

type HomeMetricsRepository interface {
	DailyUsage(ctx context.Context, start, end time.Time) (HomeUsageMetrics, error)
}

type homeMetricsSnapshot struct {
	metrics   HomeMetrics
	err       error
	day       time.Time
	expiresAt time.Time
}

type HomeMetricsService struct {
	repo    HomeMetricsRepository
	plaza   *ModelPlazaService
	now     func() time.Time
	cache   atomic.Pointer[homeMetricsSnapshot]
	refresh singleflight.Group
}

func NewHomeMetricsService(repo HomeMetricsRepository, plaza *ModelPlazaService) *HomeMetricsService {
	return &HomeMetricsService{repo: repo, plaza: plaza, now: time.Now}
}

func (svc *HomeMetricsService) cached(day, now time.Time) *homeMetricsSnapshot {
	entry := svc.cache.Load()
	if entry != nil && entry.day.Equal(day) && now.Before(entry.expiresAt) {
		return entry
	}
	return nil
}

func (svc *HomeMetricsService) Get(ctx context.Context) (HomeMetrics, error) {
	if err := ctx.Err(); err != nil {
		return HomeMetrics{}, err
	}
	now := svc.now()
	day := usagestats.DashboardDay(now)
	if entry := svc.cached(day, now); entry != nil {
		return entry.metrics, entry.err
	}

	result := svc.refresh.DoChan(day.Format(time.DateOnly), func() (any, error) {
		if entry := svc.cached(day, svc.now()); entry != nil {
			return entry, nil
		}
		refreshCtx, cancel := context.WithTimeout(context.Background(), homeMetricsTimeout)
		defer cancel()
		usage, err := svc.repo.DailyUsage(refreshCtx, day, day.AddDate(0, 0, 1))
		metrics := HomeMetrics{HomeUsageMetrics: usage}
		if err == nil {
			metrics.ModelCount, err = svc.plaza.CountPublicModels(refreshCtx)
		}
		ttl := homeMetricsTTL
		if err != nil {
			slog.Warn("home_metrics_refresh_failed", "error", err)
			ttl = homeMetricsErrorTTL
		}
		finishedAt := svc.now()
		entry := &homeMetricsSnapshot{metrics: metrics, err: err, day: day, expiresAt: finishedAt.Add(ttl)}
		if usagestats.DashboardDay(finishedAt).Equal(day) {
			svc.cache.Store(entry)
		}
		return entry, nil
	})
	select {
	case <-ctx.Done():
		return HomeMetrics{}, ctx.Err()
	case value := <-result:
		entry := value.Val.(*homeMetricsSnapshot)
		return entry.metrics, entry.err
	}
}
