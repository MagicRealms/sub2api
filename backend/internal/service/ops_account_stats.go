package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Missing measurements must stay distinct from measured zeroes.
type OpsAccountStatsItem struct {
	AccountID              int64      `json:"account_id"`
	AccountName            string     `json:"account_name"`
	Platform               string     `json:"platform"`
	Deleted                bool       `json:"deleted"`
	RequestCount           int64      `json:"request_count"`
	TotalPromptTokens      int64      `json:"total_prompt_tokens"`
	TotalCacheReadTokens   int64      `json:"total_cache_read_tokens"`
	CacheHitRate           *float64   `json:"cache_hit_rate"`
	TotalOutputTokens      int64      `json:"total_output_tokens"`
	AvgTokensPerSec        *float64   `json:"avg_tokens_per_sec"`
	AvgDurationMs          *float64   `json:"avg_duration_ms"`
	RequestsWithFirstToken int64      `json:"requests_with_first_token"`
	MedianFirstTokenMs     *float64   `json:"median_first_token_ms"`
	AvgFirstTokenMs        *float64   `json:"avg_first_token_ms"`
	P95FirstTokenMs        *float64   `json:"p95_first_token_ms"`
	LastRequestAt          *time.Time `json:"last_request_at"`
}

type OpsAccountStatsResponse struct {
	StartTime time.Time             `json:"start_time"`
	EndTime   time.Time             `json:"end_time"`
	Items     []OpsAccountStatsItem `json:"items"`
}

// OpsAccountRequest contains only the fields needed to compare recent requests.
// Keep user identifiers, keys, prompt contents and upstream details out of this projection.
type OpsAccountRequest struct {
	CreatedAt       time.Time `json:"created_at"`
	GroupName       string    `json:"group_name"`
	Model           string    `json:"model"`
	RequestType     string    `json:"request_type"`
	PromptTokens    int64     `json:"prompt_tokens"`
	OutputTokens    int64     `json:"output_tokens"`
	CacheReadTokens int64     `json:"cache_read_tokens"`
	ActualCost      float64   `json:"actual_cost"`
	RateMultiplier  float64   `json:"rate_multiplier"`
	FirstTokenMs    *int      `json:"first_token_ms"`
	DurationMs      *int      `json:"duration_ms"`
}

func (s *OpsService) accountStatsScope(ctx context.Context, filter *OpsDashboardFilter) (*OpsDashboardFilter, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if s.opsRepo == nil {
		return nil, infraerrors.ServiceUnavailable("OPS_REPO_UNAVAILABLE", "Ops repository not available")
	}
	if filter == nil || filter.StartTime.IsZero() || filter.EndTime.IsZero() || filter.StartTime.After(filter.EndTime) || filter.EndTime.Sub(filter.StartTime) > 30*24*time.Hour {
		return nil, infraerrors.BadRequest("OPS_TIME_RANGE_INVALID", "Invalid account statistics time range")
	}
	if filter.GroupID != nil && *filter.GroupID <= 0 {
		return nil, infraerrors.BadRequest("OPS_GROUP_ID_INVALID", "group_id must be > 0")
	}
	return s.applyOpsMonitoringWindow(filter), nil
}

func (s *OpsService) GetDashboardAccountRequests(ctx context.Context, filter *OpsDashboardFilter, accountID int64) ([]OpsAccountRequest, error) {
	scoped, err := s.accountStatsScope(ctx, filter)
	if err != nil {
		return nil, err
	}
	if accountID <= 0 {
		return nil, infraerrors.BadRequest("OPS_ACCOUNT_ID_INVALID", "account_id must be > 0")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.opsRepo.GetDashboardAccountRequests(ctx, scoped, accountID)
}

func (s *OpsService) GetDashboardAccountStats(ctx context.Context, filter *OpsDashboardFilter) (*OpsAccountStatsResponse, error) {
	scoped, err := s.accountStatsScope(ctx, filter)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	items, err := s.opsRepo.GetDashboardAccountStats(ctx, scoped)
	if err != nil {
		return nil, err
	}
	return &OpsAccountStatsResponse{StartTime: scoped.StartTime, EndTime: scoped.EndTime, Items: items}, nil
}
