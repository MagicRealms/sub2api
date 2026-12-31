package repository

import (
	"context"
	"errors"
	"fmt"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// All payout movements and their snapshots commit with the application.
// Positive hold/withdraw entries use the same convention as offline withdrawals.
func recordPayoutMovement(ctx context.Context, c affiliateQueryExecer, id int64, action string, actor any) error {
	_, err := c.ExecContext(ctx, `
 INSERT INTO user_affiliate_ledger
 (user_id, action, amount, payout_id, operator_id, balance_after, aff_quota_after, aff_frozen_quota_after, aff_history_quota_after)
 SELECT p.user_id, $2, p.amount, p.id, $3, u.balance, a.aff_quota, a.aff_frozen_quota, a.aff_history_quota
 FROM affiliate_payouts p JOIN user_affiliates a ON a.user_id=p.user_id JOIN users u ON u.id=p.user_id
 WHERE p.id=$1`, id, action, actor)
	return err
}

func (r *affiliateRepository) SubmitPayout(ctx context.Context, req service.AffiliatePayoutRequest) (int64, error) {
	var id int64
	err := r.withTx(ctx, func(ctx context.Context, c *dbent.Client) error {
		if err := lockAffiliateWallet(ctx, c, req.UserID); err != nil {
			return err
		}
		// Same-user submissions serialize with one another and with transfers.
		existing, err := scanInt64(ctx, c, `SELECT CASE WHEN user_id=$2 AND amount=$3::numeric AND request_hash=$4 THEN id ELSE -1 END
   FROM affiliate_payouts WHERE operation_id=$1`, req.OperationID, req.UserID, req.Amount, req.RequestHash)
		if err != nil {
			return err
		}
		if existing < 0 {
			return service.ErrIdempotencyKeyConflict
		}
		if existing > 0 {
			id = existing
			return nil
		}
		if _, err := thawFrozenQuotaTx(ctx, c, req.UserID); err != nil {
			return err
		}
		if _, err := ensureUserAffiliateWithClient(ctx, c, req.UserID); err != nil {
			return err
		}
		id, err = scanInt64(ctx, c, `INSERT INTO affiliate_payouts(user_id, amount, method, encrypted_code, operation_id, request_hash)
   VALUES ($1,$2::numeric,$3,$4,$5,$6)
   ON CONFLICT DO NOTHING RETURNING id`, req.UserID, req.Amount, req.Method, req.EncryptedCode, req.OperationID, req.RequestHash)
		if err != nil {
			return err
		}
		if id == 0 {
			return service.ErrPayoutOpen
		}
		updated, err := scanInt64(ctx, c, `UPDATE user_affiliates SET aff_quota=aff_quota-$2::numeric,updated_at=NOW()
   WHERE user_id=$1 AND $2::numeric>0 AND aff_quota >= $2::numeric RETURNING user_id`, req.UserID, req.Amount)
		if err != nil {
			return err
		}
		if updated == 0 {
			return service.ErrAffiliateQuotaInsufficient
		}
		return recordPayoutMovement(ctx, c, id, "payout_hold", nil)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *affiliateRepository) PayoutCounts(ctx context.Context, actor int64) (service.AffiliatePayoutCounts, error) {
	var counts service.AffiliatePayoutCounts
	// Pending applications are shared. Only the approving reviewer can settle a payment.
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `
 SELECT COUNT(*) FILTER (WHERE status='pending'),
        COUNT(*) FILTER (WHERE status='approved' AND reviewer_id=$1)
 FROM affiliate_payouts WHERE status IN ('pending','approved')`, actor)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&counts.Pending, &counts.AwaitingMe); err != nil {
			return counts, err
		}
	}
	return counts, rows.Err()
}

func (r *affiliateRepository) ListPayouts(ctx context.Context, userID int64, status string, limit, offset int) ([]service.AffiliatePayout, int64, error) {
	c := clientFromContext(ctx, r.client)
	const filter = ` FROM affiliate_payouts p WHERE ($1::bigint=0 OR p.user_id=$1) AND ($2::text='' OR p.status=$2)`
	total, err := scanInt64(ctx, c, "SELECT COUNT(*)"+filter, userID, status)
	if err != nil {
		return nil, 0, err
	}
	// No image, payment reference, reviewer identity or account details in customer responses.
	rows, err := c.QueryContext(ctx, `
 SELECT p.id,p.user_id,p.amount::text,p.method,p.status,p.created_at,p.reviewed_at,p.closed_at,p.rejection_reason,
   CASE WHEN $1=0 THEN p.reviewer_id END, CASE WHEN $1=0 THEN p.payment_reference ELSE '' END,
   CASE WHEN $1=0 THEN COALESCE((SELECT email FROM users WHERE id=p.user_id),'') ELSE '' END`+
		filter+` ORDER BY p.id DESC LIMIT $3 OFFSET $4`, userID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]service.AffiliatePayout, 0)
	for rows.Next() {
		var p service.AffiliatePayout
		if err := rows.Scan(&p.ID, &p.UserID, &p.Amount, &p.Method, &p.Status, &p.CreatedAt, &p.ReviewedAt, &p.ClosedAt, &p.RejectionReason, &p.ReviewerID, &p.PaymentReference, &p.Email); err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}
	return items, total, rows.Err()
}

func (r *affiliateRepository) PayoutCode(ctx context.Context, id, actor int64) (int64, string, string, error) {
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `SELECT user_id,operation_id,encrypted_code FROM affiliate_payouts
  WHERE id=$1 AND (status='pending' OR (status='approved' AND reviewer_id=$2))`, id, actor)
	if err != nil {
		return 0, "", "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, "", "", err
		}
		return 0, "", "", service.ErrPayoutNotFound
	}
	var uid int64
	var op, code string
	err = rows.Scan(&uid, &op, &code)
	return uid, op, code, err
}

