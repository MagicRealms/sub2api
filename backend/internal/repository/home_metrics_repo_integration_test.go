//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestHomeMetricsRepositoryDailyUsage(t *testing.T) {
	ctx := context.Background()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.ExecContext(ctx, `CREATE TEMP TABLE usage_logs (
		created_at timestamptz NOT NULL, input_tokens int NOT NULL, output_tokens int NOT NULL,
		cache_creation_tokens int NOT NULL, cache_read_tokens int NOT NULL, first_token_ms int
	) ON COMMIT DROP`)
	require.NoError(t, err)
	start := usagestats.DashboardDay(time.Date(2026, time.December, 9, 8, 0, 0, 0, time.UTC))
	end := start.AddDate(0, 0, 1)
	repo := &homeMetricsRepository{db: tx}
	empty, err := repo.DailyUsage(ctx, start, end)
	require.NoError(t, err)
	require.Equal(t, service.HomeUsageMetrics{}, empty)

	_, err = tx.ExecContext(ctx, `INSERT INTO usage_logs VALUES
		($1::timestamptz - interval '1 second', 5000, 0, 0, 0, 9999),
		($1, 2147483647, 10, 3, 7, 0),
		($1, 12, 20, 1, 2, 101),
		($1, 1, 2, 3, 4, 200),
		($1, 1, 2, 0, 0, 900),
		($1, 1, 2, 0, 0, NULL),
		($1, 2, 4, 0, 0, -1),
		($2, 5000, 0, 0, 0, 9999)`, start, end)
	require.NoError(t, err)
	stats, err := repo.DailyUsage(ctx, start, end)
	require.NoError(t, err)
	require.Equal(t, int64(6), stats.Requests)
	require.Equal(t, int64(2147483724), stats.Tokens)
	require.NotNil(t, stats.FirstTokenP50MS)
	require.Equal(t, int64(151), *stats.FirstTokenP50MS)
	require.NotNil(t, stats.FirstTokenAvgMS)
	require.Equal(t, int64(300), *stats.FirstTokenAvgMS)

	_, err = tx.ExecContext(ctx, `UPDATE usage_logs SET first_token_ms = NULL WHERE first_token_ms >= 0`)
	require.NoError(t, err)
	stats, err = repo.DailyUsage(ctx, start, end)
	require.NoError(t, err)
	require.Equal(t, int64(6), stats.Requests)
	require.Nil(t, stats.FirstTokenP50MS)
	require.Nil(t, stats.FirstTokenAvgMS)
}
