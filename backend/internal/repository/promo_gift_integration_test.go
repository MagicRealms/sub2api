//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type failGiftCount struct{ service.PromoCodeRepository }

func (failGiftCount) IncrementUsedCount(context.Context, int64) error {
	return errors.New("injected count failure")
}

func TestCustomBalanceGift(t *testing.T) {
	ctx := context.Background()
	client := integrationEntClient
	users := NewUserRepository(client, integrationDB)
	receipts := NewRedeemCodeRepository(client)
	campaigns := NewPromoCodeRepository(client)
	promo := service.NewPromoService(campaigns, users, nil, client, nil, receipts)
	redeem := service.ProvideRedeemService(receipts, users, nil, nil, nil, client, nil, nil, promo)
	a := mustCreateAffiliateWithdrawUser(t, client, "gift-first")
	b := mustCreateAffiliateWithdrawUser(t, client, "gift-second")
	c := mustCreateAffiliateWithdrawUser(t, client, "gift-third")
	now := time.Now().UnixNano()
	name := fmt.Sprintf("圣诞节快乐abc%x", now)
	// 领取会提交独立事务，结束时仅清理本用例的数据，避免污染后续兑换码分页测试。
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, "DELETE FROM redeem_codes WHERE used_by IN ($1, $2, $3) OR code = $4", a.ID, b.ID, c.ID, fmt.Sprintf("pay%x", now))
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, "DELETE FROM promo_codes WHERE code IN ($1, $2, $3)", strings.ToUpper(name), strings.ToUpper(name+"reg"), strings.ToUpper(name+"2"))
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id IN ($1, $2, $3)", a.ID, b.ID, c.ID)
		require.NoError(t, err)
	})
	create := func(suffix string, gift bool) *service.PromoCode {
		p, err := promo.Create(ctx, &service.CreatePromoCodeInput{IsGift: gift, Code: " " + name + suffix + " ", BonusAmount: 2.35, MaxUses: 2, Notes: "internal only"})
		require.NoError(t, err)
		return p
	}
	gift := create("", true)
	registration := create("reg", false)
	require.True(t, gift.IsGift)
	require.Equal(t, strings.ToUpper(name), gift.Code)
	_, err := promo.Create(ctx, &service.CreatePromoCodeInput{IsGift: true, Code: gift.Code, BonusAmount: 1})
	require.ErrorIs(t, err, service.ErrPromoCodeExists)
	_, err = promo.ValidatePromoCode(ctx, name)
	require.ErrorIs(t, err, service.ErrPromoCodeNotFound)
	require.ErrorIs(t, promo.ApplyPromoCode(ctx, a.ID, name), service.ErrPromoCodeNotFound)
	_, err = redeem.Redeem(ctx, a.ID, registration.Code)
	require.ErrorIs(t, err, service.ErrRedeemCodeNotFound)
	_, err = promo.ValidatePromoCode(ctx, registration.Code)
	require.NoError(t, err)
	require.NoError(t, promo.ApplyPromoCode(ctx, c.ID, registration.Code))
	require.ErrorIs(t, redeem.CreateCode(ctx, &service.RedeemCode{Code: name, Value: 6}), service.ErrPromoCodeExists)
	require.NoError(t, redeem.CreateCode(ctx, &service.RedeemCode{Code: fmt.Sprintf("pay%x", now), Value: 6}))
	_, err = promo.Create(ctx, &service.CreatePromoCodeInput{IsGift: true, Code: fmt.Sprintf("PAY%x", now), BonusAmount: 1})
	require.ErrorIs(t, err, service.ErrPromoCodeExists)

	// 注入最后一步失败。名额、领取记录、兑换流水和余额必须一起回滚。
	broken := service.NewPromoService(failGiftCount{campaigns}, users, nil, client, nil, receipts)
	failed := service.ProvideRedeemService(receipts, users, nil, nil, nil, client, nil, nil, broken)
	_, err = failed.Redeem(ctx, a.ID, name)
	require.ErrorContains(t, err, "injected count failure")
	check := func(id int64, expected float64, count int) {
		t.Helper()
		user, err := users.GetByID(ctx, id)
		require.NoError(t, err)
		require.InDelta(t, expected, user.Balance, 1e-8)
		history, err := receipts.ListByUser(ctx, id, 10)
		require.NoError(t, err)
		require.Len(t, history, count)
		for _, r := range history {
			require.Equal(t, gift.Code, r.GiftCode)
			require.True(t, r.ExcludeFromAffiliate)
			require.True(t, r.IsUsed())
			require.Empty(t, r.Notes)
			require.Equal(t, 2.35, r.Value)
		}
	}
	check(a.ID, a.Balance, 0)
	use, err := campaigns.GetUsageByPromoCodeAndUser(ctx, gift.ID, a.ID)
	require.NoError(t, err)
	require.Nil(t, use)
	race := func(ids []int64, wantErr error) {
		t.Helper()
		start := make(chan struct{})
		results := make(chan error, len(ids))
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := redeem.Redeem(ctx, id, " "+name+" ")
				results <- err
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		success := 0
		for err := range results {
			if err == nil {
				success++
			} else {
				require.ErrorIs(t, err, wantErr)
			}
		}
		require.Equal(t, 1, success)
	}
	race([]int64{a.ID, a.ID, a.ID, a.ID}, service.ErrPromoCodeAlreadyUsed)
	check(a.ID, a.Balance+2.35, 1)
	fresh, err := users.GetByID(ctx, a.ID)
	require.NoError(t, err)
	require.Equal(t, a.TotalRecharged, fresh.TotalRecharged)
	total, err := receipts.SumPositiveBalanceByUser(ctx, a.ID)
	require.NoError(t, err)
	require.Zero(t, total)
	race([]int64{b.ID, c.ID}, service.ErrPromoCodeMaxUsed)
	latest, err := promo.GetByID(ctx, gift.ID)
	require.NoError(t, err)
	require.Equal(t, 2, latest.UsedCount)
	require.ErrorIs(t, promo.Delete(ctx, gift.ID), service.ErrGiftHasClaims)
	_, err = redeem.Redeem(ctx, a.ID, name)
	require.ErrorIs(t, err, service.ErrPromoCodeAlreadyUsed)

	other := create("2", true)
	status := service.PromoCodeStatusDisabled
	_, err = promo.Update(ctx, other.ID, &service.UpdatePromoCodeInput{Status: &status})
	require.NoError(t, err)
	_, err = redeem.Redeem(ctx, a.ID, other.Code)
	require.ErrorIs(t, err, service.ErrPromoCodeDisabled)
	status = service.PromoCodeStatusActive
	past := time.Now().Add(-time.Hour)
	_, err = promo.Update(ctx, other.ID, &service.UpdatePromoCodeInput{Status: &status, ExpiresAt: &past})
	require.NoError(t, err)
	_, err = redeem.Redeem(ctx, a.ID, other.Code)
	require.ErrorIs(t, err, service.ErrPromoCodeExpired)
	require.NoError(t, promo.Delete(ctx, other.ID))
	check(a.ID, a.Balance+2.35, 1)
}
