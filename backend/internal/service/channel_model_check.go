package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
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
	GetMany(context.Context, []string) (map[string]string, error)
	List(context.Context, string, int64, int64) ([]string, error)
	Put(context.Context, string, string, time.Duration) error
	Claim(context.Context, string, string, string, int) (int, error)
	SaveReport(context.Context, string, []byte, string, []byte, string, string, time.Duration) error
}

type modelChecks struct {
	store    ModelCheckStore
	settings *SettingService
	prices   *ModelPricingResolver
}

type ModelCheckSettings struct {
	Enabled            bool   `json:"enabled"`
	FingerprintEnabled bool   `json:"fingerprint_enabled"`
	SVGEnabled         bool   `json:"svg_enabled"`
	FingerprintPrompt  string `json:"fingerprint_prompt"`
	SVGPrompt          string `json:"svg_prompt"`
	FingerprintTokens  int    `json:"fingerprint_tokens"`
	SVGTokens          int    `json:"svg_tokens"`
	Cooldown           int    `json:"cooldown"`
	ReasoningEffort    string `json:"reasoning_effort"`
}

func DefaultModelCheckSettings() ModelCheckSettings {
	return ModelCheckSettings{
		Enabled: true, FingerprintEnabled: true, SVGEnabled: true, Cooldown: 20, FingerprintTokens: 2048, SVGTokens: 16384,
		ReasoningEffort:   "max",
		FingerprintPrompt: "Perform a model fingerprint check. Reply with one JSON object only. Do not call tools, add explanations, or change the requested fields.",
		SVGPrompt:         "Generate an SVG of a pelican riding a bicycle. Reply with the SVG code only."}
}
func (cfg ModelCheckSettings) valid() bool {
	effort := NormalizeMaxReasoningEffort(cfg.ReasoningEffort)
	return cfg.Cooldown >= 5 && cfg.Cooldown <= 3600 && cfg.FingerprintTokens >= 128 && cfg.FingerprintTokens <= 2048 && cfg.SVGTokens >= 1024 && cfg.SVGTokens <= 16384 && strings.TrimSpace(cfg.FingerprintPrompt) != "" && strings.TrimSpace(cfg.SVGPrompt) != "" && len([]rune(cfg.FingerprintPrompt)) <= 1500 && len([]rune(cfg.SVGPrompt)) <= 3000 && effort != ""
}
func (cfg ModelCheckSettings) permits(kind string) bool {
	return cfg.Enabled && ((kind == fingerprintKind && cfg.FingerprintEnabled) || (kind == svgKind && cfg.SVGEnabled))
}

