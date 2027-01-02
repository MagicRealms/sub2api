package service

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"
	"github.com/tidwall/sjson"
)

// Readers never see the writable draft. Invalidate locally on save and bound
// propagation across instances, including the short rolling-upgrade overlap.
type membershipPublications struct {
	preview, live *MembershipPublication
	expires       time.Time
}
type membershipCache struct {
	mu    sync.Mutex
	value atomic.Pointer[membershipPublications]
}

func (c *membershipCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value.Store(nil)
}
func (s *SettingService) publications(ctx context.Context) (*membershipPublications, error) {
	c := &s.membershipCache
	if v := c.value.Load(); v != nil && time.Now().Before(v.expires) {
		return v, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.value.Load(); v != nil && time.Now().Before(v.expires) {
		return v, nil
	}
	d, err := s.MembershipPreview(ctx)
	if err != nil {
		return nil, err
	}
	v := &membershipPublications{preview: d.Preview, live: d.Live, expires: time.Now().Add(3 * time.Second)}
	c.value.Store(v)
	return v, nil
}

type MembershipDay struct {
	Date   string          `json:"date"`
	Amount decimal.Decimal `json:"amount"`
}
type MembershipFacts struct {
	Choice MembershipChoice
	Days   []MembershipDay
	Custom map[int64]bool
}

func (s *SettingService) membershipFacts(ctx context.Context, uid int64, at time.Time) (MembershipFacts, error) {
	r, ok := s.settingRepo.(interface {
		MembershipFacts(context.Context, int64, time.Time) (MembershipFacts, error)
	})
	if !ok {
		return MembershipFacts{}, errors.New("membership unavailable")
	}
	return r.MembershipFacts(ctx, uid, at)
}

var membershipZone = time.FixedZone("UTC+8", 8*3600)

type membershipBenefit struct {
	uid    int64
	rules  *MembershipRules
	tier   int
	custom map[int64]bool
}

func (p *MembershipPublication) evaluate(uid int64, f MembershipFacts, at time.Time) (*membershipBenefit, []MembershipDay) {
	now := at.In(membershipZone)
	since := now.AddDate(0, 0, -29)
	if p.Rules.cycleFor(f.Choice) == "month" {
		since = now.AddDate(0, 0, 1-now.Day())
	}
	start, end := since.Format(time.DateOnly), now.Format(time.DateOnly)
	days := []MembershipDay{}
	total := decimal.Zero
	for _, d := range f.Days {
		if d.Date >= start && d.Date <= end && d.Amount.IsPositive() {
			total = total.Add(d.Amount)
			days = append(days, d)
		}
	}
	b := &membershipBenefit{uid: uid, rules: p.Rules, custom: f.Custom}
	for i, l := range p.Rules.Levels {
		if total.LessThan(decimal.NewFromInt(int64(l.Points))) {
			break
		}
		b.tier = i + 1
	}
	return b, days
}

func membershipEligible(g *Group) bool {
	return g != nil && g.IsActive() && g.SubscriptionType == SubscriptionTypeStandard && !g.IsExclusive
}
func (o MembershipGroup) rate(base float64, tier int) float64 {
	if tier < 1 || tier > len(o.Discounts) || base <= o.Floor {
		return base
	}
	// Keep the decimal group multiplier identical in quotes, badges and charges.
	factor := decimal.NewFromInt(100).Sub(decimal.NewFromFloat(o.Discounts[tier-1])).Shift(-2)
	return math.Max(o.Floor, decimal.NewFromFloat(base).Mul(factor).InexactFloat64())
}
func (b *membershipBenefit) rate(g *Group, base float64) float64 {
	if b == nil || b.tier == 0 || !membershipEligible(g) || b.custom[g.ID] || base != g.RateMultiplier {
		return base
	}
	for _, o := range b.rules.Groups {
		if o.GroupID == g.ID {
			return o.rate(base, b.tier)
		}
	}
	return base
}

func (b *membershipBenefit) concurrency(base int, role string) int {
	// Preserve administrators, unlimited accounts and higher manual limits.
	if b == nil || b.tier == 0 || base <= 0 || role != RoleUser {
		return base
	}
	return max(base, b.rules.Levels[b.tier-1].Concurrency)
}

// Resolve once per authenticated request. Never mutate a cached key, user,
// group or custom-rate cache. The same snapshot survives async usage recording.
func (s *APIKeyService) applyMembership(ctx context.Context, k *APIKey) (*APIKey, error) {
	if s.membershipSettings == nil || k == nil || k.User == nil || k.User.Role != RoleUser || !k.IsActive() || !k.User.IsActive() {
		return k, nil
	}
	benefit, err := s.LiveMembership(ctx, k.UserID, k.User.Role)
	if err != nil {
		return nil, err
	}
	if benefit == nil {
		return k, nil
	}
	key, user := *k, *k.User
	key.membership = benefit
	user.Concurrency = benefit.concurrency(user.Concurrency, user.Role)
	key.User = &user
	return &key, nil
}

// LiveMembership deliberately ignores preview publications. Pricing consumers
// receive only the effective token rate for groups they already have access to.
func (s *APIKeyService) LiveMembership(ctx context.Context, uid int64, role string) (*membershipBenefit, error) {
	if s == nil || s.membershipSettings == nil || role != RoleUser {
		return nil, nil
	}
	p, err := s.membershipSettings.publications(ctx)
	if err != nil || p.live == nil {
		return nil, err
	}
	now := time.Now()
	f, err := s.membershipSettings.membershipFacts(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	b, _ := p.live.evaluate(uid, f, now)
	if b.tier == 0 {
		return nil, nil
	}
	return b, nil
}

func (b *membershipBenefit) DisplayRate(g *Group) *float64 {
	if b == nil || g == nil {
		return nil
	}
	rate := b.rate(g, g.RateMultiplier)
	if rate >= g.RateMultiplier {
		return nil
	}
	return &rate
}

type membershipContextKey struct{}

func (k *APIKey) WithMembership(ctx context.Context) context.Context {
	if k == nil || k.membership == nil {
		return ctx
	}
	return context.WithValue(ctx, membershipContextKey{}, k.membership)
}
func membershipProfitRate(ctx context.Context, userID int64, g *Group, base float64) float64 {
	if b, ok := ctx.Value(membershipContextKey{}).(*membershipBenefit); ok && b.uid == userID {
		return b.rate(g, base)
	}
	return base
}

func (k *APIKey) MembershipTokenRate(base float64) float64 {
	if k == nil || k.membership == nil || k.membership.uid != k.UserID {
		return base
	}
	return k.membership.rate(k.Group, base)
}

// Only adjust the customer's token charge. Keep upstream cost, peak multiplier,
// media, per-request prices and subscription metering intact.
func (k *APIKey) applyMemberCharge(cost *CostBreakdown, rate float64, media bool, at time.Time) {
	if media || k == nil || k.membership == nil || k.Group == nil || cost == nil || cost.ActualCost <= 0 || rate <= 0 ||
		(cost.BillingMode != "" && cost.BillingMode != string(BillingModeToken)) {
		return
	}
	base := k.Group.RateMultiplier
	if base <= 0 || rate != base*k.Group.PeakMultiplierAt(at) {
		return
	}
	discounted := k.MembershipTokenRate(base)
	if discounted >= base {
		return
	}
	effective := discounted * k.Group.PeakMultiplierAt(at)
	cost.beforeMembership = cost.ActualCost
	cost.ActualCost *= discounted / base
	cost.RoutingRateMultiplier = &effective
}

// Only stamp a settled balance request. A later rule or tier change must never
// reprice history. Keep the existing price-book fields private and intact.
func (p *postUsageBillingParams) recordMembershipSavings(log *UsageLog) {
	if log == nil || log.BillingType != BillingTypeBalance || p.SimpleModeKeyRateLimitOnly ||
		p.IsSubscriptionBill || p.Cost == nil || !(p.Cost.beforeMembership > log.ActualCost) || math.IsInf(p.Cost.beforeMembership, 0) ||
		log.ActualCost < 0 || p.Cost.ActualCost != log.ActualCost {
		return
	}
	saved := decimal.NewFromFloat(p.Cost.beforeMembership).Round(10).Sub(decimal.NewFromFloat(log.ActualCost).Round(10))
	if !saved.IsPositive() {
		return
	}
	snapshot := "{}"
	if log.PriceSnapshot != nil {
		snapshot = *log.PriceSnapshot
	}
	if value, err := sjson.SetRaw(snapshot, "membership_saved", saved.String()); err == nil {
		log.PriceSnapshot = &value
	}
}

type MembershipOfferView struct {
	ID    int64     `json:"id"`
	Name  string    `json:"name"`
	Base  float64   `json:"base"`
	Rates []float64 `json:"rates"`
}
type MembershipView struct {
	Alternate      *MembershipPeriod     `json:"alternate,omitempty"`
	CooldownMonths int                   `json:"cooldown_months"`
	ChoiceVersion  int64                 `json:"choice_version"`
	NextSwitchAt   *time.Time            `json:"next_switch_at,omitempty"`
	Revision       int64                 `json:"revision"`
	Cycle          string                `json:"cycle"`
	Tier           int                   `json:"tier"`
	Levels         []MembershipLevel     `json:"levels"`
	Days           []MembershipDay       `json:"days"`
	Groups         []MembershipOfferView `json:"groups"`
}
type MembershipProfile struct {
	Today   string          `json:"today,omitempty"`
	Preview *MembershipView `json:"preview,omitempty"`
	Live    *MembershipView `json:"live,omitempty"`
}

// MembershipBadge is the only membership information needed in the admin list.
type MembershipBadge struct {
	Tier    int  `json:"tier"`
	Preview bool `json:"preview"`
}

func (s *SettingService) AdminMembershipBadges(ctx context.Context, users []User) (map[int64]*MembershipBadge, error) {
	badges := make(map[int64]*MembershipBadge, len(users))
	ids := make([]int64, 0, len(users))
	for i := range users {
		if users[i].Role == RoleUser {
			ids = append(ids, users[i].ID)
			badges[users[i].ID] = &MembershipBadge{}
		}
	}
	if len(ids) == 0 {
		return badges, nil
	}
	pubs, err := s.publications(ctx)
	if err != nil {
		return nil, err
	}
	plan := pubs.live
	if plan == nil {
		plan = pubs.preview
	}
	if plan == nil {
		return badges, nil
	}
	r, ok := s.settingRepo.(interface {
		MembershipPageFacts(context.Context, []int64, time.Time) (map[int64]MembershipFacts, error)
	})
	if !ok {
		return nil, errors.New("membership unavailable")
	}
	now := time.Now()
	page, err := r.MembershipPageFacts(ctx, ids, now)
	if err != nil {
		return nil, err
	}
	for _, uid := range ids {
		b, _ := plan.evaluate(uid, page[uid], now)
		badges[uid].Tier = b.tier
		badges[uid].Preview = pubs.live == nil
	}
	return badges, nil
}

func (p *MembershipPublication) project(uid int64, f MembershipFacts, groups []Group, now time.Time) *MembershipView {
	if p == nil {
		return nil
	}
	b, days := p.evaluate(uid, f, now)
	v := &MembershipView{Revision: p.Revision, Cycle: p.Rules.cycleFor(f.Choice), Tier: b.tier, Levels: p.Rules.Levels, Days: days, Groups: []MembershipOfferView{}}
	v.CooldownMonths = p.Rules.CooldownMonths
	v.ChoiceVersion = f.Choice.Version
	if next := f.Choice.nextSwitch(v.CooldownMonths); next.After(now) {
		v.NextSwitchAt = &next
	}
	other := "rolling"
	if v.Cycle == "rolling" {
		other = "month"
	}
	if p.Rules.available(other) {
		// Project both options from the same snapshot without changing the cached publication.
		f.Choice.Cycle = other
		alt, otherDays := p.evaluate(uid, f, now)
		v.Alternate = &MembershipPeriod{Cycle: other, Tier: alt.tier, Days: otherDays}
	}
	for _, o := range p.Rules.Groups {
		for i := range groups {
			g := &groups[i]
			if o.GroupID != g.ID || !membershipEligible(g) || f.Custom[g.ID] {
				continue
			}
			offer := MembershipOfferView{ID: g.ID, Name: g.Name, Base: g.RateMultiplier}
			for tier := range p.Rules.Levels {
				offer.Rates = append(offer.Rates, o.rate(g.RateMultiplier, tier+1))
			}
			v.Groups = append(v.Groups, offer)
		}
	}
	return v
}

func (s *APIKeyService) MyMembership(ctx context.Context, uid int64) (MembershipProfile, error) {
	var v MembershipProfile
	if s.membershipSettings == nil {
		return v, nil
	}
	pubs, err := s.membershipSettings.publications(ctx)
	if err != nil || (pubs.preview == nil && pubs.live == nil) {
		return v, err
	}
	groups, err := s.GetAvailableGroups(ctx, uid)
	if err != nil {
		return v, err
	}
	now := time.Now()
	f, err := s.membershipSettings.membershipFacts(ctx, uid, now)
	if err != nil {
		return v, err
	}
	v.Today = now.In(membershipZone).Format(time.DateOnly)
	v.Live = pubs.live.project(uid, f, groups, now)
	v.Preview = pubs.preview.project(uid, f, groups, now)
	return v, nil
}
