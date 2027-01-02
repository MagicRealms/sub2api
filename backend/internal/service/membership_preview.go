package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Keep the original draft key. Only explicit publications are consumed outside admin.
const membershipPreviewKey = "admin_membership_preview_v1"

var (
	ErrMembershipConflict = errors.New("membership draft changed")
	ErrMembershipInvalid  = errors.New("invalid membership draft")
)

type MembershipLevel struct {
	Name        string `json:"name"`
	Points      int    `json:"points"`
	Concurrency int    `json:"concurrency"`
}

type MembershipGroup struct {
	GroupID   int64     `json:"group_id"`
	Floor     float64   `json:"floor"`
	Discounts []float64 `json:"discounts"`
}

type MembershipRules struct {
	EnabledCycles  []string          `json:"enabled_cycles,omitempty"`
	Cycle          string            `json:"cycle"`
	CooldownMonths int               `json:"cooldown_months"`
	Budget         float64           `json:"budget"`
	Levels         []MembershipLevel `json:"levels"`
	Groups         []MembershipGroup `json:"groups"`
}

type MembershipPublication struct {
	Revision    int64            `json:"revision"`
	PublishedAt time.Time        `json:"published_at"`
	Rules       *MembershipRules `json:"rules"`
}

type MembershipDraft struct {
	Revision  int64                  `json:"revision,omitempty"`
	Preview   *MembershipPublication `json:"preview,omitempty"`
	Live      *MembershipPublication `json:"live,omitempty"`
	Version   int64                  `json:"version"`
	UpdatedAt *time.Time             `json:"updated_at,omitempty"`
	Rules     *MembershipRules       `json:"rules"`
}

type MembershipImpact struct {
	Cycle         string  `json:"cycle"`
	GroupID       int64   `json:"group_id"`
	Level         int     `json:"level"`
	Users         int64   `json:"users"`
	Beneficiaries int64   `json:"beneficiaries"`
	Cost          float64 `json:"cost"`
	Savings       float64 `json:"savings"`
}

type MembershipReport struct {
	AsOf time.Time          `json:"as_of"`
	Rows []MembershipImpact `json:"rows"`
}

type membershipPreviewRepository interface {
	SaveMembershipDraft(context.Context, string, string, string) (bool, error)
	EstimateMembership(context.Context, MembershipRules, time.Time) ([]MembershipImpact, error)
}

func inMembershipRange(v, max float64) bool {
	return v >= 0 && v <= max && math.Abs(v*10000-math.Round(v*10000)) < 1e-6
}

func (rules *MembershipRules) Valid() bool {
	if rules == nil || (rules.Cycle != "rolling" && rules.Cycle != "month") || rules.CooldownMonths < 0 || rules.CooldownMonths > 12 ||
		!inMembershipRange(rules.Budget, 1e9) || len(rules.Levels) != 5 || len(rules.Groups) > 100 || rules.Groups == nil {
		return false
	}
	if rules.EnabledCycles != nil {
		if len(rules.EnabledCycles) < 1 || len(rules.EnabledCycles) > 2 || !rules.available(rules.Cycle) {
			return false
		}
		if len(rules.EnabledCycles) == 2 && (!rules.available("rolling") || !rules.available("month")) {
			return false
		}
	}
	prev := 0
	prevSlots := 0
	for _, level := range rules.Levels {
		if level.Points <= prev || level.Points > 100000000 || level.Concurrency < prevSlots || level.Concurrency < 1 || level.Concurrency > 10000 ||
			utf8.RuneCountInString(level.Name) > 16 || strings.TrimSpace(level.Name) == "" || strings.IndexFunc(level.Name, unicode.IsControl) >= 0 {
			return false
		}
		prev, prevSlots = level.Points, level.Concurrency
	}
	seen := map[int64]bool{}
	for _, group := range rules.Groups {
		if group.GroupID < 1 || group.GroupID > 9007199254740991 || seen[group.GroupID] || !inMembershipRange(group.Floor, 10000) || len(group.Discounts) != len(rules.Levels) {
			return false
		}
		seen[group.GroupID] = true
		last := 0.0
		for _, rate := range group.Discounts {
			if !inMembershipRange(rate, 100) || rate < last {
				return false
			}
			last = rate
		}
	}
	return true
}

