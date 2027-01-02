package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type memberTestStore struct {
	SettingRepository
	value string
	facts MembershipFacts
	reads int
}

func (m *memberTestStore) GetValue(context.Context, string) (string, error) {
	if m.value == "" {
		return "", ErrSettingNotFound
	}
	return m.value, nil
}
func (m *memberTestStore) SaveMembershipDraft(_ context.Context, _ string, old, next string) (bool, error) {
	if old != m.value {
		return false, nil
	}
	m.value = next
	return true, nil
}
func (*memberTestStore) EstimateMembership(context.Context, MembershipRules, time.Time) ([]MembershipImpact, error) {
	return nil, nil
}
func (m *memberTestStore) MembershipFacts(context.Context, int64, time.Time) (MembershipFacts, error) {
	m.reads++
	return m.facts, nil
}
func memberRules() *MembershipRules {
	r := &MembershipRules{Cycle: "rolling", Groups: []MembershipGroup{{GroupID: 1, Floor: 0.16, Discounts: []float64{10, 20, 30, 40, 50}}}}
	for i := 1; i <= 5; i++ {
		r.Levels = append(r.Levels, MembershipLevel{Name: "VIP", Points: i * 10, Concurrency: 5 * i})
	}
	return r
}

type badgeTestStore struct {
	memberTestStore
	batches [][]int64
	fail    bool
}

func (m *badgeTestStore) MembershipPageFacts(_ context.Context, ids []int64, at time.Time) (map[int64]MembershipFacts, error) {
	m.batches = append(m.batches, ids)
	if m.fail {
		return nil, errors.New("batch unavailable")
	}
	now := at.In(membershipZone)
	return map[int64]MembershipFacts{
		1: {Days: []MembershipDay{{Date: now.Format(time.DateOnly), Amount: decimal.NewFromInt(10)}}},
		2: {Days: []MembershipDay{{Date: now.Format(time.DateOnly), Amount: decimal.NewFromInt(50)}}},
		3: {Days: []MembershipDay{{Date: now.AddDate(0, 0, -30).Format(time.DateOnly), Amount: decimal.NewFromInt(60)}}},
	}, nil
}

func TestAdminMembershipBadges(t *testing.T) {
	ctx := context.Background()
	db := &badgeTestStore{}
	s := NewSettingService(db, nil)
	users := []User{{ID: 1, Role: RoleUser}, {ID: 2, Role: RoleUser}, {ID: 3, Role: RoleUser}, {ID: 4, Role: RoleUser}, {ID: 5, Role: RoleTester}, {ID: 6, Role: RoleAdmin}}
	d, err := s.SaveMembershipPreview(ctx, MembershipDraft{Rules: memberRules()})
	require.NoError(t, err)
	got, err := s.AdminMembershipBadges(ctx, users)
	require.NoError(t, err)
	require.Len(t, got, 4)
	require.Equal(t, &MembershipBadge{}, got[2])
	require.Empty(t, db.batches)
	d, err = s.PublishMembership(ctx, d.Version, "preview", true)
	require.NoError(t, err)
	d.Rules = memberRules()
	d.Rules.Levels[0].Points = 11
	d, err = s.SaveMembershipPreview(ctx, d)
	require.NoError(t, err)
	got, err = s.AdminMembershipBadges(ctx, users)
	require.NoError(t, err)
	require.Equal(t, [][]int64{{1, 2, 3, 4}}, db.batches)
	require.Equal(t, &MembershipBadge{Tier: 1, Preview: true}, got[1])
	require.Equal(t, &MembershipBadge{Tier: 5, Preview: true}, got[2])
	require.Equal(t, &MembershipBadge{Preview: true}, got[3])
	require.Equal(t, &MembershipBadge{Preview: true}, got[4])
	_, err = s.PublishMembership(ctx, d.Version, "live", true)
	require.NoError(t, err)
	got, err = s.AdminMembershipBadges(ctx, users)
	require.NoError(t, err)
	require.Equal(t, &MembershipBadge{}, got[1])
	require.Equal(t, &MembershipBadge{Tier: 5}, got[2])
	got, err = s.AdminMembershipBadges(ctx, users[4:])
	require.NoError(t, err)
	require.Empty(t, got)
	require.Len(t, db.batches, 2)
	db.fail = true
	got, err = s.AdminMembershipBadges(ctx, users)
	require.Error(t, err)
	require.Nil(t, got)
	require.Zero(t, db.reads)
}

