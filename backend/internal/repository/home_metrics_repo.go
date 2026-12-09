package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type homeMetricsRepository struct {
	db sqlQueryer
}

func NewHomeMetricsRepository(db *sql.DB) service.HomeMetricsRepository {
	return &homeMetricsRepository{db: db}
}

func (repo *homeMetricsRepository) DailyUsage(ctx context.Context, start, end time.Time) (service.HomeUsageMetrics, error) {
	const query = `
		SELECT COUNT(*),
			COALESCE(SUM(input_tokens::bigint + output_tokens + cache_creation_tokens + cache_read_tokens), 0),
			ROUND((PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY first_token_ms)
				FILTER (WHERE first_token_ms >= 0))::numeric)::bigint,
			ROUND(AVG(first_token_ms) FILTER (WHERE first_token_ms >= 0))::bigint
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2`
	var usage service.HomeUsageMetrics
	err := scanSingleRow(ctx, repo.db, query, []any{start, end},
		&usage.Requests, &usage.Tokens, &usage.FirstTokenP50MS, &usage.FirstTokenAvgMS)
	return usage, err
}
