package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

func lockAffiliateWallet(ctx context.Context, client affiliateQueryExecer, userID int64) error {
	locked, err := scanInt64(ctx, client, "SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE", userID)
	if err == nil && locked == 0 {
		return service.ErrUserNotFound
	}
	return err
}

func applyAffiliateWalletDebit(ctx context.Context, client affiliateQueryExecer, userID int64, debit any, kind, reference string) error {
	_, err := client.ExecContext(ctx, "SELECT affiliate_apply_wallet_debit($1, $2::numeric, $3, $4)", userID, debit, kind, reference)
	return err
}

func withAffiliateWalletTx(ctx context.Context, client *dbent.Client, fn func(context.Context, *dbent.Client) error) error {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		return fn(ctx, tx.Client())
	}
	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(dbent.NewTxContext(ctx, tx), tx.Client()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *affiliateRepository) accrueConsumptionQuota(ctx context.Context, inviterID, inviteeID int64, source service.AffiliateAccrualSource) (float64, error) {
	if dbent.TxFromContext(ctx) == nil || inviterID == inviteeID {
		return 0, errors.New("invalid affiliate funding transaction")
	}
	sourceID := source.RedeemCodeID
	if source.OrderID != nil {
		sourceID = source.OrderID
	}
	if sourceID == nil || *sourceID <= 0 {
		return 0, errors.New("missing affiliate funding source")
	}
	client := clientFromContext(ctx, r.client)
	if err := lockAffiliateWallet(ctx, client, inviteeID); err != nil {
		return 0, err
	}
	rows, err := client.QueryContext(ctx, `SELECT aff_qualified_principal, aff_rebate_rate_percent
FROM user_affiliates WHERE user_id = $1 FOR NO KEY UPDATE`, inviterID)
	if err != nil {
		return 0, err
	}
	var principal float64
	var customRate sql.NullFloat64
	if !rows.Next() {
		return 0, errors.Join(service.ErrAffiliateProfileNotFound, rows.Err(), rows.Close())
	}
	if err := errors.Join(rows.Scan(&principal, &customRate), rows.Close()); err != nil {
		return 0, err
	}
	rate := source.Consumption.Rate(source.BaseRate, principal)
	if customRate.Valid {
		rate = max(0, min(100, customRate.Float64))
	}
	base := decimal.NewFromFloat(source.BaseAmount).Round(8)
	credited := decimal.NewFromFloat(source.CreditedAmount).Round(8)
	if !base.IsPositive() || base.GreaterThan(credited) {
		return 0, errors.New("invalid affiliate funding principal")
	}
	award := base.Mul(decimal.NewFromFloat(rate)).Shift(-2).Round(8)
	if source.PerInviteeCap > 0 {
		accrued, err := r.GetAccruedRebateFromInvitee(ctx, inviterID, inviteeID)
		if err != nil {
			return 0, err
		}
		capLeft := decimal.NewFromFloat(source.PerInviteeCap).Sub(decimal.NewFromFloat(accrued)).Round(8)
		award = decimal.Max(decimal.Zero, decimal.Min(award, capLeft))
	}
	unlock := decimal.NewFromFloat(*source.Consumption.UnlockPercent)
	result, err := client.ExecContext(ctx, `INSERT INTO affiliate_funding_lots
    (invitee_id, inviter_id, source_kind, source_id, principal, net_principal, remaining,
     unlock_percent, rate_percent, original_rebate, net_rebate, unlocked_at)
SELECT $1, $2, $3, $4, $5, $5, LEAST($5, GREATEST(balance, 0)), $6, $7, $8, $8,
    CASE WHEN $6::numeric = 0 THEN NOW() END
FROM users WHERE id = $1
ON CONFLICT (source_kind, source_id) DO NOTHING`, inviteeID, inviterID, source.Kind, *sourceID, base, unlock, rate, award)
	if err != nil {
		return 0, fmt.Errorf("insert affiliate funding lot: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return 0, err
	}
	if award.IsPositive() {
		if _, err := client.ExecContext(ctx, `INSERT INTO user_affiliate_ledger
    (user_id, action, amount, source_user_id, source_order_id, rebate_source, rebate_base_amount, source_redeem_code_id)
VALUES ($1, 'accrue', $2, $3, $4, $5, $6, $7)`, inviterID, award, inviteeID,
			nullableInt64Arg(source.OrderID), source.Kind, base, nullableInt64Arg(source.RedeemCodeID)); err != nil {
			return 0, fmt.Errorf("record affiliate funding rebate: %w", err)
		}
	}
	available, frozen, qualified := decimal.Zero, award, decimal.Zero
	if unlock.IsZero() {
		available, frozen, qualified = award, decimal.Zero, base
	}
	if _, err := client.ExecContext(ctx, "SELECT affiliate_adjust_award($1, $2, $3, $4, $5)", inviterID, available, frozen, award, qualified); err != nil {
		return 0, err
	}
	return award.InexactFloat64(), nil
}

func (r *affiliateRepository) ReserveAffiliateRefund(ctx context.Context, userID, orderID int64, amount, principal float64) error {
	if amount <= 0 {
		return nil
	}
	return r.withTx(ctx, func(ctx context.Context, client *dbent.Client) error {
		if err := lockAffiliateWallet(ctx, client, userID); err != nil {
			return err
		}
		_, err := client.ExecContext(ctx, "SELECT affiliate_apply_wallet_debit($1, $2::numeric, 'refund', $3::bigint::text, $3, $4::numeric)", userID, amount, orderID, principal)
		return err
	})
}

func (r *affiliateRepository) ReleaseAffiliateRefund(ctx context.Context, userID, orderID int64) error {
	return r.withTx(ctx, func(ctx context.Context, client *dbent.Client) error {
		if err := lockAffiliateWallet(ctx, client, userID); err != nil {
			return err
		}
		_, err := client.ExecContext(ctx, "SELECT affiliate_settle_wallet_hold($1, 'refund', $2::bigint::text, 0, 0, true)", userID, orderID)
		return err
	})
}

func (r *affiliateRepository) FinalizeAffiliateRefund(ctx context.Context, userID, orderID int64, amount, orderAmount float64) error {
	if amount <= 0 || orderAmount <= 0 {
		return nil
	}
	return r.withTx(ctx, func(ctx context.Context, client *dbent.Client) error {
		_, err := client.ExecContext(ctx, "SELECT affiliate_finalize_funding_refund($1, $2, $3::numeric / $4::numeric)", userID, orderID, amount, orderAmount)
		return err
	})
}