func TestMembershipPublicationsAreIndependent(t *testing.T) {
	ctx := context.Background()
	db := &memberTestStore{facts: MembershipFacts{Days: []MembershipDay{{Date: time.Now().In(membershipZone).Format(time.DateOnly), Amount: decimal.NewFromInt(30)}}}}
	svc := NewSettingService(db, nil)
	keys := &APIKeyService{membershipSettings: svc}
	key := &APIKey{UserID: 8, Status: StatusActive, User: &User{ID: 8, Role: RoleUser, Status: StatusActive, Concurrency: 2}, Group: &Group{ID: 1, SubscriptionType: SubscriptionTypeStandard, RateMultiplier: 0.2, Status: StatusActive}}
	verify := func(slots int, rate float64) *APIKey {
		t.Helper()
		billed, err := keys.applyMembership(ctx, key)
		require.NoError(t, err)
		require.Equal(t, slots, billed.User.Concurrency)
		require.InDelta(t, rate, billed.MembershipTokenRate(0.2), 1e-9)
		require.Equal(t, 2, key.User.Concurrency)
		return billed
	}
	verify(2, 0.2)
	d, err := svc.SaveMembershipPreview(ctx, MembershipDraft{Rules: memberRules(), Live: &MembershipPublication{}})
	require.NoError(t, err)
	require.Nil(t, d.Live)
	_, err = svc.PublishMembership(ctx, d.Version, "unknown", true)
	require.ErrorIs(t, err, ErrMembershipInvalid)
	d, err = svc.PublishMembership(ctx, d.Version, "preview", true)
	require.NoError(t, err)
	verify(2, 0.2)
	require.Zero(t, db.reads)
	_, err = svc.PublishMembership(ctx, d.Version-1, "live", true)
	require.ErrorIs(t, err, ErrMembershipConflict)
	d, err = svc.PublishMembership(ctx, d.Version, "live", true)
	require.NoError(t, err)
	before := verify(15, 0.16)
	d.Rules.Levels[2].Concurrency = 17
	d.Rules.Groups[0].Floor = 0.19
	d, err = svc.SaveMembershipPreview(ctx, d)
	require.NoError(t, err)
	verify(15, 0.16)
	d, err = svc.PublishMembership(ctx, d.Version, "preview", true)
	require.NoError(t, err)
	require.NotEqual(t, d.Preview.Revision, d.Live.Revision)
	d, err = svc.PublishMembership(ctx, d.Version, "live", true)
	require.NoError(t, err)
	verify(17, 0.19)
	require.InDelta(t, 0.16, before.MembershipTokenRate(0.2), 1e-9)
	d, err = svc.PublishMembership(ctx, d.Version, "preview", false)
	require.NoError(t, err)
	require.Nil(t, d.Preview)
	verify(17, 0.19)
	d, err = svc.PublishMembership(ctx, d.Version, "live", false)
	require.NoError(t, err)
	require.Nil(t, d.Live)
	verify(2, 0.2)
}

func TestMembershipTokenPricingGuards(t *testing.T) {
	require.Equal(t, 0.16, (MembershipGroup{Discounts: []float64{20}}).rate(0.2, 1))
	pub := MembershipPublication{Rules: memberRules()}
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, membershipZone)
	f := MembershipFacts{Days: []MembershipDay{{Date: "2026-12-02", Amount: decimal.NewFromInt(50)}, {Date: "2026-12-03", Amount: decimal.NewFromInt(20)}, {Date: "2027-01-01", Amount: decimal.NewFromInt(10)}}}
	g := Group{ID: 1, RateMultiplier: 0.2, Status: StatusActive, SubscriptionType: SubscriptionTypeStandard}
	b, days := pub.evaluate(8, f, now)
	require.Len(t, days, 2)
	require.Equal(t, 3, b.tier)
	require.Equal(t, 18, b.concurrency(18, RoleUser))
	require.Equal(t, 0, b.concurrency(0, RoleUser))
	require.Equal(t, 1, b.concurrency(1, RoleAdmin))
	k := &APIKey{UserID: 8, Group: &g, membership: b}
	require.InDelta(t, 0.16, membershipProfitRate(k.WithMembership(context.Background()), 8, &g, 0.2), 1e-8)
	charge := func(mode BillingMode, media bool, rate, want float64) {
		t.Helper()
		c := &CostBreakdown{ActualCost: 2, TotalCost: 10, BillingMode: string(mode)}
		k.applyMemberCharge(c, rate, media, now)
		require.InDelta(t, want, c.ActualCost, 1e-8)
		require.Equal(t, 10.0, c.TotalCost)
		if want != 2 {
			require.InDelta(t, 0.16, *c.RoutingRateMultiplier, 1e-8)
		}
	}
	charge(BillingModeToken, false, .2, 1.6)
	charge(BillingModeToken, true, .2, 2)
	charge(BillingModePerRequest, false, .2, 2)
	charge(BillingModeToken, false, .15, 2)
	g.IsExclusive = true
	charge(BillingModeToken, false, .2, 2)
	g.IsExclusive = false
	g.SubscriptionType = SubscriptionTypeSubscription
	charge(BillingModeToken, false, .2, 2)
	g.SubscriptionType = SubscriptionTypeStandard
	b.custom = map[int64]bool{1: true}
	charge(BillingModeToken, false, .2, 2)
	f.Custom = b.custom
	pub.Rules.Cycle = "month"
	v := pub.project(8, f, []Group{g}, now)
	require.Equal(t, 1, v.Tier)
	require.Len(t, v.Days, 1)
	require.Empty(t, v.Groups)
}

