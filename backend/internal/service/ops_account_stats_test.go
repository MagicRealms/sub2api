package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpsAccountStatsMonitoringScope(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	baseline := start.Add(time.Hour)
	s := &OpsService{cfg: &config.Config{}, opsRepo: &opsRepoMock{}}
	filter := &OpsDashboardFilter{StartTime: start, EndTime: start.Add(2 * time.Hour)}
	_, err := s.GetDashboardAccountStats(context.Background(), filter)
	require.ErrorIs(t, err, ErrOpsDisabled)
	_, err = s.GetDashboardAccountRequests(context.Background(), filter, 1)
	require.ErrorIs(t, err, ErrOpsDisabled)
	_, err = s.GetDashboardGroupStats(context.Background(), filter)
	require.ErrorIs(t, err, ErrOpsDisabled)
	s.cfg.Ops.Enabled = true
	s.cfg.Ops.MonitoringStartAt = baseline.Format(time.RFC3339)
	r, err := s.GetDashboardAccountStats(context.Background(), filter)
	require.NoError(t, err)
	require.Equal(t, baseline, r.StartTime)
	require.Equal(t, start, filter.StartTime)
	require.Equal(t, filter.EndTime, r.EndTime)
	g, err := s.GetDashboardGroupStats(context.Background(), filter)
	require.NoError(t, err)
	require.Equal(t, baseline, g.StartTime)
	require.Equal(t, filter.EndTime, g.EndTime)
	_, err = s.GetDashboardAccountRequests(context.Background(), filter, 0)
	require.Error(t, err)
	_, err = s.GetDashboardAccountRequests(context.Background(), filter, 1)
	require.NoError(t, err)
	badID := int64(-1)
	for _, f := range []*OpsDashboardFilter{nil, {}, {StartTime: baseline, EndTime: start}, {StartTime: start, EndTime: start.Add(31 * 24 * time.Hour)}, {StartTime: start, EndTime: baseline, GroupID: &badID}} {
		_, err = s.GetDashboardAccountStats(context.Background(), f)
		require.Error(t, err)
		_, err = s.GetDashboardGroupStats(context.Background(), f)
		require.Error(t, err)
		_, err = s.GetDashboardAccountRequests(context.Background(), f, 1)
		require.Error(t, err)
	}
}