func (s *SettingService) MembershipPreview(ctx context.Context) (MembershipDraft, error) {
	draft, _, err := s.readMembershipDraft(ctx)
	return draft, err
}

func (s *SettingService) readMembershipDraft(ctx context.Context) (MembershipDraft, string, error) {
	var draft MembershipDraft
	value, err := s.settingRepo.GetValue(ctx, membershipPreviewKey)
	if errors.Is(err, ErrSettingNotFound) {
		return draft, "", nil
	}
	if err != nil {
		return draft, "", err
	}
	if err = json.Unmarshal([]byte(value), &draft); err != nil {
		return draft, "", err
	}
	if draft.Version <= 0 || !draft.Rules.Valid() {
		return draft, "", errors.New("corrupt membership preview")
	}
	if draft.Revision == 0 {
		draft.Revision = draft.Version
	} // w08
	for _, p := range []*MembershipPublication{draft.Preview, draft.Live} {
		if p != nil && (p.Revision < 1 || p.Revision > draft.Revision || !p.Rules.Valid()) {
			return draft, "", errors.New("corrupt membership publication")
		}
	}
	return draft, value, nil
}

func (s *SettingService) SaveMembershipPreview(ctx context.Context, input MembershipDraft) (MembershipDraft, error) {
	if !input.Rules.Valid() {
		return MembershipDraft{}, ErrMembershipInvalid
	}
	return s.updateMembership(ctx, input.Version, func(d *MembershipDraft) error {
		now := time.Now().UTC()
		d.Rules = input.Rules
		d.UpdatedAt = &now
		d.Revision = d.Version + 1
		return nil
	})
}

// Publication changes only one slot and always uses the saved server-side rules.
// A stale browser cannot publish someone else's edits or overwrite the other slot.
func (s *SettingService) PublishMembership(ctx context.Context, version int64, target string, enabled bool) (MembershipDraft, error) {
	return s.updateMembership(ctx, version, func(d *MembershipDraft) error {
		var slot **MembershipPublication
		switch target {
		case "preview":
			slot = &d.Preview
		case "live":
			slot = &d.Live
		default:
			return ErrMembershipInvalid
		}
		if !d.Rules.Valid() {
			return ErrMembershipInvalid
		}
		if enabled {
			if s.defaultSubGroupReader != nil {
				for _, item := range d.Rules.Groups {
					g, err := s.defaultSubGroupReader.GetByID(ctx, item.GroupID)
					if err != nil || !membershipEligible(g) {
						return ErrMembershipInvalid
					}
				}
			}
			*slot = &MembershipPublication{Revision: d.Revision, PublishedAt: time.Now().UTC(), Rules: d.Rules}
		} else {
			*slot = nil
		}
		return nil
	})
}

func (s *SettingService) updateMembership(ctx context.Context, version int64, edit func(*MembershipDraft) error) (MembershipDraft, error) {
	store, ok := s.settingRepo.(membershipPreviewRepository)
	if !ok {
		return MembershipDraft{}, errors.New("membership preview unavailable")
	}
	input, previous, err := s.readMembershipDraft(ctx)
	if err != nil {
		return MembershipDraft{}, err
	}
	if input.Version != version {
		return MembershipDraft{}, ErrMembershipConflict
	}
	if err := edit(&input); err != nil {
		return MembershipDraft{}, err
	}
	input.Version++
	data, err := json.Marshal(input)
	if err != nil {
		return MembershipDraft{}, err
	}
	saved, err := store.SaveMembershipDraft(ctx, membershipPreviewKey, previous, string(data))
	if err != nil {
		return MembershipDraft{}, err
	}
	if !saved {
		return MembershipDraft{}, ErrMembershipConflict
	}
	s.membershipCache.invalidate()
	return input, nil
}

func (s *SettingService) EstimateMembership(ctx context.Context, rules MembershipRules) (MembershipReport, error) {
	if !rules.Valid() {
		return MembershipReport{}, ErrMembershipInvalid
	}
	store, ok := s.settingRepo.(membershipPreviewRepository)
	if !ok {
		return MembershipReport{}, errors.New("membership preview unavailable")
	}
	asOf := time.Now().UTC()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rows, err := store.EstimateMembership(ctx, rules, asOf)
	return MembershipReport{AsOf: asOf, Rows: rows}, err
}
