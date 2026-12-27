package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

const behaviorSetting = "channel_model_behavior_profiles_v1"
const maxBehaviorProfiles = 96

type behaviorCapture struct {
	Version string          `json:"version"`
	Pattern behaviorPattern `json:"pattern"`
}
type behaviorProfile struct {
	behaviorCapture
	Model string    `json:"model"`
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
}
type BehaviorProfileSummary struct {
	ID     string    `json:"id"`
	Model  string    `json:"model"`
	At     time.Time `json:"at"`
	Active bool      `json:"active"`
	Pairs  int       `json:"pairs"`
	Total  int       `json:"total"`
}

func (cfg *ModelCheckSettings) loadProfiles(raw string) error {
	cfg.profileRaw = raw
	if raw == "" {
		return nil
	}
	if json.Unmarshal([]byte(raw), &cfg.profiles) != nil || len(cfg.profiles) > maxBehaviorProfiles {
		return errCheckUnavailable
	}
	seen := map[string]bool{}
	for _, p := range cfg.profiles {
		name := strings.ToLower(p.Model)
		if _, err := uuid.Parse(p.ID); err != nil || seen[name] || !validBehaviorModel(p.Model) || !signaturePattern.MatchString(p.Version) || !p.Pattern.valid() || p.Pattern.stability() < minStablePairs {
			return errCheckUnavailable
		}
		seen[name] = true
	}
	return nil
}
func (cfg ModelCheckSettings) BehaviorProfiles() []BehaviorProfileSummary {
	version := cfg.behaviorVersion()
	profiles := make([]BehaviorProfileSummary, 0, len(cfg.profiles))
	for _, p := range cfg.profiles {
		profiles = append(profiles, BehaviorProfileSummary{ID: p.ID, Model: p.Model, At: p.At, Active: p.Version == version, Pairs: p.Pattern.stability(), Total: behaviorTotal})
	}
	return profiles
}

// Kept only in the owner's private history. The server reads patterns back by
// job ID, never from client-provided model names, reports or answer vectors.
type storedCheckReport struct {
	SharedID string `json:"shared_id,omitempty"`
	ModelCheckReport
	Capture *behaviorCapture `json:"private_capture,omitempty"`
}
type BehaviorProfileInput struct {
	ModelCheckTarget
	JobID   string `json:"job_id"`
	Confirm bool   `json:"confirm"`
}
type behaviorProfileWriter interface {
	CompareAndSetModelProfiles(context.Context, string, string, string) (bool, error)
}

var errProfileConflict = infraerrors.New(409, "CHECK_PROFILE_CHANGED", "基准已存在、配置已变化或报告不可用，请刷新后重试。")

func (s *ChannelMonitorV2Service) storeProfiles(ctx context.Context, cfg ModelCheckSettings) error {
	repo, ok := s.checks.settings.settingRepo.(behaviorProfileWriter)
	if !ok {
		return errCheckUnavailable
	}
	raw, err := json.Marshal(cfg.profiles)
	if err != nil {
		return errCheckUnavailable
	}
	written, err := repo.CompareAndSetModelProfiles(ctx, behaviorSetting, cfg.profileRaw, string(raw))
	if err != nil {
		return errCheckUnavailable
	}
	if !written {
		return errProfileConflict
	}
	return nil
}

// Admin-only. Never re-score the source report against itself or overwrite
// another baseline. Removing a reference is a separate intentional action.
func (s *ChannelMonitorV2Service) EnrollBehavior(ctx context.Context, user int64, in BehaviorProfileInput) error {
	if _, err := uuid.Parse(in.JobID); err != nil || !in.Confirm || user <= 0 || in.Kind != fingerprintKind || !in.valid() || !validBehaviorModel(in.Model) {
		return errCheckScope
	}
	if _, err := s.eligibleCheckGroup(ctx, user, in.ModelCheckTarget); err != nil {
		return err
	}
	cfg, err := s.CheckSettings(ctx)
	if err != nil {
		return err
	}
	records, err := s.checks.store.List(ctx, in.mine(user), 0, 5)
	if err != nil {
		return errCheckUnavailable
	}
	if !cfg.addProfile(records, in) {
		return errProfileConflict
	}
	return s.storeProfiles(ctx, cfg)
}
func (cfg ModelCheckSettings) canAddProfile(model string) bool {
	return len(cfg.profiles) < maxBehaviorProfiles && !slices.ContainsFunc(cfg.profiles, func(p behaviorProfile) bool { return strings.EqualFold(p.Model, model) })
}
func (cfg *ModelCheckSettings) addProfile(records []string, in BehaviorProfileInput) bool {
	if !cfg.canAddProfile(in.Model) {
		return false
	}
	for _, raw := range records {
		var job storedCheckReport
		if json.Unmarshal([]byte(raw), &job) != nil || job.ID != in.JobID || job.ModelCheckTarget != in.ModelCheckTarget || !job.At.After(time.Now().Add(-checkTTL)) {
			continue
		}
		c := job.Capture
		if c == nil || !job.CanEnroll || job.Valid != 3 || c.Version != cfg.behaviorVersion() || !c.Pattern.valid() || c.Pattern.stability() < minStablePairs {
			return false
		}
		cfg.profiles = append(cfg.profiles, behaviorProfile{behaviorCapture: *c, Model: job.Model, ID: uuid.NewString(), At: job.At})
		return true
	}
	return false
}
func (s *ChannelMonitorV2Service) RemoveBehavior(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return errCheckScope
	}
	cfg, err := s.CheckSettings(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(cfg.profiles, func(p behaviorProfile) bool { return p.ID == id })
	if index < 0 {
		return errProfileConflict
	}
	cfg.profiles = slices.Delete(cfg.profiles, index, index+1)
	return s.storeProfiles(ctx, cfg)
}
