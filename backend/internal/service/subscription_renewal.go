package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"slices"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// The renewal date is a Beijing calendar boundary even when the server runs overseas.
var renewalZone = time.FixedZone("UTC+8", 8*60*60)

func nextSubscriptionMonth(now time.Time) time.Time {
	local := now.In(renewalZone)
	return time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, renewalZone)
}

type subscriptionRenewalRepository interface {
	ListForRenewal(ctx context.Context, lock bool) ([]UserSubscription, error)
	RenewTerms(ctx context.Context, ids []int64, term *UserSubscription) (int, error)
}

type SubscriptionRenewal struct {
	Count       int       `json:"count"`
	Shortened   int       `json:"shortened"`
	Reactivated int       `json:"reactivated"`
	Suspended   int       `json:"suspended"`
	ExpiresAt   time.Time `json:"expires_at"`
	Revision    string    `json:"revision"`
}

// Hash the ordered terms, not usage or updated_at. Normal traffic must not
// invalidate a confirmation, but changing a term or resetting a window must.
func subscriptionRenewalPlan(subs []UserSubscription, now time.Time) SubscriptionRenewal {
	plan := SubscriptionRenewal{Count: len(subs), ExpiresAt: nextSubscriptionMonth(now)}
	h := sha256.New()
	fmt.Fprintln(h, plan.ExpiresAt.Unix())
	for i := range subs {
		sub := &subs[i]
		expired := sub.Status == SubscriptionStatusExpired || !sub.ExpiresAt.After(now)
		if sub.Status == SubscriptionStatusSuspended {
			plan.Suspended++
		} else if expired {
			plan.Reactivated++
		}
		if sub.ExpiresAt.After(plan.ExpiresAt) {
			plan.Shortened++
		}
		fmt.Fprintln(h, sub.ID, sub.UserID, sub.GroupID, sub.Status, expired, sub.StartsAt.UnixMicro(), sub.ExpiresAt.UnixMicro())
		for _, anchor := range []*time.Time{sub.DailyWindowStart, sub.WeeklyWindowStart, sub.MonthlyWindowStart} {
			if anchor != nil {
				fmt.Fprint(h, anchor.UnixMicro())
			}
			fmt.Fprint(h, "/")
		}
	}
	plan.Revision = fmt.Sprintf("%x", h.Sum(nil))
	return plan
}

func (s *SubscriptionService) PreviewRenewal(ctx context.Context) (*SubscriptionRenewal, error) {
	repo, ok := s.userSubRepo.(subscriptionRenewalRepository)
	if !ok {
		return nil, fmt.Errorf("subscription renewal repository unavailable")
	}
	subs, err := repo.ListForRenewal(ctx, false)
	if err != nil {
		return nil, err
	}
	plan := subscriptionRenewalPlan(subs, s.now())
	return &plan, nil
}

// RenewAllSubscriptions uses the same write transaction for the whole site.
// Only the rows in the confirmed preview are changed, regardless of UI filters.
func (s *SubscriptionService) RenewAllSubscriptions(ctx context.Context, revision string) (*SubscriptionRenewal, error) {
	repo, ok := s.userSubRepo.(subscriptionRenewalRepository)
	if !ok || s.entClient == nil {
		return nil, fmt.Errorf("transactional subscription renewal unavailable")
	}
	var subs []UserSubscription
	var plan SubscriptionRenewal
	err := s.withSubscriptionUpdateTx(ctx, func(txCtx context.Context) error {
		var err error
		subs, err = repo.ListForRenewal(txCtx, true)
		if err != nil {
			return err
		}
		now := s.now()
		plan = subscriptionRenewalPlan(subs, now)
		if revision != plan.Revision || plan.Count == 0 {
			return infraerrors.Conflict("SUBSCRIPTION_RENEWAL_CHANGED", "refresh the subscription renewal preview")
		}
		active, suspended := make([]int64, 0, plan.Count), make([]int64, 0, plan.Suspended)
		for _, sub := range subs {
			if sub.Status == SubscriptionStatusSuspended {
				suspended = append(suspended, sub.ID)
			} else {
				active = append(active, sub.ID)
			}
		}
		term := renewedSubscriptionTerm(&UserSubscription{}, "", now, plan.ExpiresAt)
		for _, batch := range []struct {
			status string
			ids    []int64
		}{{SubscriptionStatusActive, active}, {SubscriptionStatusSuspended, suspended}} {
			term.Status = batch.status
			for ids := range slices.Chunk(batch.ids, 1000) {
				affected, err := repo.RenewTerms(txCtx, ids, term)
				if err != nil {
					return err
				}
				if affected != len(ids) {
					return fmt.Errorf("subscription renewal updated %d of %d rows", affected, len(ids))
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		if err := s.invalidateSubscriptionCaches(sub.UserID, sub.GroupID); err != nil {
			log.Printf("invalidate renewed subscription %d: %v", sub.ID, err)
		}
	}
	return &plan, nil
}