func TestMembershipSavingsSnapshotUsesActualCustomerFloor(t *testing.T) {
	for _, tc := range []struct {
		actual, floor CostBreakdown
		want          float64
		json          string
	}{
		{CostBreakdown{ActualCost: .6, beforeMembership: 1}, CostBreakdown{ActualCost: .8}, .8, `{"source":"catalog","membership_saved":0.2}`},
		{CostBreakdown{ActualCost: .8}, CostBreakdown{ActualCost: .6, beforeMembership: 1}, .8, `{"source":"catalog","membership_saved":0.2}`},
		{CostBreakdown{ActualCost: .6, beforeMembership: .7}, CostBreakdown{ActualCost: .8}, .8, `{"source":"catalog"}`},
	} {
		c := higherOrderedRouteCost(&tc.actual, &tc.floor, .2, .2)
		require.Equal(t, tc.want, c.ActualCost)
		snapshot := `{"source":"catalog"}`
		log := &UsageLog{ActualCost: tc.want, PriceSnapshot: &snapshot}
		p := postUsageBillingParams{Cost: c}
		p.recordMembershipSavings(log)
		require.JSONEq(t, tc.json, *log.PriceSnapshot)
	}
}

func TestMembershipSavingsSnapshotExclusions(t *testing.T) {
	p := &postUsageBillingParams{Cost: &CostBreakdown{beforeMembership: 1, ActualCost: .5}}
	log := &UsageLog{ActualCost: .5, BillingType: BillingTypeSubscription}
	p.recordMembershipSavings(log)
	require.Nil(t, log.PriceSnapshot)
	log.BillingType = BillingTypeBalance
	p.SimpleModeKeyRateLimitOnly = true
	p.recordMembershipSavings(log)
	require.Nil(t, log.PriceSnapshot)
	p.SimpleModeKeyRateLimitOnly = false
	(&checkReceipt{waive: true}).prepare(log, p)
	p.recordMembershipSavings(log)
	require.Nil(t, log.PriceSnapshot)
	p.Cost = &CostBreakdown{beforeMembership: .002, ActualCost: 0}
	p.recordMembershipSavings(log)
	require.JSONEq(t, `{"membership_saved":0.002}`, *log.PriceSnapshot)
}

func (m *memberTestStore) SaveMembershipChoice(_ context.Context, _ int64, _ string, raw string, choice MembershipChoice) (bool, error) {
	if raw != m.value || m.facts.Choice.Version+1 != choice.Version {
		return false, nil
	}
	m.facts.Choice = choice
	return true, nil
}

