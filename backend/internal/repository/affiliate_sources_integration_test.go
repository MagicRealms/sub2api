//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateTransferFreezeGlobalAndUserList(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	txCtx := dbent.NewTxContext(ctx, tx)
	client := tx.Client()
	repo := NewAffiliateRepository(integrationEntClient, integrationDB)
	frozenUser := mustCreateAffiliateWithdrawUser(t, client, "transfer-frozen")
	otherUser := mustCreateAffiliateWithdrawUser(t, client, "transfer-open")
	invitee := mustCreateAffiliateWithdrawUser(t, client, "transfer-invitee")
	mustSeedAffiliateQuota(t, txCtx, client, frozenUser.ID, 5, 0, 5)
	mustSeedAffiliateQuota(t, txCtx, client, otherUser.ID, 8, 0, 8)
	bound, err := repo.BindInviter(txCtx, frozenUser.ID, otherUser.ID)
	require.NoError(t, err)
	require.True(t, bound)
	require.NoError(t, repo.SetUserTransferFrozen(txCtx, frozenUser.ID, true))
	entries, total, err := repo.ListUsersWithCustomSettings(txCtx, service.AffiliateAdminFilter{
		Search: frozenUser.Email, Page: 1, PageSize: 20, TransferFrozenOnly: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, frozenUser.ID, entries[0].UserID)
	_, err = client.ExecContext(txCtx, "UPDATE settings SET value = 'true' WHERE key = $1", service.SettingKeyAffiliateTransferFrozen)
	require.NoError(t, err)
	affiliate := service.NewAffiliateService(repo, service.NewSettingService(NewSettingRepository(integrationEntClient), nil), nil, nil)
	detail, err := affiliate.GetAffiliateDetail(txCtx, otherUser.ID)
	require.NoError(t, err)
	require.True(t, detail.TransferFrozen)
	for _, userID := range []int64{frozenUser.ID, otherUser.ID} {
		_, _, err := repo.TransferQuotaToBalance(txCtx, userID)
		require.ErrorIs(t, err, service.ErrAffiliateTransferFrozen)
	}
	added, err := repo.AccrueQuota(txCtx, frozenUser.ID, invitee.ID, 2, 0, service.AffiliateAccrualSource{Kind: "balance_redeem", BaseAmount: 10})
	require.NoError(t, err)
	require.Equal(t, 2.0, added)
	profile, err := repo.EnsureUserAffiliate(txCtx, frozenUser.ID)
	require.NoError(t, err)
	require.True(t, profile.TransferFrozen)
	require.Equal(t, 7.0, profile.AffQuota)
	require.Equal(t, 7.0, profile.AffHistoryQuota)
	require.Equal(t, frozenUser.Balance, querySingleFloat(t, txCtx, client, "SELECT balance::double precision FROM users WHERE id=$1", frozenUser.ID))
	_, err = client.ExecContext(txCtx, "UPDATE settings SET value = 'false' WHERE key = $1", service.SettingKeyAffiliateTransferFrozen)
	require.NoError(t, err)
	detail, err = affiliate.GetAffiliateDetail(txCtx, otherUser.ID)
	require.NoError(t, err)
	require.False(t, detail.TransferFrozen)
	_, _, err = repo.TransferQuotaToBalance(txCtx, frozenUser.ID)
	require.ErrorIs(t, err, service.ErrAffiliateTransferFrozen)
	amount, balance, err := repo.TransferQuotaToBalance(txCtx, otherUser.ID)
	require.NoError(t, err)
	require.Equal(t, 8.0, amount)
	require.Equal(t, otherUser.Balance+8, balance)
	require.NoError(t, repo.SetUserTransferFrozen(txCtx, frozenUser.ID, false))
	amount, balance, err = repo.TransferQuotaToBalance(txCtx, frozenUser.ID)
	require.NoError(t, err)
	require.Equal(t, 7.0, amount)
	require.Equal(t, frozenUser.Balance+7, balance)
	require.Equal(t, 1, querySingleInt(t, txCtx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id=$1 AND action='accrue'", frozenUser.ID))
	require.Zero(t, querySingleInt(t, txCtx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE source_user_id=$1 AND action='accrue'", frozenUser.ID))
}

func TestAffiliateAccrualHonorsInviteeCapUnderConcurrency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo := NewAffiliateRepository(integrationEntClient, integrationDB)
	inviter := mustCreateCommittedAffiliateWithdrawUser(t, "accrual-cap-inviter", 0, 0, 0)
	invitee := mustCreateCommittedAffiliateWithdrawUser(t, "accrual-cap-invitee", 0, 0, 0)
	const workers = 4
	var group sync.WaitGroup
	var amounts [workers]float64
	var failures [workers]error
	start := make(chan struct{})
	for index := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			amounts[index], failures[index] = repo.AccrueQuota(ctx, inviter.ID, invitee.ID, 6, 0, service.AffiliateAccrualSource{
				Kind: "balance_recharge", BaseAmount: 30, PerInviteeCap: 10,
			})
		}()
	}
	close(start)
	group.Wait()
	var total float64
	for index, amount := range amounts {
		require.NoError(t, failures[index])
		total += amount
	}
	require.Equal(t, 10.0, total)
	profile, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, total, profile.AffQuota)
	require.Equal(t, 2, querySingleInt(t, ctx, integrationEntClient, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE user_id=$1 AND action='accrue'", inviter.ID))
}

type rejectedAffiliateAccrualRepository struct {
	service.AffiliateRepository
}

func (r rejectedAffiliateAccrualRepository) AccrueQuota(context.Context, int64, int64, float64, int, service.AffiliateAccrualSource) (float64, error) {
	return 0, errors.New("test accrual rejection")
}

func TestAffiliateEligibleBalanceSourcesAreAtomic(t *testing.T) {
	ctx := context.Background()
	client := integrationEntClient
	repo := NewAffiliateRepository(client, integrationDB)
	users := NewUserRepository(client, integrationDB)
	codes := NewRedeemCodeRepository(client)
	settingsRepo := NewSettingRepository(client)
	keys := map[string]string{
		service.SettingKeyAffiliateEnabled:              "true",
		service.SettingKeyAffiliateRebateRate:           "20",
		service.SettingKeyAffiliateRebateFreezeHours:    "0",
		service.SettingKeyAffiliateRebateDurationDays:   "0",
		service.SettingKeyAffiliateRebatePerInviteeCap:  "0",
		service.SettingKeyAffiliateAdminRechargeEnabled: "true",
		service.SettingKeyAffiliateTransferFrozen:       "true",
	}
	for key, value := range keys {
		previous, err := settingsRepo.GetValue(ctx, key)
		require.True(t, err == nil || errors.Is(err, service.ErrSettingNotFound))
		missing := err != nil
		t.Cleanup(func() {
			if missing {
				require.NoError(t, settingsRepo.Delete(ctx, key))
			} else {
				require.NoError(t, settingsRepo.Set(ctx, key, previous))
			}
		})
		require.NoError(t, settingsRepo.Set(ctx, key, value))
	}
	settings := service.NewSettingService(settingsRepo, nil)
	inviter := mustCreateAffiliateWithdrawUser(t, client, "sources-inviter")
	invitee := mustCreateAffiliateWithdrawUser(t, client, "sources-invitee")
	bound, err := repo.BindInviter(ctx, invitee.ID, inviter.ID)
	require.NoError(t, err)
	require.True(t, bound)
	require.NoError(t, repo.SetUserTransferFrozen(ctx, inviter.ID, true))
	affiliate := service.NewAffiliateService(repo, settings, nil, nil)
	redeem := service.NewRedeemService(codes, users, nil, nil, nil, client, nil, affiliate)
	code := &service.RedeemCode{Code: fmt.Sprintf("aff-src-%x", time.Now().UnixNano()), Type: service.RedeemTypeBalance, Value: 100, Status: service.StatusUnused}
	codeB := &service.RedeemCode{Code: code.Code + "-second", Type: service.RedeemTypeBalance, Value: 50, Status: service.StatusUnused}
	// Redemption and admin adjustments commit independently. Keep the list
	// tests isolated from both the invitee's history and the unused code.
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, "DELETE FROM redeem_codes WHERE used_by = $1 OR code IN ($2, $3)", invitee.ID, code.Code, codeB.Code)
		require.NoError(t, err)
	})
	require.NoError(t, codes.Create(ctx, code))
	_, err = redeem.Redeem(ctx, invitee.ID, code.Code)
	require.NoError(t, err)
	_, err = redeem.Redeem(ctx, invitee.ID, code.Code)
	require.ErrorIs(t, err, service.ErrRedeemCodeUsed)
	profile, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 20.0, profile.AffQuota)
	entries, total, err := repo.ListAffiliateRebateRecords(ctx, service.AffiliateRecordFilter{Search: inviter.Email, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "balance_redeem", entries[0].RebateSource)
	require.Equal(t, code.ID, *entries[0].SourceRedeemCodeID)
	require.Equal(t, 100.0, *entries[0].RebateBaseAmount)
	history, err := affiliate.GetAffiliateHistory(ctx, inviter.ID, "rebates", 1, 10)
	require.NoError(t, err)
	require.Len(t, history.Records, 1)
	require.Equal(t, 100.0, *history.Records[0].Principal)
	require.Nil(t, history.Records[0].Rate)
	require.Nil(t, history.Records[0].Progress)
	rejected := service.NewAffiliateService(rejectedAffiliateAccrualRepository{repo}, settings, nil, nil)
	badRedeem := service.NewRedeemService(codes, users, nil, nil, nil, client, nil, rejected)
	require.NoError(t, codes.Create(ctx, codeB))
	_, err = badRedeem.Redeem(ctx, invitee.ID, codeB.Code)
	require.ErrorContains(t, err, "test accrual rejection")
	unused, err := codes.GetByID(ctx, codeB.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusUnused, unused.Status)
	updated, err := users.GetByID(ctx, invitee.ID)
	require.NoError(t, err)
	require.Equal(t, invitee.Balance+100, updated.Balance)
	admin := service.NewAdminService(nil, users, nil, nil, nil, nil, codes, nil, nil, nil, nil, nil, nil, client,
		settings, nil, nil, nil, nil, affiliate, nil, nil, nil, nil, nil)
	_, err = admin.UpdateUserBalance(ctx, invitee.ID, 30, "add", "gift")
	require.NoError(t, err)
	updated, err = admin.UpdateUserBalance(ctx, invitee.ID, 50, "recharge", "payment received")
	require.NoError(t, err)
	require.Equal(t, invitee.Balance+180, updated.Balance)
	profile, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 30.0, profile.AffQuota)
	require.Equal(t, 30.0, profile.AffHistoryQuota)
	entries, total, err = repo.ListAffiliateRebateRecords(ctx, service.AffiliateRecordFilter{Search: inviter.Email, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	bySource := make(map[string]float64, len(entries))
	for _, entry := range entries {
		require.NotNil(t, entry.RebateBaseAmount)
		bySource[entry.RebateSource] = *entry.RebateBaseAmount
	}
	require.Equal(t, map[string]float64{"balance_redeem": 100, "manual_recharge": 50}, bySource)
	_, _, err = affiliate.TransferAffiliateQuota(ctx, inviter.ID)
	require.ErrorIs(t, err, service.ErrAffiliateTransferFrozen)
}
