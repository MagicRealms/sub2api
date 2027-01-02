package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/google/uuid"
)

const (
	modelCheckSetting = "channel_model_checks_v1"
	checkPrefix       = "monitor:checks:v1:"
	checkTTL          = 7 * 24 * time.Hour
	fingerprintKind   = "fingerprint"
	svgKind           = "svg"
)

var (
	errCheckUnavailable = infraerrors.New(503, "CHECK_UNAVAILABLE", "检测暂不可用，请稍后再试。")
	errCheckChanged     = infraerrors.New(409, "CHECK_CHANGED", "报价已变更、过期或已使用，请查看历史后重新预估。")
	errCheckScope       = infraerrors.New(403, "CHECK_SCOPE", "此模型或分组不可用于当前账户检测。")
	errCheckKey         = infraerrors.New(403, "CHECK_KEY", "请选择自己名下已启用、允许访问此分组且额度充足的密钥。")
	errCheckPrice       = infraerrors.New(400, "CHECK_PRICE", "此模型不支持文本检测或没有可用价格，未发起请求。")
	checkModelName      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_@.:/-]{0,159}$`)
	nonChatCheck        = regexp.MustCompile(`(?i)(image|nano-banana|imagen|dall-e|embedding|moderation|whisper|audio|tts-|video|sora-|veo-|realtime|rerank|imagine|cogview|cogvideo|midjourney)`)
)

type ModelCheckStore interface {
	RemoveReport(ctx context.Context, privateKey, sharedKey, latestKey string, selectRows ModelCheckSelector) (bool, error)
	GetMany(context.Context, []string) (map[string]string, error)
	ListHeads(context.Context, []string) (map[string]string, error)
	List(context.Context, string, int64, int64) ([]string, error)
	Put(context.Context, string, string, time.Duration) error
	Claim(context.Context, string, string, string, int, string, string, time.Duration) (int, error)
	SaveReport(context.Context, string, []byte, string, []byte, string, string, time.Duration, string, string) error
}

type modelChecks struct {
	store    ModelCheckStore
	settings *SettingService
	prices   *ModelPricingResolver
}

type ModelCheckSettings struct {
	profiles           []behaviorProfile
	profileRaw         string
	References         []CheckReference `json:"references,omitempty"`
	Enabled            bool             `json:"enabled"`
	FingerprintEnabled bool             `json:"fingerprint_enabled"`
	SVGEnabled         bool             `json:"svg_enabled"`
	FingerprintPrompt  string           `json:"fingerprint_prompt"`
	SVGPrompt          string           `json:"svg_prompt"`
	FingerprintTokens  int              `json:"fingerprint_tokens"`
	SVGTokens          int              `json:"svg_tokens"`
	Cooldown           int              `json:"cooldown"`
	ReasoningEffort    string           `json:"reasoning_effort"`
}

func DefaultModelCheckSettings() ModelCheckSettings {
	return ModelCheckSettings{
		Enabled: true, FingerprintEnabled: true, SVGEnabled: true, Cooldown: 20, FingerprintTokens: 2048, SVGTokens: 32000,
		ReasoningEffort:   "max",
		FingerprintPrompt: "Perform a model fingerprint check. Reply with one JSON object only. Do not call tools, add explanations, or change the requested fields.",
		SVGPrompt:         "Generate an animated SVG of a pelican riding a bicycle. The wheels should rotate, the pedals and the pelican's legs should turn together with the crank, the wings should flap gently, and the road or background should move to show the bicycle travelling forward. Use a 400x300 viewBox and make the animation loop smoothly."}
}
func (cfg ModelCheckSettings) valid() bool {
	effort := NormalizeMaxReasoningEffort(cfg.ReasoningEffort)
	return validCheckReferences(cfg.References) && cfg.Cooldown >= 5 && cfg.Cooldown <= 3600 && cfg.FingerprintTokens >= 128 && cfg.FingerprintTokens <= 4096 && cfg.SVGTokens >= 1024 && cfg.SVGTokens <= 32000 && strings.TrimSpace(cfg.FingerprintPrompt) != "" && strings.TrimSpace(cfg.SVGPrompt) != "" && len([]rune(cfg.FingerprintPrompt)) <= 1500 && len([]rune(cfg.SVGPrompt)) <= 3000 && effort != ""
}
func (cfg ModelCheckSettings) permits(kind string) bool {
	return cfg.Enabled && ((kind == fingerprintKind && cfg.FingerprintEnabled) || (kind == svgKind && cfg.SVGEnabled))
}

func (s *ChannelMonitorV2Service) CheckSettings(ctx context.Context) (ModelCheckSettings, error) {
	cfg := DefaultModelCheckSettings()
	if s.checks == nil || s.checks.settings == nil {
		return cfg, errCheckUnavailable
	}
	m, err := s.checks.settings.settingRepo.GetMultiple(ctx, []string{modelCheckSetting, behaviorSetting})
	if err != nil {
		return cfg, errCheckUnavailable
	}
	// Upgrade the settings written by the previous one-shot checker in memory.
	// Explicit administrator customizations remain intact, while the old built-in
	// Chinese prompts are replaced by the public A6-compatible defaults.
	legacy := DefaultModelCheckSettings()
	if v := m[modelCheckSetting]; v != "" {
		if json.Unmarshal([]byte(v), &cfg) != nil {
			return cfg, errCheckUnavailable
		}
	}
	if cfg.SVGPrompt == "Generate an SVG of a pelican riding a bicycle. Reply with the SVG code only." {
		cfg.SVGPrompt = legacy.SVGPrompt
		if cfg.SVGTokens == 16384 {
			cfg.SVGTokens = legacy.SVGTokens
		}
	}
	if strings.Contains(cfg.SVGPrompt, "请绘制一只鹈鹕") {
		cfg.SVGPrompt = legacy.SVGPrompt
		cfg.SVGTokens = legacy.SVGTokens
	}
	if strings.Contains(cfg.FingerprintPrompt, "独立完成下面的随机盲测") {
		cfg.FingerprintPrompt = legacy.FingerprintPrompt
		cfg.FingerprintTokens = legacy.FingerprintTokens
	}
	if NormalizeMaxReasoningEffort(cfg.ReasoningEffort) == "" {
		cfg.ReasoningEffort = legacy.ReasoningEffort
	}
	if !cfg.valid() || cfg.loadProfiles(m[behaviorSetting]) != nil {
		return cfg, errCheckUnavailable
	}
	return cfg, nil
}
func (s *ChannelMonitorV2Service) SaveCheckSettings(ctx context.Context, cfg ModelCheckSettings) error {
	if !cfg.valid() {
		return infraerrors.BadRequest("CHECK_SETTINGS", "请检查两项提示词、输出长度和冷却时间。")
	}
	data, err := json.Marshal(cfg)
	if err != nil || s.checks == nil || s.checks.settings == nil || s.checks.settings.settingRepo.Set(ctx, modelCheckSetting, string(data)) != nil {
		return errCheckUnavailable
	}
	return nil
}

type ModelCheckTarget struct {
	GroupID int64  `json:"group_id"`
	Model   string `json:"model"`
	Kind    string `json:"kind"`
}
type ModelCheckInput struct {
	PrioritizeOutput bool `json:"prioritize_output,omitempty"`
	ModelCheckTarget
	KeyID   int64  `json:"key_id"`
	QuoteID string `json:"quote_id"`
	Confirm bool   `json:"confirm"`
}
type CheckEvidence struct {
	Dimension string `json:"dimension"`
	Verdict   string `json:"verdict"`
}
type ModelCheckReport struct {
	Behavior  *BehaviorResult `json:"behavior,omitempty"`
	CanEnroll bool            `json:"can_enroll,omitempty"`
	capture   *behaviorCapture
	ID        string `json:"id"`
	ModelCheckTarget
	Status          string           `json:"status"`
	At              time.Time        `json:"at"`
	Duration        int64            `json:"duration_ms"`
	Evidence        []CheckEvidence  `json:"evidence,omitempty"`
	SVG             string           `json:"svg,omitempty"`
	KeyID           int64            `json:"-"`
	Attempts        int              `json:"attempts,omitempty"`
	Valid           int              `json:"valid"`
	Samples         []CheckSample    `json:"samples,omitempty"`
	Reason          string           `json:"reason,omitempty"`
	Identity        *CheckIdentity   `json:"identity,omitempty"`
	Candidates      []CheckCandidate `json:"candidates,omitempty"`
	Reference       string           `json:"reference,omitempty"`
	RequestedEffort string           `json:"requested_effort,omitempty"`
	runningData     string
}
type CheckKeyOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type ModelCheckHistory struct {
	CanPrioritizeOutput bool               `json:"can_prioritize_output,omitempty"`
	Pending             *ModelCheckReport  `json:"pending,omitempty"`
	Keys                []CheckKeyOption   `json:"keys"`
	Mine                []ModelCheckReport `json:"mine"`
	Shared              []ModelCheckReport `json:"shared"`
	Enabled             bool               `json:"enabled"`
	Reason              string             `json:"reason,omitempty"`
	Cooldown            int                `json:"cooldown"`
}
type ModelCheckQuote struct {
	Requests     int       `json:"requests"`
	Effort       string    `json:"effort"`
	ID           string    `json:"id"`
	Estimate     float64   `json:"estimate"`
	Balance      float64   `json:"balance"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func checkPair(group int64, model string) string { return strconv.FormatInt(group, 10) + "/" + model }
