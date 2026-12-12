//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAffiliateFundingConsumptionAndTier(t *testing.T) {
	ctx := context.Background()
	client := integrationEntClient
	repo := NewAffiliateRepository(client, integrationDB)
	users := NewUserRepository(client, integrationDB)
	codes := NewRedeemCodeRepository(client)
	settingsRepo := withAffiliateFundingSettings(t, map[string]string{
		service.SettingKeyAffiliateEnabled: "true", service.SettingKeyAffiliateRebateRate: "5",
		service.SettingKeyAffiliateTransferFrozen:    "false",
		service.SettingKeyAffiliateConsumptionPolicy: `{"unlock_percent":60,"tiers":[{"principal":500,"rate":6}]}`,
	})
	inviter := mustCreateCommittedAffiliateWithdrawUser(t, "tier-inviter", 0, 0, 0)
	first := mustCreateCommittedAffiliateWithdrawUser(t, "tier-first", 0, 0, 0)
	second := mustCreateCommittedAffiliateWithdrawUser(t, "tier-second", 0, 0, 0)
	require.NoError(t, client.User.UpdateOneID(first.ID).SetBalance(0).Exec(ctx))
	for _, inviteeID := range []int64{first.ID, second.ID} {
		bound, err := repo.BindInviter(ctx, inviteeID, inviter.ID)
		require.NoError(t, err)
		require.True(t, bound)
	}
	require.NoError(t, repo.SetUserTransferFrozen(ctx, inviter.ID, true))
	affiliate := service.NewAffiliateService(repo, service.NewSettingService(settingsRepo, nil), nil, nil)
	redeem := service.NewRedeemService(codes, users, nil, nil, nil, client, nil, affiliate)
	redeemBalance := func(userID int64, value float64, gift bool) {
		code := &service.RedeemCode{
			Code: uuid.NewString()[:24], Type: service.RedeemTypeBalance, Value: value,
			Status: service.StatusUnused, ExcludeFromAffiliate: gift,
		}
		require.NoError(t, codes.Create(ctx, code))
		t.Cleanup(func() { require.NoError(t, codes.Delete(ctx, code.ID)) })
		used, err := redeem.Redeem(ctx, userID, code.Code)
		require.NoError(t, err)
		require.Equal(t, gift, used.ExcludeFromAffiliate)
	}
	redeemBalance(first.ID, 500, false)
	redeemBalance(first.ID, 20, true)
	profile, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 25.0, profile.AffFrozenQuota)
	require.Zero(t, profile.QualifiedPrincipal)
	billing := NewUsageBillingRepository(client, integrationDB)
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: first.ID, Name: "tier", Key: "sk-test-" + uuid.NewString()})
	subGroup := mustCreateGroup(t, client, &service.Group{
		Name: "funding-subscription-" + uuid.NewString(), Platform: service.PlatformAnthropic,
		SubscriptionType: service.SubscriptionTypeSubscription,
	})
	t.Cleanup(func() { require.NoError(t, client.Group.DeleteOneID(subGroup.ID).Exec(ctx)) })
	subscription := mustCreateSubscription(t, client, &service.UserSubscription{UserID: first.ID, GroupID: subGroup.ID})
	t.Cleanup(func() { require.NoError(t, client.UserSubscription.DeleteOneID(subscription.ID).Exec(ctx)) })
	_, err = billing.Apply(ctx, &service.UsageBillingCommand{
		RequestID: uuid.NewString(), UserID: first.ID, APIKeyID: key.ID, SubscriptionID: &subscription.ID, SubscriptionCost: 500,
	})
	require.NoError(t, err)
	require.Zero(t, querySingleFloat(t, ctx, client, `SELECT consumed FROM affiliate_funding_lots WHERE invitee_id=$1`, first.ID))
	initial := &service.UsageBillingCommand{RequestID: uuid.NewString(), UserID: first.ID, APIKeyID: key.ID, BalanceCost: 319}
	_, err = billing.Apply(ctx, initial)
	require.NoError(t, err)
	duplicate, err := billing.Apply(ctx, initial)
	require.NoError(t, err)
	require.False(t, duplicate.Applied)
	detail, err := affiliate.GetAffiliateDetail(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 5.0, detail.EffectiveRebateRatePercent)
	require.Zero(t, detail.AffQuota)
	require.Equal(t, 60.0, *detail.UnlockPercent)
	require.Equal(t, 5.0, detail.BaseRate)
	require.False(t, detail.CustomRate)
	require.Len(t, detail.Tiers, 1)
	history, err := affiliate.GetAffiliateHistory(ctx, inviter.ID, "rebates", 1, 10)
	require.NoError(t, err)
	require.Len(t, history.Records, 1)
	record := history.Records[0]
	require.Equal(t, "balance_redeem", record.Source)
	require.Equal(t, "pending", record.Status)
	require.Equal(t, 500.0, *record.Principal)
	require.Equal(t, 5.0, *record.Rate)
	require.Equal(t, 25.0, record.Amount)
	require.Equal(t, 99, *record.Progress)
	require.Contains(t, record.Friend, "***")
	other, err := affiliate.GetAffiliateHistory(ctx, second.ID, "rebates", 1, 10)
	require.NoError(t, err)
	require.Empty(t, other.Records)
	require.Equal(t, 1.0, querySingleFloat(t, ctx, client, `SELECT 300-consumed FROM affiliate_funding_lots WHERE invitee_id=$1`, first.ID))
	final := &service.UsageBillingCommand{RequestID: uuid.NewString(), UserID: first.ID, APIKeyID: key.ID, BalanceCost: 1}
	var group sync.WaitGroup
	errors := make(chan error, 4)
	for range 4 {
		group.Go(func() {
			command := *final
			_, err := billing.ApplyBatch(ctx, []*service.UsageBillingCommand{&command})
			errors <- err
		})
	}
	group.Wait()
	close(errors)
	for err := range errors {
		require.NoError(t, err)
	}
	detail, err = affiliate.GetAffiliateDetail(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 6.0, detail.EffectiveRebateRatePercent)
	require.Equal(t, 500.0, detail.QualifiedPrincipal)
	require.Equal(t, 25.0, detail.AffQuota)
	require.Zero(t, detail.AffFrozenQuota)
	_, _, err = affiliate.TransferAffiliateQuota(ctx, inviter.ID)
	require.ErrorIs(t, err, service.ErrAffiliateTransferFrozen)
	require.NoError(t, settingsRepo.Set(ctx, service.SettingKeyAffiliateTransferFrozen, "true"))
	require.NoError(t, repo.SetUserTransferFrozen(ctx, inviter.ID, false))
	_, _, err = affiliate.TransferAffiliateQuota(ctx, inviter.ID)
	require.ErrorIs(t, err, service.ErrAffiliateTransferFrozen)
	redeemBalance(first.ID, 100, false)
	redeemBalance(second.ID, 100, false)
	profile, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 12.0, profile.AffFrozenQuota)
	require.Equal(t, 37.0, profile.AffHistoryQuota)
	history, err = affiliate.GetAffiliateHistory(ctx, inviter.ID, "rebates", 1, 2)
	require.NoError(t, err)
	require.True(t, history.HasMore)
	require.Len(t, history.Records, 2)
	require.Equal(t, 6.0, *history.Records[0].Rate)
	history, err = affiliate.GetAffiliateHistory(ctx, inviter.ID, "rebates", 2, 2)
	require.NoError(t, err)
	require.False(t, history.HasMore)
	require.Len(t, history.Records, 1)
	require.Equal(t, "unlocked", history.Records[0].Status)
	require.Equal(t, 5.0, *history.Records[0].Rate)
	require.Equal(t, 100, *history.Records[0].Progress)
	friends, err := affiliate.GetAffiliateHistory(ctx, inviter.ID, "invitees", 1, 10)
	require.NoError(t, err)
	require.Len(t, friends.Invitees, 2)
	for _, friend := range friends.Invitees {
		require.Equal(t, 6.0, friend.PendingRebate)
		require.Equal(t, friend.TotalRebate, friend.PendingRebate+friend.UnlockedRebate)
	}
	_, err = billing.Apply(ctx, &service.UsageBillingCommand{RequestID: uuid.NewString(), UserID: first.ID, APIKeyID: key.ID, BalanceCost: 210})
	require.NoError(t, err)
	require.Equal(t, 10.0, querySingleFloat(t, ctx, client, `SELECT consumed FROM affiliate_funding_lots
WHERE invitee_id=$1 AND principal=100`, first.ID))
}

