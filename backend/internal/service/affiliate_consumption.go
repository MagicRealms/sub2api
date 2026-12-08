package service

import (
	"context"
	"encoding/json"
	"math"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const SettingKeyAffiliateConsumptionPolicy = "affiliate_consumption_policy"

type AffiliateRebateTier struct {
	Principal float64 `json:"principal"`
	Rate      float64 `json:"rate"`
}

type AffiliateConsumptionPolicy struct {
	UnlockPercent *float64              `json:"unlock_percent"`
	Tiers         []AffiliateRebateTier `json:"tiers"`
}

func (p AffiliateConsumptionPolicy) Validate(baseRate float64) error {
	if p.UnlockPercent != nil && !validAffiliatePercent(*p.UnlockPercent) {
		return infraerrors.BadRequest("AFFILIATE_UNLOCK_PERCENT_INVALID", "affiliate unlock percent must be between 0 and 100, with up to 8 decimal places")
	}
	if len(p.Tiers) > 20 || (p.UnlockPercent == nil && len(p.Tiers) > 0) {
		return infraerrors.BadRequest("AFFILIATE_TIERS_INVALID", "configure the unlock percent before adding up to 20 rebate tiers")
	}
	previousPrincipal, previousRate := 0.0, roundTo(clampAffiliateRebateRate(baseRate), 8)
	for _, tier := range p.Tiers {
		if !validAffiliatePercent(tier.Rate) || tier.Rate <= previousRate ||
			math.IsNaN(tier.Principal) || math.IsInf(tier.Principal, 0) || tier.Principal <= previousPrincipal ||
			tier.Principal >= 1e12 || roundTo(tier.Principal, 8) != tier.Principal {
			return infraerrors.BadRequest("AFFILIATE_TIERS_INVALID", "rebate tier thresholds and rates must strictly increase above the base rate")
		}
		previousPrincipal, previousRate = tier.Principal, tier.Rate
	}
	return nil
}

func validAffiliatePercent(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 100 && roundTo(value, 8) == value
}

func (p AffiliateConsumptionPolicy) Rate(baseRate, qualifiedPrincipal float64) float64 {
	if p.UnlockPercent != nil {
		for _, tier := range p.Tiers {
			if qualifiedPrincipal < tier.Principal {
				break
			}
			baseRate = math.Max(baseRate, tier.Rate)
		}
	}
	return baseRate
}

func (s *SettingService) getAffiliateRatePolicy(ctx context.Context) (float64, AffiliateConsumptionPolicy, error) {
	var policy AffiliateConsumptionPolicy
	if s == nil {
		return AffiliateRebateRateDefault, policy, nil
	}
	settings, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyAffiliateRebateRate, SettingKeyAffiliateConsumptionPolicy})
	if err != nil {
		return 0, policy, err
	}
	baseRate := parseAffiliateRebateRate(settings[SettingKeyAffiliateRebateRate])
	if raw := settings[SettingKeyAffiliateConsumptionPolicy]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &policy); err != nil {
			return 0, policy, err
		}
	}
	return baseRate, policy, policy.Validate(baseRate)
}

type AffiliateFundingRefundRepository interface {
	ReserveAffiliateRefund(ctx context.Context, userID, orderID int64, amount, principal float64) error
	ReleaseAffiliateRefund(ctx context.Context, userID, orderID int64) error
	FinalizeAffiliateRefund(ctx context.Context, userID, orderID int64, amount, orderAmount float64) error
}