func (r *affiliateRepository) ReviewPayout(ctx context.Context, id, actor int64, decision, note string) error {
	return r.withTx(ctx, func(ctx context.Context, c *dbent.Client) error {
		// Approval assigns a single operator. A second admin must not initiate a parallel offline payment.
		var query string
		switch decision {
		case "approve":
			// A refund may have reversed the source of a pending hold.
			debt, err := scanInt64(ctx, c, `SELECT (a.aff_rebate_debt>0)::int FROM user_affiliates a
                JOIN affiliate_payouts p ON p.user_id=a.user_id WHERE p.id=$1 FOR NO KEY UPDATE OF a`, id)
			if err != nil {
				return err
			}
			if debt > 0 {
				return service.ErrAffiliateQuotaInsufficient
			}
			query = `UPDATE affiliate_payouts SET status='approved',reviewer_id=$2,reviewed_at=NOW()
    WHERE id=$1 AND status='pending' AND $3::text='' RETURNING user_id`
		case "paid":
			query = `UPDATE affiliate_payouts SET status='paid',closed_at=NOW(),encrypted_code=NULL,payment_reference=$3
    WHERE id=$1 AND status='approved' AND reviewer_id=$2 RETURNING user_id`
		case "reject":
			query = `UPDATE affiliate_payouts SET status='rejected',closed_at=NOW(),encrypted_code=NULL,rejection_reason=$3,
    reviewer_id=$2,reviewed_at=COALESCE(reviewed_at,NOW())
    WHERE id=$1 AND (status='pending' OR (status='approved' AND reviewer_id=$2)) RETURNING user_id`
		default:
			return service.ErrPayoutInvalid
		}
		uid, err := scanInt64(ctx, c, query, id, actor, note)
		if err != nil {
			var pe *pq.Error
			if errors.As(err, &pe) && pe.Constraint == "affiliate_payouts_paid_ref" {
				return service.ErrPayoutReference
			}
			return err
		}
		if uid == 0 {
			return service.ErrPayoutState
		}
		if decision == "approve" {
			return nil
		}
		if decision == "reject" {
			// Net any refund debt incurred during the hold, as for a newly unlocked rebate.
			if _, err := c.ExecContext(ctx, `SELECT affiliate_adjust_award(user_id,amount,0,0,0) FROM affiliate_payouts WHERE id=$1`, id); err != nil {
				return err
			}
			return recordPayoutMovement(ctx, c, id, "payout_release", actor)
		}
		return recordPayoutMovement(ctx, c, id, "withdraw", actor)
	})
}

func (r *affiliateRepository) AdjustAffiliateQuota(ctx context.Context, req service.AffiliateAdjustment) (int64, error) {
	var id int64
	err := r.withTx(ctx, func(ctx context.Context, c *dbent.Client) error {
		if err := lockAffiliateWallet(ctx, c, req.UserID); err != nil {
			return err
		}
		if _, err := ensureUserAffiliateWithClient(ctx, c, req.UserID); err != nil {
			return err
		}
		var err error
		id, err = scanInt64(ctx, c, `INSERT INTO user_affiliate_ledger(user_id,action,amount,operator_id,adjustment_reason,operation_id)
   VALUES($1,'adjust',$2::numeric,$3,$4,$5) ON CONFLICT(operation_id) WHERE operation_id IS NOT NULL DO NOTHING
   RETURNING id`, req.UserID, req.Delta, req.OperatorID, req.Reason, req.OperationID)
		if err != nil {
			return err
		}
		if id == 0 {
			id, err = scanInt64(ctx, c, `SELECT id FROM user_affiliate_ledger WHERE user_id=$1 AND action='adjust' AND amount=$2::numeric
    AND operator_id=$3 AND adjustment_reason=$4 AND operation_id=$5`, req.UserID, req.Delta, req.OperatorID, req.Reason, req.OperationID)
			if err == nil && id == 0 {
				return service.ErrIdempotencyKeyConflict
			}
			return err
		}
		if _, err := thawFrozenQuotaTx(ctx, c, req.UserID); err != nil {
			return err
		}
		updated, err := scanInt64(ctx, c, `UPDATE user_affiliates
   SET aff_quota=GREATEST(aff_quota-aff_rebate_debt+$2::numeric,0),
       aff_rebate_debt=GREATEST(aff_rebate_debt-aff_quota-$2::numeric,0),updated_at=NOW()
   WHERE user_id=$1 AND aff_quota+$2::numeric>=0 AND aff_quota+$2::numeric+
        COALESCE((SELECT amount FROM affiliate_payouts WHERE user_id=$1 AND status IN ('approved','pending')),0)<1000000000000 RETURNING user_id`, req.UserID, req.Delta)
		if err != nil {
			return err
		}
		if updated == 0 {
			return service.ErrAffiliateQuotaInsufficient
		}
		_, err = c.ExecContext(ctx, `UPDATE user_affiliate_ledger l SET balance_after=u.balance,aff_quota_after=a.aff_quota,
   aff_frozen_quota_after=a.aff_frozen_quota,aff_history_quota_after=a.aff_history_quota
   FROM users u JOIN user_affiliates a ON a.user_id=u.id WHERE l.id=$1 AND l.user_id=u.id`, id)
		if err != nil {
			return fmt.Errorf("snapshot affiliate adjustment: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}