func TestAffiliateFundingImageAndRefund(t *testing.T) {
	ctx := context.Background()
	client := integrationEntClient
	repo := NewAffiliateRepository(client, integrationDB)
	users := newUserRepositoryWithSQL(client, integrationDB)
	inviter := mustCreateCommittedAffiliateWithdrawUser(t, "funding-refund-inviter", 0, 0, 0)
	invitee := mustCreateCommittedAffiliateWithdrawUser(t, "funding-refund-invitee", 0, 0, 0)
	require.NoError(t, client.User.UpdateOneID(invitee.ID).SetBalance(0).Exec(ctx))
	percent := 60.0
	sourceID := mustCreateAffiliateFundingOrder(t, invitee, 120).ID
	source := service.AffiliateAccrualSource{Kind: "balance_recharge", OrderID: &sourceID, BaseAmount: 100,
		CreditedAmount: 120, BaseRate: 10, Consumption: service.AffiliateConsumptionPolicy{UnlockPercent: &percent}}
	tx, err := client.Tx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	require.NoError(t, users.UpdateBalance(txCtx, invitee.ID, 120))
	amount, err := repo.AccrueQuota(txCtx, inviter.ID, invitee.ID, 0, 0, source)
	require.NoError(t, err)
	require.Equal(t, 10.0, amount)
	require.NoError(t, tx.Commit())
	billing := NewUsageBillingRepository(client, integrationDB)
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: invitee.ID, Name: "image", Key: "sk-test-" + uuid.NewString()})
	batchID := uuid.NewString()
	command := &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageHoldRequestID(batchID), UserID: invitee.ID,
		APIKeyID: key.ID, BatchID: batchID, HoldAmount: 100}
	_, err = billing.ReserveBatchImageBalance(ctx, command)
	require.NoError(t, err)
	profile, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Zero(t, profile.AffQuota)
	command.RequestID = service.BatchImageReleaseRequestID(batchID)
	command.RequestFingerprint = ""
	_, err = billing.ReleaseBatchImageBalance(ctx, command)
	require.NoError(t, err)
	require.Equal(t, 100.0, querySingleFloat(t, ctx, client, `SELECT remaining FROM affiliate_funding_lots WHERE invitee_id=$1`, invitee.ID))
	require.Zero(t, querySingleFloat(t, ctx, client, `SELECT consumed FROM affiliate_funding_lots WHERE invitee_id=$1`, invitee.ID))
	batchID = uuid.NewString()
	command.BatchID = batchID
	command.RequestID = service.BatchImageHoldRequestID(batchID)
	command.RequestFingerprint = ""
	_, err = billing.ReserveBatchImageBalance(ctx, command)
	require.NoError(t, err)
	command.RequestID = service.BatchImageCaptureRequestID(batchID)
	command.RequestFingerprint = ""
	command.ActualAmount = 80
	_, err = billing.CaptureBatchImageBalance(ctx, command)
	require.NoError(t, err)
	profile, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 10.0, profile.AffQuota)
	require.Equal(t, 100.0, profile.QualifiedPrincipal)
	_, _, err = repo.TransferQuotaToBalance(ctx, inviter.ID)
	require.NoError(t, err)
	refundRepo := repo.(service.AffiliateFundingRefundRepository)
	reserveRefund := func() {
		require.NoError(t, withAffiliateWalletTx(ctx, client, func(txCtx context.Context, _ *dbent.Client) error {
			deducted, err := users.DeductAvailableBalance(txCtx, invitee.ID, 30)
			if err != nil {
				return err
			}
			return refundRepo.ReserveAffiliateRefund(txCtx, invitee.ID, sourceID, deducted, 50)
		}))
	}
	reserveRefund()
	require.Equal(t, 10.0, querySingleFloat(t, ctx, client, `SELECT remaining FROM affiliate_funding_lots WHERE invitee_id=$1`, invitee.ID))
	require.NoError(t, withAffiliateWalletTx(ctx, client, func(txCtx context.Context, _ *dbent.Client) error {
		if err := users.UpdateBalance(txCtx, invitee.ID, 30); err != nil {
			return err
		}
		return refundRepo.ReleaseAffiliateRefund(txCtx, invitee.ID, sourceID)
	}))
	require.Equal(t, 40.0, querySingleFloat(t, ctx, client, `SELECT remaining FROM affiliate_funding_lots WHERE invitee_id=$1`, invitee.ID))
	reserveRefund()
	for range 2 {
		require.NoError(t, refundRepo.FinalizeAffiliateRefund(ctx, invitee.ID, sourceID, 60, 120))
	}
	profile, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 50.0, profile.QualifiedPrincipal)
	require.Zero(t, profile.AffQuota)
	require.Equal(t, 5.0, profile.AffHistoryQuota)
	records, err := repo.ListUserAffiliateLedger(ctx, inviter.ID, false, 10, 0)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, 50.0, *records[0].Principal)
	require.Equal(t, 100.0, *records[0].OriginalPrincipal)
	require.Equal(t, 5.0, records[0].Amount)
	require.Equal(t, 10.0, *records[0].OriginalAmount)
	require.NotNil(t, records[0].RefundedAt)
	transfers, err := repo.ListUserAffiliateLedger(ctx, inviter.ID, true, 10, 0)
	require.NoError(t, err)
	require.Len(t, transfers, 1)
	require.Equal(t, "transfer", transfers[0].Action)
	require.Equal(t, 10.0, transfers[0].Amount)
	require.Equal(t, 5.0, querySingleFloat(t, ctx, client, `SELECT aff_rebate_debt FROM user_affiliates WHERE user_id=$1`, inviter.ID))
	_, err = repo.AccrueQuota(ctx, inviter.ID, invitee.ID, 7, 1, service.AffiliateAccrualSource{Kind: "balance_redeem", BaseAmount: 100})
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `UPDATE user_affiliate_ledger SET frozen_until = NOW() WHERE user_id = $1 AND frozen_until IS NOT NULL`, inviter.ID)
	require.NoError(t, err)
	overview, err := repo.GetAffiliateUserOverview(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 2.0, overview.AvailableQuota)
	_, err = repo.ThawFrozenQuota(ctx, inviter.ID)
	require.NoError(t, err)
	profile, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 2.0, profile.AffQuota)
	updated, err := users.GetByID(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, inviter.Balance+10, updated.Balance)
}

