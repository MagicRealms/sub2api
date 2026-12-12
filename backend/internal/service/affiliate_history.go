package service

import (
	"context"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type AffiliateLedgerItem struct {
	Action            string     `json:"action"`
	Source            string     `json:"source,omitempty"`
	Friend            string     `json:"friend,omitempty"`
	Principal         *float64   `json:"principal,omitempty"`
	Rate              *float64   `json:"rate,omitempty"`
	Amount            float64    `json:"amount"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	UnlockPercent     *float64   `json:"unlock_percent,omitempty"`
	Progress          *int       `json:"progress,omitempty"`
	FrozenUntil       *time.Time `json:"frozen_until,omitempty"`
	UnlockedAt        *time.Time `json:"unlocked_at,omitempty"`
	RefundedAt        *time.Time `json:"refunded_at,omitempty"`
	OriginalPrincipal *float64   `json:"original_principal,omitempty"`
	OriginalAmount    *float64   `json:"original_amount,omitempty"`
	Capped            bool       `json:"capped,omitempty"`
}

type AffiliateHistory struct {
	Records  []AffiliateLedgerItem `json:"records"`
	Invitees []AffiliateInvitee    `json:"invitees"`
	HasMore  bool                  `json:"has_more"`
}

func maskAffiliateName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return maskSegment(name)
}

func (s *AffiliateService) GetAffiliateHistory(ctx context.Context, userID int64, kind string, page, size int) (*AffiliateHistory, error) {
	if userID <= 0 || page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, infraerrors.BadRequest("INVALID_AFFILIATE_PAGE", "invalid affiliate page")
	}
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "affiliate service unavailable")
	}
	result := &AffiliateHistory{Records: []AffiliateLedgerItem{}, Invitees: []AffiliateInvitee{}}
	offset := (page - 1) * size
	switch kind {
	case "invitees":
		friends, err := s.listInvitees(ctx, userID, size+1, offset)
		if err != nil {
			return nil, err
		}
		result.HasMore = len(friends) > size
		result.Invitees = friends[:min(size, len(friends))]
	case "rebates", "transfers":
		records, err := s.repo.ListUserAffiliateLedger(ctx, userID, kind == "transfers", size+1, offset)
		if err != nil {
			return nil, err
		}
		result.HasMore = len(records) > size
		result.Records = records[:min(size, len(records))]
		for index := range result.Records {
			record := &result.Records[index]
			record.Friend = maskEmail(record.Friend)
		}
	default:
		return nil, infraerrors.BadRequest("INVALID_AFFILIATE_KIND", "invalid affiliate record type")
	}
	return result, nil
}