func (s *ChannelMonitorV2Service) CheckSettings(ctx context.Context) (ModelCheckSettings, error) {
	cfg := DefaultModelCheckSettings()
	if s.checks == nil || s.checks.settings == nil {
		return cfg, errCheckUnavailable
	}
	m, err := s.checks.settings.settingRepo.GetMultiple(ctx, []string{modelCheckSetting})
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
	if !cfg.valid() {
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
	ID string `json:"id"`
	ModelCheckTarget
	Status   string          `json:"status"`
	At       time.Time       `json:"at"`
	Duration int64           `json:"duration_ms"`
	Evidence []CheckEvidence `json:"evidence,omitempty"`
	SVG      string          `json:"svg,omitempty"`
	KeyID    int64           `json:"-"`
	Attempts int             `json:"attempts,omitempty"`
}
type CheckKeyOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type ModelCheckHistory struct {
	Keys     []CheckKeyOption   `json:"keys"`
	Mine     []ModelCheckReport `json:"mine"`
	Shared   []ModelCheckReport `json:"shared"`
	Enabled  bool               `json:"enabled"`
	Reason   string             `json:"reason,omitempty"`
	Cooldown int                `json:"cooldown"`
}
type ModelCheckQuote struct {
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
func (t ModelCheckTarget) shared() string { return checkPrefix + "summary:" + t.suffix() }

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
	for key, text := range values {
		statuses[strings.TrimPrefix(key, checkPrefix+"latest:")] = text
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
	switch {
	case !cfg.permits(target.Kind):
		out.Reason = "disabled"
	case group.IsSubscriptionType():
		out.Reason = "subscription"
	case nonChatCheck.MatchString(target.Model):
		out.Reason = "modality"
	default:
		keys, _, err := s.probe.localProbeKeys().List(ctx, user, pagination.PaginationParams{Page: 1, PageSize: 100}, APIKeyListFilters{GroupID: &target.GroupID, Status: StatusActive})
		if err != nil {
			return nil, errCheckUnavailable
		}
		for i := range keys {
			key := &keys[i]
			if key.UserID == user && key.IsActive() && !key.IsQuotaExhausted() && !key.IsExpired() && slices.Contains(key.OrderedGroupIDs(), target.GroupID) {
				out.Keys = append(out.Keys, CheckKeyOption{key.ID, key.Name})
			}
		}
		out.Enabled = len(out.Keys) > 0
		if !out.Enabled {
			out.Reason = "key"
		}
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
			var report ModelCheckReport
			if json.Unmarshal([]byte(raw), &report) == nil && report.ModelCheckTarget == target && report.At.After(time.Now().Add(-checkTTL)) {
				*list.dest = append(*list.dest, report)
			}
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

func (p *checkPlan) version(input ModelCheckInput) string {
	// Confirmation binds price, settings, user key version and exact model/group.
	data, _ := json.Marshal([]any{input.ModelCheckTarget, input.KeyID, p.key.Key, p.config, p.quote.Estimate})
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
	if err != nil || key == nil || key.UserID != user || key.User == nil || !key.User.IsActive() || !key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() || !slices.Contains(key.OrderedGroupIDs(), group.ID) {
		return nil, errCheckKey
	}
	allowed, err := keys.OrderedRouteGroups(ctx, key)
	if err != nil || !slices.ContainsFunc(allowed, func(g *Group) bool { return g.ID == group.ID && !g.IsSubscriptionType() }) {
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
	plan.prompt, plan.challenge, plan.quote.OutputTokens = makeCheckPrompt(input.Kind, cfg)
	if input.Kind == fingerprintKind {
		// A6 performs three valid fingerprint answers for the standard tier. The
		// quote therefore covers the same three bounded calls.
		plan.requests = 3
		plan.quote.OutputTokens *= plan.requests
	}
	// Conservative input allowance. A quote is an estimate, never a second debit.
	plan.quote.InputTokens = (64 + ((len(plan.prompt)+127)/128)*128) * plan.requests
	plan.quote.Balance = key.User.Balance
	resolver := s.checks.prices
	if resolver == nil || resolver.billingService == nil {
		return nil, errCheckUnavailable
	}
	now := time.Now()
	resolved := resolver.Resolve(ctx, PricingInput{Group: group, GroupID: &group.ID, Model: input.Model, PricingAt: now})
	if resolved == nil || (resolved.Mode != "" && resolved.Mode != BillingModeToken && resolved.Mode != BillingModePerRequest) {
		return nil, errCheckPrice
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
func (m *modelChecks) claim(ctx context.Context, user int64, id, version string, cooldown int) error {
	n, err := m.store.Claim(ctx, checkTicket(user, id), fmt.Sprintf("%scooldown:%d", checkPrefix, user), version, cooldown)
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

func (s *ChannelMonitorV2Service) RunModelCheck(ctx context.Context, user int64, ip string, input ModelCheckInput) (*ModelCheckReport, error) {
	if _, err := uuid.Parse(input.QuoteID); err != nil || !input.Confirm {
		return nil, errCheckChanged
	}
	p, err := s.planCheck(ctx, user, input)
	if err != nil {
		return nil, err
	}
	if err = s.checks.claim(ctx, user, input.QuoteID, p.version(input), p.config.Cooldown); err != nil {
		return nil, err
	}
	// The gateway is the sole billing authority. The three fingerprint calls are
	// the bounded A6-style flow. SVG gets the longer five-minute window because
	// animation generation is materially slower than text checks.
	timeout := 155 * time.Second
	if input.Kind == svgKind {
		timeout = 5 * time.Minute
	}
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	started := time.Now()
	report := &ModelCheckReport{ID: uuid.NewString(), ModelCheckTarget: input.ModelCheckTarget, Status: "failed", KeyID: input.KeyID, Attempts: p.requests}
	var evidence [][]CheckEvidence
	for attempt := 0; attempt < p.requests; attempt++ {
		body, path := modelCheckRequest(p, input)
		req, requestErr := http.NewRequestWithContext(run, http.MethodPost, "http://localhost"+path, bytes.NewReader(body))
		if requestErr != nil {
			return nil, errCheckUnavailable
		}
		res, requestErr := s.probe.localProbeRequest(req, input.KeyID, input.GroupID, &paidProbe{user, p.key.Key, ip})
		if requestErr != nil || res == nil {
			continue
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			attemptReport := &ModelCheckReport{ModelCheckTarget: input.ModelCheckTarget, Status: "failed"}
			attemptReport.evaluate(res.Body, p.challenge)
			_ = res.Body.Close()
			if len(attemptReport.Evidence) > 0 {
				evidence = append(evidence, attemptReport.Evidence)
			}
			if attemptReport.SVG != "" && report.SVG == "" {
				report.SVG = attemptReport.SVG
			}
		} else {
			_ = res.Body.Close()
		}
	}
	if input.Kind == svgKind {
		if report.SVG != "" {
			report.Status = "ready"
		} else {
			report.Status = "incomplete"
		}
	} else {
		report.Evidence = mergeCheckEvidence(evidence)
		valid := len(evidence)
		allPass := len(report.Evidence) == 5
		for _, item := range report.Evidence {
			if item.Verdict != "pass" {
				allPass = false
				break
			}
		}
		switch {
		case valid < p.requests || len(report.Evidence) != 5:
			report.Status = "limited"
		case allPass:
			report.Status = "matched"
		default:
			report.Status = "different"
		}
	}
	report.At = time.Now().UTC()
	report.Duration = time.Since(started).Milliseconds()
	save, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer done()
	reportSaved := s.checks.save(save, user, *report)
	if reportSaved != nil {
		report.ID = ""
	}
	return report, nil
}

func modelCheckRequest(p *checkPlan, input ModelCheckInput) ([]byte, string) {
	perRequestTokens := p.quote.OutputTokens
	if p.requests > 1 {
		perRequestTokens /= p.requests
	}
	effort := NormalizeMaxReasoningEffort(p.config.ReasoningEffort)
	if effort == "" {
		effort = "max"
	}
	if p.group != nil && (p.group.Platform == PlatformOpenAI || p.group.Platform == PlatformComposite) {
		body, _ := json.Marshal(map[string]any{
			"model": input.Model, "input": p.prompt, "max_output_tokens": perRequestTokens, "stream": false,
			"reasoning": map[string]string{"effort": effort},
		})
		return body, "/v1/responses"
	}
	if p.group != nil && p.group.Platform == PlatformAnthropic {
		body, _ := json.Marshal(map[string]any{
			"model": input.Model, "max_tokens": perRequestTokens,
			"messages":         []map[string]string{{"role": "user", "content": p.prompt}},
			"reasoning_effort": effort,
		})
		return body, "/v1/messages"
	}
	body, _ := json.Marshal(map[string]any{
		"model": input.Model, "max_tokens": perRequestTokens, "stream": false,
		"reasoning_effort": effort,
		"messages":         []map[string]string{{"role": "user", "content": p.prompt}},
	})
	return body, "/v1/chat/completions"
}

func mergeCheckEvidence(attempts [][]CheckEvidence) []CheckEvidence {
	if len(attempts) == 0 {
		return nil
	}
	counts := make([]map[string]int, 5)
	dimensions := make([]string, 5)
	for i := range counts {
		counts[i] = map[string]int{}
	}
	for _, evidence := range attempts {
		for i, item := range evidence {
			if i >= len(counts) {
				break
			}
			if dimensions[i] == "" {
				dimensions[i] = item.Dimension
			}
			counts[i][item.Verdict]++
		}
	}
	result := make([]CheckEvidence, 0, 5)
	for i, values := range counts {
		if dimensions[i] == "" {
			continue
		}
		verdict := "unknown"
		best := 0
		for _, candidate := range []string{"pass", "miss", "unknown"} {
			if values[candidate] > best {
				best = values[candidate]
				verdict = candidate
			}
		}
		result = append(result, CheckEvidence{Dimension: dimensions[i], Verdict: verdict})
	}
	return result
}

func (m *modelChecks) save(ctx context.Context, user int64, r ModelCheckReport) error {
	privateData, err := json.Marshal(r)
	if err != nil {
		return err
	}
	sharedKey, sharedData, latestKey := "", []byte(nil), ""
	if r.Kind == fingerprintKind && r.Status != "failed" && r.Status != "incomplete" {
		shared := r
		// Never share an SVG, raw reply, prompt, API key, account or user identifier.
		shared.ID = uuid.NewString()
		shared.SVG = ""
		sharedData, err = json.Marshal(shared)
		if err != nil {
			return err
		}
		sharedKey = r.shared()
		latestKey = checkPrefix + "latest:" + checkPair(r.GroupID, r.Model)
	}
	return m.store.SaveReport(ctx, r.mine(user), privateData, sharedKey, sharedData, latestKey, r.Status, checkTTL)
}