func TestAffiliateFundingZeroPercentAndFullRefund(t *testing.T) {
	ctx := context.Background()
	client := integrationEntClient
	repo := NewAffiliateRepository(client, integrationDB)
	users := NewUserRepository(client, integrationDB)
	settingsRepo := withAffiliateFundingSettings(t, map[string]string{
		service.SettingKeyAffiliateEnabled: "true", service.SettingKeyAffiliateRebateRate: "5",
		service.SettingKeyAffiliateConsumptionPolicy: `{"unlock_percent":0,"tiers":[{"principal":100,"rate":6}]}`,
	})
	invitee := mustCreateCommittedAffiliateWithdrawUser(t, "zero-percent-invitee", 0, 0, 0)
	inviter := mustCreateCommittedAffiliateWithdrawUser(t, "zero-percent-inviter", 0, 0, 0)
	bound, err := repo.BindInviter(ctx, invitee.ID, inviter.ID)
	require.NoError(t, err)
	require.True(t, bound)
	order := mustCreateAffiliateFundingOrder(t, invitee, 100)
	affiliate := service.NewAffiliateService(repo, service.NewSettingService(settingsRepo, nil), nil, nil)
	require.NoError(t, withAffiliateWalletTx(ctx, client, func(txCtx context.Context, _ *dbent.Client) error {
		if err := users.UpdateBalance(txCtx, invitee.ID, 100); err != nil {
			return err
		}
		_, err := affiliate.AccrueInviteRebateForOrder(txCtx, invitee.ID, 100, 100, &order.ID)
		return err
	}))
	detail, err := affiliate.GetAffiliateDetail(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 6.0, detail.EffectiveRebateRatePercent)
	require.Equal(t, 5.0, detail.AffQuota)
	require.Zero(t, detail.AffFrozenQuota)
	require.Equal(t, 100.0, detail.QualifiedPrincipal)
	refundRepo := repo.(service.AffiliateFundingRefundRepository)
	require.NoError(t, refundRepo.FinalizeAffiliateRefund(ctx, invitee.ID, order.ID, 100, 100))
	detail, err = affiliate.GetAffiliateDetail(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 5.0, detail.EffectiveRebateRatePercent)
	require.Zero(t, detail.QualifiedPrincipal)
	require.Zero(t, detail.AffQuota)
	require.Zero(t, detail.AffHistoryQuota)
	history, err := affiliate.GetAffiliateHistory(ctx, inviter.ID, "rebates", 1, 10)
	require.NoError(t, err)
	require.Len(t, history.Records, 1)
	require.Equal(t, "refunded", history.Records[0].Status)
	require.Zero(t, history.Records[0].Amount)
	require.Zero(t, *history.Records[0].Principal)
	require.Nil(t, history.Records[0].Progress)
	require.Equal(t, 100.0, detail.NextTier.Principal)
	overview, err := affiliate.AdminGetUserOverview(ctx, inviter.ID)
	require.NoError(t, err)
	require.Zero(t, overview.RebatedInviteeCount)
}