func (t ModelCheckTarget) valid() bool {
	return t.GroupID > 0 && checkModelName.MatchString(t.Model) && !strings.Contains(t.Model, "..") && !strings.EqualFold(t.Model, "unknown") && !strings.EqualFold(t.Model, "other") && (t.Kind == fingerprintKind || t.Kind == svgKind)
}
func (t ModelCheckTarget) suffix() string { return checkPair(t.GroupID, t.Model) + "/" + t.Kind }
func (t ModelCheckTarget) mine(user int64) string {
	return checkPrefix + "mine:" + strconv.FormatInt(user, 10) + ":" + t.suffix()
}
func (t ModelCheckTarget) shared() string { return summaryKey(checkPair(t.GroupID, t.Model), t.Kind) }

func summaryKey(pair, kind string) string { return checkPrefix + "summary:" + pair + "/" + kind }

// Read only the pairs already visible in this viewer's result. No upstream I/O.
func (m *modelChecks) statuses(ctx context.Context, cards *ChannelMonitorV2GroupCards) map[string]string {
	if m.store == nil {
		return nil
	}
	pairs := map[string]struct{}{}
	for _, item := range cards.ModelItems {
		if item.GroupID != nil {
			pairs[checkPair(*item.GroupID, item.Model)] = struct{}{}
		}
	}
	for id, history := range cards.ProbeHistoryByGroup {
		for _, item := range history {
			pairs[checkPair(id, item.Model)] = struct{}{}
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(pairs))
	for pair := range pairs {
		keys = append(keys, checkPrefix+"latest:"+pair)
	}
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	values, err := m.store.GetMany(ctx, keys)
	if err != nil {
		return nil
	}
	statuses := map[string]string{}
	var pending []string
	for key, text := range values {
		pair := strings.TrimPrefix(key, checkPrefix+"latest:")
		statuses[pair] = text
		if text == "limited" || text == "matched" || text == "different" {
			pending = append(pending, summaryKey(pair, fingerprintKind))
		}
	}
	// Read old badges from the newest anonymous fingerprint reports only.
	// Batch lookups under the same timeout and never rewrite history or TTLs.
	if len(pending) > 0 {
		heads, err := m.store.ListHeads(ctx, pending)
		if err != nil {
			return statuses
		}
		for key, raw := range heads {
			var r ModelCheckReport
			if json.Unmarshal([]byte(raw), &r) != nil || r.Kind != fingerprintKind || r.shared() != key || !r.At.After(time.Now().Add(-checkTTL)) {
				continue
			}
			pair := checkPair(r.GroupID, r.Model)
			if r.Status == statuses[pair] {
				r.projectFingerprint()
				statuses[pair] = r.Status
			}
		}
	}
	return statuses
}

func (s *ChannelMonitorV2Service) eligibleCheckGroup(ctx context.Context, user int64, target ModelCheckTarget) (*Group, error) {
	if !target.valid() || user <= 0 {
		return nil, errCheckScope
	}
	if s.probe == nil || s.probe.localProbeKeys() == nil || s.checks == nil || s.checks.store == nil {
		return nil, errCheckUnavailable
	}
	// Limit both history and generation to real, visible group/model pairs.
	f, err := s.ParseFilter("30d", nil, []string{target.Model}, []int64{target.GroupID})
	if err != nil {
		return nil, errCheckScope
	}
	f.RestrictGroups = true
	f.AllowedGroupIDs = []int64{target.GroupID}
	f.ModelView = true
	cards, err := s.GroupCards(ctx, f, false)
	if err != nil || cards == nil {
		return nil, errCheckUnavailable
	}
	found := false
	for _, row := range cards.ModelItems {
		if row.GroupID != nil && *row.GroupID == target.GroupID && row.Model == target.Model {
			found = true
			break
		}
	}
	for _, probe := range cards.ProbeHistoryByGroup[target.GroupID] {
		if probe.Model == target.Model {
			found = true
			break
		}
	}
	if !found {
		return nil, errCheckScope
	}
	group, err := s.probe.localProbeKeys().groupRepo.GetByID(ctx, target.GroupID)
	if err != nil || group == nil || !group.IsActive() || group.IsExclusive {
		return nil, errCheckScope
	}
	return group, nil
}

func (s *ChannelMonitorV2Service) CheckHistory(ctx context.Context, user int64, target ModelCheckTarget) (*ModelCheckHistory, error) {
	group, err := s.eligibleCheckGroup(ctx, user, target)
	if err != nil {
		return nil, err
	}
	cfg, err := s.CheckSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := &ModelCheckHistory{Keys: []CheckKeyOption{}, Mine: []ModelCheckReport{}, Shared: []ModelCheckReport{}, Cooldown: cfg.Cooldown}
	out.CanPrioritizeOutput = target.outputEffort(group.Platform, cfg.ReasoningEffort) != ""
	switch {
	case !cfg.permits(target.Kind):
		out.Reason = "disabled"
	case group.IsSubscriptionType():
		out.Reason = "subscription"
	case nonChatCheck.MatchString(target.Model):
		out.Reason = "modality"
	default:
		links, err := s.probe.localProbeKeys().UserGroupLinks(ctx, user)
		if err != nil {
			return nil, errCheckUnavailable
		}
		filter := APIKeyListFilters{GroupID: &target.GroupID, Status: StatusActive}
		if slices.ContainsFunc(links.Links, func(l GroupLink) bool { return l.LunaID == target.GroupID }) {
			filter.GroupID = nil
		}
		keys, _, err := s.probe.localProbeKeys().List(ctx, user, pagination.PaginationParams{Page: 1, PageSize: 100}, filter)
		if err != nil {
			return nil, errCheckUnavailable
		}
		for i := range keys {
			key := &keys[i]
			if key.UserID == user && key.IsActive() && !key.IsQuotaExhausted() && !key.IsExpired() && links.includes(key, target.GroupID, target.Model) {
				out.Keys = append(out.Keys, CheckKeyOption{key.ID, key.Name})
			}
		}
		out.Enabled = len(out.Keys) > 0
		if !out.Enabled {
			out.Reason = "key"
		}
	}
	out.Pending, err = s.checks.pending(ctx, user, target)
	if err != nil {
		return nil, err
	}
	for _, list := range []struct {
		key  string
		dest *[]ModelCheckReport
	}{{target.mine(user), &out.Mine}, {target.shared(), &out.Shared}} {
		records, err := s.checks.store.List(ctx, list.key, 0, 5)
		if err != nil {
			return nil, errCheckUnavailable
		}
		for _, raw := range records {
			var record storedCheckReport
			if json.Unmarshal([]byte(raw), &record) != nil || record.ModelCheckTarget != target || !record.At.After(time.Now().Add(-checkTTL)) {
				continue
			}
			if record.CanEnroll {
				record.CanEnroll = list.dest == &out.Mine && record.Capture != nil &&
					record.Capture.Version == cfg.behaviorVersion() && cfg.canAddProfile(record.Model)
			}
			record.projectFingerprint()
			*list.dest = append(*list.dest, record.ModelCheckReport)
		}
	}
	return out, nil
}

type checkPlan struct {
	config    ModelCheckSettings
	key       *APIKey
	group     *Group
	quote     ModelCheckQuote
	prompt    string
	challenge blindCheck
	requests  int
}

// No implicit downgrade or repeat request. The optional tier is chosen by
// the server, restricted to the affected models and bound to the quote.
func (t ModelCheckTarget) outputEffort(platform, configured string) string {
	if t.Kind != svgKind {
		return ""
	}
	tier := NormalizeMaxReasoningEffort(configured)
	switch {
	case (t.compactRider(platform) || platform == PlatformMiniMax && strings.EqualFold(t.Model, "minimax-m4")) && (tier == "max" || tier == "xhigh"):
		return "high"
	case platform == PlatformGemini && strings.EqualFold(t.Model, "gemini-4-hydrogen") && (tier == "max" || tier == "xhigh" || tier == "high"):
		return "medium"
	}
	return ""
}

func (p *checkPlan) version(input ModelCheckInput) string {
	// Confirmation binds price, settings, user key version and exact model/group.
	fields := []any{input.ModelCheckTarget, input.KeyID, p.key.Key, p.config, p.quote.Estimate}
	if input.Kind == fingerprintKind {
		fields = append(fields, p.config.behaviorVersion(), p.config.profileRaw)
	} else {
		fields = append(fields, p.prompt, p.quote.OutputTokens, input.PrioritizeOutput, p.quote.Effort)
	}
	data, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func (s *ChannelMonitorV2Service) planCheck(ctx context.Context, user int64, input ModelCheckInput) (*checkPlan, error) {
	cfg, err := s.CheckSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.permits(input.Kind) || input.KeyID <= 0 || nonChatCheck.MatchString(input.Model) {
		return nil, errCheckPrice
	}
	group, err := s.eligibleCheckGroup(ctx, user, input.ModelCheckTarget)
	if err != nil {
		return nil, err
	}
	if group.IsSubscriptionType() {
		return nil, errCheckScope
	}
	keys := s.probe.localProbeKeys()
	key, err := keys.GetByID(ctx, input.KeyID)
	if err != nil || key == nil || key.UserID != user || key.User == nil || !key.User.IsActive() || !key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() {
		return nil, errCheckKey
	}
	links, err := keys.KeyGroupLinks(ctx, key)
	if err != nil {
		return nil, errCheckKey
	}
	routes, err := keys.GroupRoutePlan(ctx, key, links)
	if err != nil || !slices.ContainsFunc(routes.For(input.Model, false, false), func(g *Group) bool { return g.ID == group.ID && !g.IsSubscriptionType() }) {
		return nil, errCheckKey
	}
	rates, err := keys.GetUserGroupRates(ctx, user)
	if err != nil {
		return nil, errCheckUnavailable
	}
	rate := group.RateMultiplier
	if v, ok := rates[group.ID]; ok {
		rate = v
	}
	plan := &checkPlan{key: key, group: group, config: cfg, requests: 1}
	if input.Kind == svgKind {
		plan.prompt = input.animationPrompt(group.Platform, cfg)
		plan.quote.OutputTokens = cfg.SVGTokens
	} else {
		plan.prompt, plan.challenge, plan.quote.OutputTokens = makeFingerprintPrompt(cfg)
		// A6 performs three valid fingerprint answers for the standard tier. The
		// quote therefore covers the same three bounded calls.
		plan.requests = 3
		plan.quote.OutputTokens *= plan.requests
	}
	// Conservative input allowance. A quote is an estimate, never a second debit.
	plan.quote.InputTokens = (64 + ((len(plan.prompt)+127)/128)*128) * plan.requests
	plan.quote.Balance = key.User.Balance
	plan.quote.Requests = plan.requests
	plan.quote.Effort = NormalizeMaxReasoningEffort(cfg.ReasoningEffort)
	if input.PrioritizeOutput {
		plan.quote.Effort = input.outputEffort(group.Platform, cfg.ReasoningEffort)
		if plan.quote.Effort == "" {
			return nil, errCheckChanged
		}
	}
	resolver := s.checks.prices
	if resolver == nil || resolver.billingService == nil {
		return nil, errCheckUnavailable
	}
	now := time.Now()
	resolved := resolver.Resolve(ctx, PricingInput{Group: group, GroupID: &group.ID, Model: input.Model, PricingAt: now})
	if resolved == nil || (resolved.Mode != "" && resolved.Mode != BillingModeToken && resolved.Mode != BillingModePerRequest) {
		return nil, errCheckPrice
	}
	if resolved.Mode != BillingModePerRequest {
		billed, loadErr := keys.applyMembership(ctx, key)
		if loadErr != nil {
			return nil, errCheckUnavailable
		}
		rate = billed.membership.rate(group, rate)
	}
	cost, err := resolver.billingService.CalculateCostUnified(CostInput{Ctx: ctx, Group: group, GroupID: &group.ID, Model: input.Model, PricingAt: now, RateMultiplier: rate, RequestCount: plan.requests, Resolver: resolver, Resolved: resolved, Tokens: UsageTokens{InputTokens: plan.quote.InputTokens, OutputTokens: plan.quote.OutputTokens}})
	if err != nil || cost == nil || cost.ActualCost <= 0 || math.IsNaN(cost.ActualCost) || math.IsInf(cost.ActualCost, 0) {
		return nil, errCheckPrice
	}
	plan.quote.Estimate = cost.ActualCost
	if plan.quote.Balance < cost.ActualCost {
		return nil, infraerrors.BadRequest("CHECK_BALANCE", "当前余额不足以覆盖预估费用，请先充值。")
	}
	if key.Quota > 0 && key.Quota-key.QuotaUsed < cost.ActualCost {
		return nil, errCheckKey
	}
	return plan, nil
}

func checkTicket(user int64, id string) string {
	return fmt.Sprintf("%sticket:%d:%s", checkPrefix, user, id)
}
func (s *ChannelMonitorV2Service) CheckQuote(ctx context.Context, user int64, input ModelCheckInput) (*ModelCheckQuote, error) {
	p, err := s.planCheck(ctx, user, input)
	if err != nil {
		return nil, err
	}
	p.quote.ID = uuid.NewString()
	p.quote.ExpiresAt = time.Now().Add(2 * time.Minute)
	if err = s.checks.store.Put(ctx, checkTicket(user, p.quote.ID), p.version(input), 2*time.Minute); err != nil {
		return nil, errCheckUnavailable
	}
	return &p.quote, nil
}

// The store performs this check atomically so duplicate confirmations cannot
// consume the same quote or bypass the per-user cooldown.
func (m *modelChecks) claim(ctx context.Context, user int64, id, version string, cooldown int, target ModelCheckTarget, activeData string) error {
	n, err := m.store.Claim(ctx, checkTicket(user, id), fmt.Sprintf("%scooldown:%d", checkPrefix, user), version, cooldown, target.active(user), activeData, target.leaseTTL())
	if err != nil {
		return errCheckUnavailable
	}
	if n < 0 {
		return infraerrors.New(429, "CHECK_COOLDOWN", "检测过于频繁，请等待冷却结束。")
	}
	if n != 1 {
		return errCheckChanged
	}
	return nil
}

func modelCheckRequest(p *checkPlan, input ModelCheckInput) ([]byte, string) {
	stream := input.Kind == svgKind
	perRequestTokens := p.quote.OutputTokens
	if p.requests > 1 {
		perRequestTokens /= p.requests
	}
	effort := p.quote.Effort
	if effort == "" {
		effort = NormalizeMaxReasoningEffort(p.config.ReasoningEffort)
	}
	if effort == "" {
		effort = "max"
	}
	if p.group != nil && (p.group.Platform == PlatformOpenAI || p.group.Platform == PlatformComposite) {
		body, _ := json.Marshal(map[string]any{
			"model": input.Model, "input": p.prompt, "max_output_tokens": perRequestTokens, "stream": stream,
			"reasoning": map[string]string{"effort": effort},
		})
		return body, "/v1/responses"
	}
	if p.group != nil && p.group.Platform == PlatformAnthropic {
		body, _ := json.Marshal(map[string]any{
			"model": input.Model, "max_tokens": perRequestTokens, "stream": stream,
			"messages":         []map[string]string{{"role": "user", "content": p.prompt}},
			"reasoning_effort": effort,
		})
		return body, "/v1/messages"
	}
	body, _ := json.Marshal(map[string]any{
		"model": input.Model, "max_tokens": perRequestTokens, "stream": stream,
		"reasoning_effort": effort,
		"messages":         []map[string]string{{"role": "user", "content": p.prompt}},
	})
	return body, "/v1/chat/completions"
}

func (m *modelChecks) save(ctx context.Context, user int64, r ModelCheckReport) error {
	var err error
	sharedKey, sharedData, latestKey := "", []byte(nil), ""
	// Only newly completed reports are published. Never promote historical
	// private artwork, request references, receipts or a user's job ID.
	shared := ModelCheckReport{ModelCheckTarget: r.ModelCheckTarget, Status: r.Status, At: r.At, Duration: r.Duration, Valid: r.Valid}
	switch {
	case r.Kind == fingerprintKind && r.Valid > 0 && (r.Status == "matched" || r.Status == consistencyPassed || r.Status == corePassed || r.Status == samplePassed || r.Status == "limited" || r.Status == "different"):
		shared.Evidence, shared.Attempts, shared.Candidates = r.Evidence, r.Attempts, r.Candidates
		shared.Identity = r.Identity
		shared.Behavior = r.Behavior
		for _, sample := range r.Samples {
			shared.Samples = append(shared.Samples, CheckSample{Valid: sample.Valid, Echo: sample.Echo, Family: sample.Family, Blind: sample.Blind, Format: sample.Format, Protocol: sample.Protocol})
		}
		sharedKey = r.shared()
		latestKey = checkPrefix + "latest:" + checkPair(r.GroupID, r.Model)
	case r.Kind == svgKind && r.Status == "ready" && r.Valid == 1:
		if art := publicAnimation(r.SVG); art != "" {
			shared.SVG = art
			sharedKey = r.shared()
		}
	}
	if sharedKey != "" {
		shared.ID = uuid.NewString()
		sharedData, err = json.Marshal(shared)
		if err != nil {
			return err
		}
	}
	privateData, err := json.Marshal(storedCheckReport{ModelCheckReport: r, Capture: r.capture, SharedID: shared.ID})
	if err != nil {
		return err
	}
	return m.store.SaveReport(ctx, r.mine(user), privateData, sharedKey, sharedData, latestKey, r.Status, checkTTL, r.active(user), r.runningData)
}