func TestMembershipCustomerPeriod(t *testing.T) {
	ctx := context.Background()
	db := &memberTestStore{}
	settings := NewSettingService(db, nil)
	keys := &APIKeyService{membershipSettings: settings}
	rules := memberRules()
	rules.CooldownMonths = 3
	draft, err := settings.SaveMembershipPreview(ctx, MembershipDraft{Rules: rules})
	require.NoError(t, err)
	draft, err = settings.PublishMembership(ctx, draft.Version, "preview", true)
	require.NoError(t, err)
	choose := func(cycle string, version int64) error {
		return keys.ChooseMembershipCycle(ctx, 8, RoleUser, cycle, draft.Revision, version)
	}
	require.ErrorIs(t, choose("month", 0), ErrMembershipConflict)
	require.Zero(t, db.facts.Choice)
	draft, err = settings.PublishMembership(ctx, draft.Version, "live", true)
	require.NoError(t, err)
	require.ErrorIs(t, keys.ChooseMembershipCycle(ctx, 8, RoleAdmin, "month", 1, 0), ErrMembershipInvalid)
	require.ErrorIs(t, choose("weekly", 0), ErrMembershipInvalid)
	require.ErrorIs(t, keys.ChooseMembershipCycle(ctx, 8, RoleUser, "month", 99, 0), ErrMembershipConflict)
	require.ErrorIs(t, choose("rolling", 0), ErrMembershipLocked)
	require.Zero(t, db.facts.Choice)
	require.NoError(t, choose("month", 0))
	require.Equal(t, int64(1), db.facts.Choice.Version)
	require.ErrorIs(t, choose("rolling", 0), ErrMembershipConflict)
	require.ErrorIs(t, choose("rolling", 1), ErrMembershipLocked)
	db.facts.Choice.ConfirmedAt = time.Now().AddDate(0, -4, 0)
	require.ErrorIs(t, choose("month", 1), ErrMembershipLocked)
	require.NoError(t, choose("rolling", 1))
	require.Equal(t, "rolling", db.facts.Choice.Cycle)
	rules.Cycle = "month"
	rules.EnabledCycles = []string{"month"}
	draft, err = settings.SaveMembershipPreview(ctx, MembershipDraft{Version: draft.Version, Rules: rules})
	require.NoError(t, err)
	draft, err = settings.PublishMembership(ctx, draft.Version, "live", true)
	require.NoError(t, err)
	require.ErrorIs(t, choose("month", 2), ErrMembershipLocked)
	require.Equal(t, "rolling", db.facts.Choice.Cycle)
	v := draft.Live.project(8, db.facts, nil, time.Now())
	require.Equal(t, "month", v.Cycle)
	require.Nil(t, v.Alternate)
}

func TestMembershipCalendarChoiceAndBilling(t *testing.T) {
	for _, pair := range [][2]string{{"2028-01-31", "2028-02-29"}, {"2027-01-30", "2027-02-28"}, {"2027-12-31", "2028-01-31"}} {
		at, err := time.Parse(time.RFC3339, pair[0]+"T00:15:07+08:00")
		require.NoError(t, err)
		choice := MembershipChoice{Version: 1, ConfirmedAt: at.UTC()}
		require.Equal(t, pair[1]+"T00:15:07+08:00", choice.nextSwitch(1).Format(time.RFC3339))
		require.True(t, choice.nextSwitch(0).IsZero())
	}
	r := memberRules()
	pub := &MembershipPublication{Revision: 1, Rules: r}
	now := time.Date(2027, 1, 31, 16, 0, 0, 0, time.UTC)
	f := MembershipFacts{Days: []MembershipDay{{Date: "2027-01-30", Amount: decimal.NewFromInt(20)}, {Date: "2027-02-01", Amount: decimal.NewFromInt(10)}}}
	g := Group{ID: 1, RateMultiplier: .2, SubscriptionType: SubscriptionTypeStandard, Status: StatusActive}
	before, _ := pub.evaluate(1, f, now)
	f.Choice = MembershipChoice{Version: 1, Cycle: "month", ConfirmedAt: now}
	after, _ := pub.evaluate(1, f, now)
	require.Equal(t, 15, before.concurrency(1, RoleUser))
	require.Equal(t, 5, after.concurrency(1, RoleUser))
	require.Equal(t, .16, before.rate(&g, .2))
	require.Equal(t, .18, after.rate(&g, .2))
	v := pub.project(1, f, []Group{g}, now)
	require.Equal(t, "month", v.Cycle)
	require.Equal(t, 1, v.Tier)
	require.Equal(t, 3, v.Alternate.Tier)
	require.Equal(t, "rolling", v.Alternate.Cycle)
	require.Len(t, v.Alternate.Days, 2)
	require.Equal(t, "rolling", r.Cycle)
	require.Equal(t, "month", f.Choice.Cycle)
	for _, bad := range [][]string{{}, {"month"}, {"rolling", "other"}, {"rolling", "rolling"}, {"month", "month", "rolling"}} {
		r.EnabledCycles = bad
		require.False(t, r.Valid())
	}
}
