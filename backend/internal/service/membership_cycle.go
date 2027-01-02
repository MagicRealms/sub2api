package service

import (
	"context"
	"errors"
	"time"
)

// A missing selection uses the publication's default without starting a cooldown.
type MembershipChoice struct {
	Cycle       string
	Version     int64
	ConfirmedAt time.Time
}

type MembershipPeriod struct {
	Cycle string          `json:"cycle"`
	Tier  int             `json:"tier"`
	Days  []MembershipDay `json:"days"`
}

func validCycle(c string) bool { return c == "rolling" || c == "month" }

// Older publications only stored their default. They support both periods.
func (r *MembershipRules) available(c string) bool {
	if !validCycle(c) {
		return false
	}
	if r.EnabledCycles == nil {
		return true
	}
	for _, option := range r.EnabledCycles {
		if option == c {
			return true
		}
	}
	return false
}

func (r *MembershipRules) cycleFor(c MembershipChoice) string {
	if r.available(c.Cycle) {
		return c.Cycle
	}
	return r.Cycle
}

// Clamp the day to the target month's last day, preserving Beijing wall time.
// Adding one month to January 31 must not roll into March.
func (c MembershipChoice) nextSwitch(months int) time.Time {
	if c.Version == 0 || months == 0 {
		return time.Time{}
	}
	t := c.ConfirmedAt.In(membershipZone)
	last := time.Date(t.Year(), t.Month()+time.Month(months)+1, 0, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), membershipZone)
	return last.AddDate(0, 0, min(t.Day(), last.Day())-last.Day())
}

var ErrMembershipLocked = errors.New("membership cycle is locked")

// Applying the default never consumes a change. Only a switch to the other
// period can start the cooldown, using the displayed live and user versions.
func (s *APIKeyService) ChooseMembershipCycle(ctx context.Context, uid int64, role, cycle string, revision, version int64) error {
	if role != RoleUser || uid <= 0 || !validCycle(cycle) || revision < 1 || version < 0 || s.membershipSettings == nil {
		return ErrMembershipInvalid
	}
	settings := s.membershipSettings
	draft, raw, err := settings.readMembershipDraft(ctx)
	if err != nil {
		return err
	}
	plan := draft.Live
	if plan == nil || plan.Revision != revision {
		return ErrMembershipConflict
	}
	rules := plan.Rules
	if !rules.available("rolling") || !rules.available("month") {
		return ErrMembershipLocked
	}
	now := time.Now().UTC()
	facts, err := settings.membershipFacts(ctx, uid, now)
	if err != nil {
		return err
	}
	if version != facts.Choice.Version {
		return ErrMembershipConflict
	}
	if rules.cycleFor(facts.Choice) == cycle || now.Before(facts.Choice.nextSwitch(rules.CooldownMonths)) {
		return ErrMembershipLocked
	}
	store, ok := settings.settingRepo.(interface {
		SaveMembershipChoice(context.Context, int64, string, string, MembershipChoice) (bool, error)
	})
	if !ok {
		return errors.New("membership preferences unavailable")
	}
	saved, err := store.SaveMembershipChoice(ctx, uid, membershipPreviewKey, raw, MembershipChoice{Cycle: cycle, Version: version + 1, ConfirmedAt: now})
	if err != nil {
		return err
	}
	if !saved {
		return ErrMembershipConflict
	}
	return nil
}
