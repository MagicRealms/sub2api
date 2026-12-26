package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Retain zero-cost calls with usage. Exclude probes and empty failures from both views.
const opsAccountUsagePredicate = channelMonitorV2NotUsageProbe + `
   AND (ul.actual_cost > 0 OR ul.total_cost > 0 OR ul.input_tokens > 0 OR ul.output_tokens > 0
        OR ul.cache_creation_tokens > 0 OR ul.cache_read_tokens > 0 OR ul.image_count > 0 OR ul.video_count > 0)`

// Aggregate by the serving account before looking at current memberships. One
// account can belong to several groups, can move groups, or can be deleted.
func (r *opsRepository) GetDashboardAccountStats(ctx context.Context, filter *service.OpsDashboardFilter) ([]service.OpsAccountStatsItem, error) {
	if r == nil || r.db == nil || filter == nil {
		return nil, fmt.Errorf("account statistics require an ops repository and filter")
	}
	join, where, args, next := buildUsageWhere(filter, filter.StartTime.UTC(), filter.EndTime.UTC(), 1)
	// Only use current membership to fill in accounts with no traffic. Follow
	// the dashboard's explicit-group override and group-first platform scope.
	idleScope := "NOT COALESCE(g.exclude_from_ops, FALSE)"
	if filter.GroupID != nil {
		idleScope = fmt.Sprintf("ag.group_id = $%d", next)
		args = append(args, *filter.GroupID)
		next++
	}
	if platform := strings.ToLower(strings.TrimSpace(filter.Platform)); platform != "" {
		idleScope += fmt.Sprintf(" AND COALESCE(NULLIF(g.platform,''), a.platform) = $%d", next)
		args = append(args, platform)
	}

	query := `
WITH stats AS (
 SELECT ul.account_id,
   COUNT(*) AS requests,
   SUM(ul.input_tokens::bigint + ul.cache_creation_tokens::bigint + ul.cache_read_tokens::bigint)::bigint AS prompt,
   SUM(ul.cache_read_tokens) AS cached,
   SUM(ul.output_tokens) AS output,
   (1000.0 * SUM(ul.output_tokens) FILTER (WHERE ul.duration_ms > 0 AND ul.output_tokens > 0)
     / NULLIF(SUM(ul.duration_ms) FILTER (WHERE ul.duration_ms > 0 AND ul.output_tokens > 0),0))::float8 AS tps,
   AVG(ul.duration_ms) FILTER (WHERE ul.duration_ms > 0)::float8 AS duration,
   COUNT(*) FILTER (WHERE ul.first_token_ms >= 0) AS samples,
   percentile_cont(ARRAY[0.5,0.95]) WITHIN GROUP (ORDER BY ul.first_token_ms)
     FILTER (WHERE ul.first_token_ms >= 0) AS first_token,
   AVG(ul.first_token_ms) FILTER (WHERE ul.first_token_ms >= 0)::float8 AS avg_first,
   MAX(ul.created_at) AS last_request
 FROM usage_logs ul
 ` + join + `
 ` + where + `
   AND ` + opsAccountUsagePredicate + `
 GROUP BY ul.account_id
), current_accounts AS (
 SELECT DISTINCT a.id
 FROM accounts a
 LEFT JOIN account_groups ag ON ag.account_id = a.id
 LEFT JOIN groups g ON g.id = ag.group_id
 WHERE a.deleted_at IS NULL AND g.deleted_at IS NULL AND ` + idleScope + `
)
SELECT a.id, a.name, a.platform, a.deleted_at IS NOT NULL,
 COALESCE(s.requests,0), COALESCE(s.prompt,0), COALESCE(s.cached,0),
 (100.0 * s.cached / NULLIF(s.prompt,0))::float8,
 COALESCE(s.output,0), s.tps, s.duration, COALESCE(s.samples,0),
 s.first_token[1], s.avg_first, s.first_token[2], s.last_request
FROM accounts a
LEFT JOIN stats s ON s.account_id = a.id
LEFT JOIN current_accounts ca ON ca.id = a.id
WHERE s.account_id IS NOT NULL OR ca.id IS NOT NULL
ORDER BY s.requests DESC NULLS LAST, a.id`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]service.OpsAccountStatsItem, 0, 32)
	for rows.Next() {
		var item service.OpsAccountStatsItem
		if err := rows.Scan(&item.AccountID, &item.AccountName, &item.Platform, &item.Deleted,
			&item.RequestCount, &item.TotalPromptTokens, &item.TotalCacheReadTokens, &item.CacheHitRate,
			&item.TotalOutputTokens, &item.AvgTokensPerSec, &item.AvgDurationMs, &item.RequestsWithFirstToken,
			&item.MedianFirstTokenMs, &item.AvgFirstTokenMs, &item.P95FirstTokenMs, &item.LastRequestAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *opsRepository) GetDashboardAccountRequests(ctx context.Context, filter *service.OpsDashboardFilter, accountID int64) ([]service.OpsAccountRequest, error) {
	if r == nil || r.db == nil || filter == nil || accountID <= 0 {
		return nil, fmt.Errorf("account requests require an ops repository, filter and account")
	}
	join, where, args, next := buildUsageWhere(filter, filter.StartTime.UTC(), filter.EndTime.UTC(), 1)
	query := `
SELECT ul.created_at, COALESCE(grp.name,''), COALESCE(NULLIF(ul.requested_model,''),ul.model),
 ul.request_type, ul.stream, ul.openai_ws_mode,
 ul.input_tokens::bigint + ul.cache_creation_tokens::bigint + ul.cache_read_tokens::bigint,
 ul.output_tokens, ul.cache_read_tokens, ul.actual_cost, ul.rate_multiplier,
 CASE WHEN ul.first_token_ms >= 0 THEN ul.first_token_ms END,
 CASE WHEN ul.duration_ms > 0 THEN ul.duration_ms END
FROM usage_logs ul
LEFT JOIN groups grp ON grp.id = ul.group_id
` + join + `
` + where + `
 AND ` + opsAccountUsagePredicate + fmt.Sprintf(" AND ul.account_id = $%d", next) + `
ORDER BY ul.created_at DESC, ul.id DESC
LIMIT 5`
	rows, err := r.db.QueryContext(ctx, query, append(args, accountID)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]service.OpsAccountRequest, 0, 5)
	for rows.Next() {
		var item service.OpsAccountRequest
		var usage service.UsageLog
		if err := rows.Scan(&item.CreatedAt, &item.GroupName, &item.Model, &usage.RequestType, &usage.Stream, &usage.OpenAIWSMode,
			&item.PromptTokens, &item.OutputTokens, &item.CacheReadTokens, &item.ActualCost, &item.RateMultiplier,
			&item.FirstTokenMs, &item.DurationMs); err != nil {
			return nil, err
		}
		item.RequestType = usage.EffectiveRequestType().String()
		items = append(items, item)
	}
	return items, rows.Err()
}
