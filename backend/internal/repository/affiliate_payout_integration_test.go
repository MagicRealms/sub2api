//go:build integration

package repository

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
)

func TestAffiliatePayoutLifecycle(t *testing.T) {
	ctx := context.Background()
	c := testEntClient(t)
	repo := NewAffiliateRepository(c, integrationDB)
	u := mustCreateCommittedAffiliateWithdrawUser(t, "payout", 20, 3, 30)
	op := mustCreateCommittedAffiliateWithdrawUser(t, "reviewer", 0, 0, 0)
	before, err := repo.PayoutCounts(ctx, op.ID)
	require.NoError(t, err)
	checkCounts := func(actor, pending, awaitingMe int64) {
		t.Helper()
		counts, err := repo.PayoutCounts(ctx, actor)
		require.NoError(t, err)
		require.Equal(t, before.Pending+pending, counts.Pending)
		require.Equal(t, awaitingMe, counts.AwaitingMe)
	}
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM user_affiliate_ledger WHERE user_id=$1", u.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM affiliate_payouts WHERE user_id=$1", u.ID)
	})
	quota := func() float64 {
		return querySingleFloat(t, ctx, c, "SELECT aff_quota FROM user_affiliates WHERE user_id=$1", u.ID)
	}
	balance := querySingleFloat(t, ctx, c, "SELECT balance FROM users WHERE id=$1", u.ID)
	req := service.AffiliatePayoutRequest{UserID: u.ID, Method: "alipay", Amount: "12.00000001", EncryptedCode: "secret", RequestHash: "hash", OperationID: newAffiliateWithdrawOperationID("pay")}
	var wg sync.WaitGroup
	var ids [5]int64
	var errs [5]error
	for i := range ids {
		wg.Add(1)
		go func() { defer wg.Done(); ids[i], errs[i] = repo.SubmitPayout(ctx, req) }()
	}
	wg.Wait()
	id := ids[0]
	for i := range ids {
		require.NoError(t, errs[i])
		require.Equal(t, id, ids[i])
	}
	require.Positive(t, id)
	checkCounts(op.ID, 1, 0)
	checkCounts(u.ID, 1, 0)
	require.Equal(t, 7.99999999, quota())
	req.Amount = "1"
	_, err = repo.SubmitPayout(ctx, req)
	require.ErrorIs(t, err, service.ErrIdempotencyKeyConflict)
	req.OperationID = newAffiliateWithdrawOperationID("next")
	_, err = repo.SubmitPayout(ctx, req)
	require.ErrorIs(t, err, service.ErrPayoutOpen)
	_, err = repo.WithdrawQuota(ctx, u.ID, 1, newAffiliateWithdrawOperationID("offline"))
	require.ErrorIs(t, err, service.ErrPayoutOpen)
	require.ErrorIs(t, repo.ReviewPayout(ctx, id, op.ID, "paid", "early"), service.ErrPayoutState)
	require.NoError(t, repo.ReviewPayout(ctx, id, op.ID, "approve", ""))
	checkCounts(op.ID, 0, 1)
	checkCounts(u.ID, 0, 0)
	require.ErrorIs(t, repo.ReviewPayout(ctx, id, u.ID, "approve", ""), service.ErrPayoutState)
	_, _, _, err = repo.PayoutCode(ctx, id, u.ID)
	require.ErrorIs(t, err, service.ErrPayoutNotFound)
	_, _, code, err := repo.PayoutCode(ctx, id, op.ID)
	require.NoError(t, err)
	require.Equal(t, "secret", code)
	require.ErrorIs(t, repo.ReviewPayout(ctx, id, u.ID, "paid", "bad"), service.ErrPayoutState)
	require.NoError(t, repo.ReviewPayout(ctx, id, op.ID, "reject", "wrong"))
	checkCounts(op.ID, 0, 0)
	require.ErrorIs(t, repo.ReviewPayout(ctx, id, op.ID, "reject", "wrong"), service.ErrPayoutState)
	require.Equal(t, 20.0, quota())
	require.Zero(t, querySingleFloat(t, ctx, c, "SELECT count(encrypted_code) FROM affiliate_payouts WHERE id=$1", id))
	id, err = repo.SubmitPayout(ctx, req)
	require.NoError(t, err)
	require.NoError(t, repo.ReviewPayout(ctx, id, op.ID, "approve", ""))
	require.NoError(t, repo.ReviewPayout(ctx, id, op.ID, "paid", req.OperationID))
	checkCounts(op.ID, 0, 0)
	require.ErrorIs(t, repo.ReviewPayout(ctx, id, op.ID, "reject", "refund"), service.ErrPayoutState)
	require.Equal(t, 19.0, quota())
	pp, n, err := repo.ListPayouts(ctx, u.ID, "", 10, 0)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	require.Len(t, pp, 2)
	require.Equal(t, "paid", pp[0].Status)
	require.Empty(t, pp[0].PaymentReference)
	require.Nil(t, pp[0].ReviewerID)
	require.Empty(t, pp[0].Email)
	_, n, err = repo.ListPayouts(ctx, op.ID, "", 10, 0)
	require.NoError(t, err)
	require.Zero(t, n)
	pp, _, err = repo.ListPayouts(ctx, 0, "paid", 10, 0)
	require.NoError(t, err)
	require.NotEmpty(t, pp[0].PaymentReference)
	adjust := service.AffiliateAdjustment{UserID: u.ID, OperatorID: op.ID, Reason: "credit", Delta: "0.01", OperationID: newAffiliateWithdrawOperationID("adjust")}
	entry, err := repo.AdjustAffiliateQuota(ctx, adjust)
	require.NoError(t, err)
	again, err := repo.AdjustAffiliateQuota(ctx, adjust)
	require.NoError(t, err)
	require.Equal(t, entry, again)
	adjust.Delta = "-20"
	_, err = repo.AdjustAffiliateQuota(ctx, adjust)
	require.ErrorIs(t, err, service.ErrIdempotencyKeyConflict)
	adjust.OperationID = newAffiliateWithdrawOperationID("adjust2")
	_, err = repo.AdjustAffiliateQuota(ctx, adjust)
	require.ErrorIs(t, err, service.ErrAffiliateQuotaInsufficient)
	adjust.Delta = "-0.02"
	_, err = repo.AdjustAffiliateQuota(ctx, adjust)
	require.NoError(t, err)
	require.Equal(t, 18.99, quota())
	require.Equal(t, balance, querySingleFloat(t, ctx, c, "SELECT balance FROM users WHERE id=$1", u.ID))
	require.Equal(t, 30.0, querySingleFloat(t, ctx, c, "SELECT aff_history_quota FROM user_affiliates WHERE user_id=$1", u.ID))
	require.Equal(t, 3.0, querySingleFloat(t, ctx, c, "SELECT aff_frozen_quota FROM user_affiliates WHERE user_id=$1", u.ID))
}
