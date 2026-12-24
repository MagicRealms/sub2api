//go:build unit

package service

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBalanceGiftValidation(t *testing.T) {
	for _, tc := range []struct {
		code   string
		amount float64
		want   error
	}{
		{"圣诞节快乐", 0.01, nil},
		{strings.Repeat("礼", 32), 1.23, nil},
		{strings.Repeat("礼", 33), 1, ErrGiftCodeInvalid},
		{"", 1, ErrGiftCodeInvalid},
		{"abc\nxyz", 1, ErrGiftCodeInvalid},
		{"abc", 0, ErrGiftAmountInvalid},
		{"abc", -5, ErrGiftAmountInvalid},
		{"abc", 0.001, ErrGiftAmountInvalid},
		{"abc", 1e12, ErrGiftAmountInvalid},
		{"abc", math.NaN(), ErrGiftAmountInvalid},
	} {
		require.ErrorIs(t, validateGift(&PromoCode{Code: tc.code, BonusAmount: tc.amount}), tc.want)
	}
	s := &PromoService{}
	_, err := s.Create(context.Background(), &CreatePromoCodeInput{IsGift: true, Code: "  ", BonusAmount: 10})
	require.ErrorIs(t, err, ErrGiftCodeInvalid)
}

type giftPromoStub struct {
	PromoCodeRepository
	promo PromoCode
}

func (s *giftPromoStub) GetByCode(context.Context, string) (*PromoCode, error) { return &s.promo, nil }
func (s *giftPromoStub) GetByID(context.Context, int64) (*PromoCode, error) {
	p := s.promo
	return &p, nil
}
func (s *giftPromoStub) GetByCodeForUpdate(context.Context, string) (*PromoCode, error) {
	return &s.promo, nil
}

func TestBalanceGiftIsSeparateFromSignupAndFulfillment(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	repo := &giftPromoStub{promo: PromoCode{ID: 44, Code: "HOLIDAY", IsGift: true, BonusAmount: 1, Status: PromoCodeStatusActive}}
	p := NewPromoService(repo, nil, nil, client, nil, nil)
	_, err := p.ValidatePromoCode(ctx, "HOLIDAY")
	require.ErrorIs(t, err, ErrPromoCodeNotFound)
	require.ErrorIs(t, p.ApplyPromoCode(ctx, 12, "HOLIDAY"), ErrPromoCodeNotFound)
	name := "new"
	_, err = p.Update(ctx, 44, &UpdatePromoCodeInput{Code: &name})
	require.ErrorIs(t, err, ErrGiftCodeImmutable)
	amount := 0.0
	_, err = p.Update(ctx, 44, &UpdatePromoCodeInput{BonusAmount: &amount})
	require.ErrorIs(t, err, ErrGiftAmountInvalid)
	cache := &redeemRateLimitCacheStub{}
	s := ProvideRedeemService(&redeemRejectRepo{code: RedeemCode{Code: "OTHER"}}, nil, nil, cache, nil, client, nil, nil, p)
	_, err = s.RedeemForAdminFulfillment(ctx, 12, "HOLIDAY")
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	_, err = s.redeemForPaymentFulfillment(ctx, 12, "HOLIDAY", nil)
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	require.Zero(t, cache.count)
	repo.promo.IsGift = false
	_, err = s.Redeem(ctx, 12, "HOLIDAY")
	require.ErrorIs(t, err, ErrRedeemCodeNotFound)
	require.Equal(t, 1, cache.count)
	cache.count = redeemMaxFailedAttempts
	_, err = s.Redeem(ctx, 12, "HOLIDAY")
	require.ErrorIs(t, err, ErrRedeemRateLimited)
}