func withAffiliateFundingSettings(t *testing.T, values map[string]string) service.SettingRepository {
	t.Helper()
	ctx := context.Background()
	repo := NewSettingRepository(integrationEntClient)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	previous, err := repo.GetMultiple(ctx, keys)
	require.NoError(t, err)
	require.NoError(t, repo.SetMultiple(ctx, values))
	t.Cleanup(func() {
		for key := range values {
			if _, found := previous[key]; !found {
				require.NoError(t, repo.Delete(ctx, key))
			}
		}
		require.NoError(t, repo.SetMultiple(ctx, previous))
	})
	return repo
}

func mustCreateAffiliateFundingOrder(t *testing.T, user *service.User, amount float64) *dbent.PaymentOrder {
	t.Helper()
	ctx := context.Background()
	reference := uuid.NewString()
	order, err := integrationEntClient.PaymentOrder.Create().
		SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
		SetAmount(amount).SetPayAmount(amount).SetFeeRate(0).
		SetRechargeCode(reference).SetOutTradeNo(reference).
		SetPaymentType(payment.TypeAlipay).SetPaymentTradeNo(reference).
		SetOrderType(payment.OrderTypeBalance).SetStatus(payment.OrderStatusCompleted).
		SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("api.example.com").
		Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM payment_orders WHERE id = $1", order.ID) })
	return order
}
