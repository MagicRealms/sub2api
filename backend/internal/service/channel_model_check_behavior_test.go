//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestModelCheckBehaviorShufflingAndGrading(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	var sizes []int
	for range 8 {
		prompt, c, _ := makeFingerprintPrompt(cfg)
		sizes = append(sizes, len(prompt))
		var answer strings.Builder
		for i, order := range c.ordering {
			for j, index := range order {
				if index == 0 {
					require.Contains(t, prompt, fmt.Sprintf("%c=%s", 'A'+j, behaviorItems[i].options[0]))
					_ = answer.WriteByte(byte('A' + j))
				}
			}
		}
		require.Equal(t, strings.Repeat("A", behaviorSize), c.ordering.decode(answer.String()))
		for _, bad := range []string{"", "AB", "AAAAAAAAAAAX", "AAAAAAAAAAA ", "ABCDABCDABCDA"} {
			require.Empty(t, c.ordering.decode(bad))
		}
		for _, picks := range []string{answer.String(), "ABC"} {
			raw := fmt.Sprintf(`{"tag":%q,"calc":%q,"reverse":%q,"phrase":%q,"picks":%q}`, c.tag, c.number, c.order, c.phrase, picks)
			var sample CheckSample
			sample.grade(raw, c)
			require.True(t, sample.Valid)
			require.Equal(t, picks == answer.String(), sample.Format)
			require.Equal(t, picks == answer.String(), sample.picks != "")
		}
		require.Equal(t, sizes[0], len(prompt))
	}
}

func threePicks(ch string) behaviorPattern {
	a := strings.Repeat(ch, behaviorSize)
	return behaviorPattern{a, a, a}
}
func behaviorTrial(cfg ModelCheckSettings, p behaviorPattern, admin bool) ModelCheckReport {
	r := ModelCheckReport{ID: uuid.NewString(), At: time.Now(), ModelCheckTarget: ModelCheckTarget{GroupID: 1, Model: "gpt-sample", Kind: fingerprintKind}, Valid: 3, Attempts: 3}
	for _, answers := range p {
		r.Samples = append(r.Samples, CheckSample{Valid: true, Echo: r.Model, Family: "gpt", Protocol: "Responses", Format: true, picks: answers, Blind: []string{"pass", "pass", "pass", "pass"}})
	}
	r.summarize(cfg.References, admin)
	r.assessBehavior(cfg, admin)
	return r
}
func TestModelCheckBehaviorRanking(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	a, b, c, d := threePicks("A"), threePicks("B"), threePicks("C"), threePicks("D")
	add := func(model string, p behaviorPattern) {
		cfg.profiles = append(cfg.profiles, behaviorProfile{Model: model, ID: uuid.NewString(), behaviorCapture: behaviorCapture{Version: cfg.behaviorVersion(), Pattern: p}})
	}
	mixed := a
	mixed[0] = strings.Repeat("B", 4) + a[0][4:]
	require.Equal(t, 28, mixed.stability())
	require.Equal(t, 32, a.overlap(mixed))
	require.Equal(t, 36, mixed.overlap(behaviorPattern{mixed[2], mixed[0], mixed[1]}))
	require.Equal(t, 0, a.overlap(b))
	require.Equal(t, "behaviorIncomplete", behaviorTrial(cfg, behaviorPattern{a[0], "", a[2]}, true).Behavior.Status)
	add("gpt-sample", a)
	r := behaviorTrial(cfg, a, true)
	require.Equal(t, "limited", r.Status)
	require.Equal(t, "behaviorSingle", r.Behavior.Status)
	require.False(t, r.CanEnroll)
	add("gemini-test", a)
	add("claude-test", b)
	add("qwen-test", c)
	r = behaviorTrial(cfg, a, false)
	require.Equal(t, "behaviorSingle", r.Behavior.Status)
	require.Len(t, r.Behavior.Candidates, 1)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	add("gpt-alternate", b)
	add("gpt-third", c)
	add("gpt-fourth", d)
	r = behaviorTrial(cfg, a, false)
	require.Equal(t, "matched", r.Status)
	require.Equal(t, "behaviorClosest", r.Behavior.Status)
	require.Equal(t, 12, r.Behavior.Unanimous)
	require.Len(t, r.Behavior.Candidates, 3)
	require.Equal(t, "gpt-sample", r.Behavior.Candidates[0].Model)
	require.Equal(t, "pass", r.Evidence[0].Verdict)
	r = behaviorTrial(cfg, b, false)
	require.Equal(t, "gpt-alternate", r.Behavior.Candidates[0].Model)
	require.Equal(t, "limited", r.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, "behaviorWeak", behaviorTrial(cfg, mixed, false).Behavior.Status)
	require.Equal(t, "behaviorUnstable", behaviorTrial(cfg, behaviorPattern{a[0], b[1], c[2]}, true).Behavior.Status)
	add("gpt-second", a)
	r = behaviorTrial(cfg, a, false)
	require.Equal(t, "behaviorTie", r.Behavior.Status)
	require.Equal(t, "limited", r.Status)
	cfg.FingerprintPrompt += " new"
	require.Equal(t, "behaviorCollected", behaviorTrial(cfg, a, true).Behavior.Status)
	require.False(t, cfg.BehaviorProfiles()[0].Active)
}

func TestModelCheckBehaviorEnrollmentAndPrivacy(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	p := threePicks("A")
	user := behaviorTrial(cfg, p, false)
	require.Nil(t, user.capture)
	require.False(t, user.CanEnroll)
	r := behaviorTrial(cfg, p, true)
	require.True(t, r.CanEnroll)
	require.NotNil(t, r.capture)
	m, _ := checkTestStore(t)
	ctx := context.Background()
	require.NoError(t, m.save(ctx, 9, r))
	records, err := m.store.List(ctx, r.mine(9), 0, 5)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Contains(t, records[0], "private_capture")
	pub, err := m.store.List(ctx, r.shared(), 0, 5)
	require.NoError(t, err)
	require.Len(t, pub, 1)
	require.Contains(t, pub[0], "behaviorCollected")
	require.NotContains(t, pub[0], "private_capture")
	require.NotContains(t, pub[0], p[0])
	require.NotContains(t, pub[0], "can_enroll")
	var job ModelCheckReport
	require.NoError(t, json.Unmarshal([]byte(records[0]), &job))
	masked, err := json.Marshal(job)
	require.NoError(t, err)
	require.NotContains(t, string(masked), p[0])
	in := BehaviorProfileInput{ModelCheckTarget: r.ModelCheckTarget, JobID: r.ID, Confirm: true}
	require.False(t, cfg.addProfile(pub, in))
	other := in
	other.GroupID++
	require.False(t, cfg.addProfile(records, other))
	changed := cfg
	changed.FingerprintTokens++
	require.False(t, changed.addProfile(records, in))
	require.True(t, cfg.addProfile(records, in))
	require.False(t, cfg.addProfile(records, in))
	data, err := json.Marshal(cfg.profiles)
	require.NoError(t, err)
	restored := DefaultModelCheckSettings()
	require.NoError(t, restored.loadProfiles(string(data)))
	require.True(t, restored.BehaviorProfiles()[0].Active)
	require.Error(t, restored.loadProfiles(strings.Replace(string(data), p[0], "x", 1)))
	r.At = time.Now().Add(-8 * 24 * time.Hour)
	cfg = DefaultModelCheckSettings()
	require.NoError(t, m.save(ctx, 9, r))
	expired, err := m.store.List(ctx, r.mine(9), 0, 0)
	require.NoError(t, err)
	require.False(t, cfg.addProfile(expired, in))
}

func TestModelCheckConsistency(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	p := threePicks("A")
	p[2] = "AAAAAAAAABBB"
	makeReport := func() ModelCheckReport {
		r := behaviorTrial(cfg, p, true)
		r.Identity.ShapeAgreement = 3
		return r
	}
	r := makeReport()
	require.Equal(t, 9, r.Behavior.Unanimous)
	require.Equal(t, 30, r.Behavior.Pairs)
	require.Equal(t, 36, r.Behavior.Total)
	r.assessConsistency()
	require.Equal(t, consistencyPassed, r.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, "missingFingerprint", r.Identity.Reason)
	require.Empty(t, r.Candidates)
	require.Empty(t, r.Behavior.Candidates)
	for name, change := range map[string]func(*ModelCheckReport){
		"echo only":             func(r *ModelCheckReport) { r.Behavior = nil },
		"missing samples":       func(r *ModelCheckReport) { r.Samples = r.Samples[:2] },
		"conflict":              func(r *ModelCheckReport) { r.Status = "different" },
		"other model":           func(r *ModelCheckReport) { r.Samples[0].Echo = "gpt-other" },
		"family":                func(r *ModelCheckReport) { r.Samples[2].Family = "claude" },
		"blind":                 func(r *ModelCheckReport) { r.Samples[1].Blind[0] = "miss" },
		"feature":               func(r *ModelCheckReport) { r.Evidence[4].Verdict = "unknown" },
		"shape":                 func(r *ModelCheckReport) { r.Identity.ShapeAgreement = 2 },
		"partial":               func(r *ModelCheckReport) { r.Identity.NativeSamples = 1 },
		"unstable":              func(r *ModelCheckReport) { r.Behavior.Pairs = 22; r.Behavior.Unanimous = 6 },
		"incoherent counts":     func(r *ModelCheckReport) { r.Behavior.Pairs = 31 },
		"inconclusive baseline": func(r *ModelCheckReport) { r.Behavior.Status = "behaviorTie" },
		"weak single": func(r *ModelCheckReport) {
			r.Behavior.Status = "behaviorSingle"
			r.Behavior.Candidates = []BehaviorCandidate{{Model: r.Model, Hits: 22, Stability: 30}}
		},
		"other single": func(r *ModelCheckReport) {
			r.Behavior.Status = "behaviorSingle"
			r.Behavior.Candidates = []BehaviorCandidate{{Model: "gpt-other", Hits: 36, Stability: 36}}
		},
		"native conflict": func(r *ModelCheckReport) { r.Candidates = []CheckCandidate{{Model: "gpt-other", Hits: 2}} },
	} {
		t.Run(name, func(t *testing.T) {
			r := makeReport()
			change(&r)
			prior := r.Status
			r.assessConsistency()
			require.Equal(t, prior, r.Status)
		})
	}
	r = makeReport()
	r.Behavior.Pairs, r.Behavior.Unanimous = 24, 6
	r.assessConsistency()
	require.Equal(t, consistencyPassed, r.Status)
	r = makeReport()
	r.Behavior.Status = "behaviorSingle"
	r.Behavior.Candidates = []BehaviorCandidate{{Model: r.Model, Hits: 31, Stability: 30}}
	r.assessConsistency()
	require.Equal(t, consistencyPassed, r.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
}

func TestModelCheckConsistencyHistory(t *testing.T) {
	m, mr := checkTestStore(t)
	ctx := context.Background()
	svc := &ChannelMonitorV2Service{checks: m}
	r := behaviorTrial(DefaultModelCheckSettings(), threePicks("A"), true)
	r.Identity.ShapeAgreement = 3
	group := r.GroupID
	cards := &ChannelMonitorV2GroupCards{ModelItems: []ChannelMonitorV2GroupCard{{ChannelMonitorV2MatrixRow: ChannelMonitorV2MatrixRow{GroupID: &group, Model: r.Model}}}}
	pair := checkPair(group, r.Model)
	// Simulate a legacy result. Reading the badge or job must not rewrite it.
	require.Equal(t, "limited", r.Status)
	require.NoError(t, m.save(ctx, 9, r))
	before, err := m.store.List(ctx, r.shared(), 0, 0)
	require.NoError(t, err)
	mr.FastForward(time.Hour)
	ttl := mr.TTL(r.shared())
	require.Equal(t, consistencyPassed, m.statuses(ctx, cards)[pair])
	got, err := svc.CheckJob(ctx, 9, r.ModelCheckTarget, r.ID)
	require.NoError(t, err)
	require.Equal(t, consistencyPassed, got.Status)
	require.Equal(t, "unknown", got.Evidence[0].Verdict)
	after, err := m.store.List(ctx, r.shared(), 0, 0)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Equal(t, ttl, mr.TTL(r.shared()))
	// The latest, even if insufficient, must win over an earlier passing run.
	old := r
	old.Behavior = nil
	require.NoError(t, m.save(ctx, 9, old))
	require.Equal(t, "limited", m.statuses(ctx, cards)[pair])
	r.assessConsistency()
	require.NoError(t, m.save(ctx, 9, r))
	require.Equal(t, consistencyPassed, m.statuses(ctx, cards)[pair])
	public, err := m.store.List(ctx, r.shared(), 0, 0)
	require.NoError(t, err)
	require.Contains(t, public[0], consistencyPassed)
	require.NotContains(t, public[0], "private_capture")
	require.NotContains(t, public[0], r.ID)
	mr.FastForward(checkTTL + time.Minute)
	require.Empty(t, m.statuses(ctx, cards))
}

func TestModelCheckFamilyScope(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	profile := func(model string, p behaviorPattern) behaviorProfile {
		return behaviorProfile{Model: model, behaviorCapture: behaviorCapture{Version: cfg.behaviorVersion(), Pattern: p}}
	}
	stable := behaviorPattern{"AAAAAAAAAAAA", "AAAAAAAAAAAB", "AAAAAAAABBBC"}
	unstable := behaviorPattern{"AAAAAAAAAAAA", "AAAAAAAAAAAB", "AAAAAABBBBBC"}
	require.Equal(t, 27, stable.stability())
	require.Equal(t, 23, unstable.stability())
	const target = "deepseek-v4.1-flash-1214"
	trial := func(name string, p behaviorPattern, native string) ModelCheckReport {
		r := ModelCheckReport{ModelCheckTarget: ModelCheckTarget{GroupID: 48, Model: name, Kind: fingerprintKind}, Valid: 3, Attempts: 3, At: time.Now(), ID: uuid.NewString()}
		for _, picks := range p {
			r.Samples = append(r.Samples, CheckSample{Valid: true, Format: true, Echo: name, Family: checkFamily(name), Protocol: "Chat", Blind: []string{"pass", "pass", "pass", "pass"}, shape: "json", picks: picks, signature: native})
		}
		r.summarize(cfg.References, false)
		r.assessBehavior(cfg, false)
		return r
	}
	cfg.profiles = []behaviorProfile{profile("gpt-6.3-astra", stable), profile("deepseek-v4-pro", stable)}
	for model, family := range map[string]string{
		target: "deepseek", "DeepSeek-V4-Pro-2026": "deepseek", "gpt-6-luna": "gpt", "claude-opus-5-5": "claude",
		"gemini-4-neon": "gemini", "kimi-k3.2-flash": "kimi", "glm-5": "glm", "minimax-M2": "minimax", "mimo-v2": "mimo",
		"qwen3.5": "qwen", "grok-4": "grok", "moonshot-v1-8k": "kimi", "chatglm-pro": "glm", "google/gemini-pro": "gemini",
		"mistral-large": "mistral", "llama-4": "llama", "hunyuan-pro": "hunyuan", "doubao-pro": "doubao",
	} {
		t.Run(model, func(t *testing.T) {
			r := trial(model, stable, "")
			require.Equal(t, family, r.Behavior.Family)
			require.Empty(t, r.Behavior.Candidates)
			require.False(t, r.Behavior.HasReference)
			require.Equal(t, consistencyPassed, r.Status)
			require.Equal(t, "unknown", r.Evidence[0].Verdict)
		})
	}
	require.Equal(t, "limited", trial("unknown-brand", stable, "").Status)
	low := trial(target, unstable, "")
	require.Equal(t, corePassed, low.Status)
	require.Equal(t, "behaviorUnstable", low.Behavior.Status)
	require.Empty(t, low.Behavior.Candidates)
	low.Status = "limited"
	low.Samples[0].Blind[0] = "miss"
	low.assessConsistency()
	require.Equal(t, "limited", low.Status)
	cfg.profiles = append(cfg.profiles, profile(target, stable))
	r := trial(target, stable, "")
	require.Equal(t, "behaviorTie", r.Behavior.Status)
	require.True(t, r.Behavior.HasReference)
	require.Len(t, r.Behavior.Candidates, 2)
	for _, c := range r.Behavior.Candidates {
		require.Equal(t, "deepseek", c.Family)
	}
	cfg.profiles[1] = profile("deepseek-v4-pro", threePicks("D"))
	r = trial(target, stable, "")
	require.Equal(t, "matched", r.Status)
	require.Equal(t, target, r.Behavior.Candidates[0].Model)
	require.Equal(t, 36, r.Behavior.Candidates[0].Hits)
	require.Equal(t, "unknown", trial(target, unstable, "").Evidence[0].Verdict)
	cfg.profiles[2].Version = "outdated"
	r = trial(target, stable, "")
	require.Empty(t, r.Behavior.Candidates)
	require.False(t, r.Behavior.HasReference)
	cfg.References = []CheckReference{{Model: "gpt-6.3-astra", Signature: "other-native"}}
	r = trial(target, stable, "actual-native")
	require.Equal(t, consistencyPassed, r.Status)
	require.Equal(t, "noBaseline", r.Identity.Reason)
	require.Equal(t, "different", trial(target, stable, "other-native").Status)
}

func TestModelCheckLegacyFamilyScope(t *testing.T) {
	const name = "deepseek-v4.1-flash-1214"
	ctx := context.Background()
	m, _ := checkTestStore(t)
	svc := &ChannelMonitorV2Service{checks: m}
	for _, tc := range []struct {
		old              string
		pairs, unanimous int
		status           string
	}{
		{"behaviorUnstable", 23, 6, corePassed},
		{"behaviorSingle", 27, 8, consistencyPassed},
	} {
		r := behaviorTrial(DefaultModelCheckSettings(), threePicks("A"), false)
		r.Model = name
		for i := range r.Samples {
			r.Samples[i].Echo = name
			r.Samples[i].Family = "deepseek"
			r.Samples[i].Protocol = "Chat"
		}
		r.Identity.ShapeAgreement = 3
		r.Behavior = &BehaviorResult{Samples: 3, Pairs: tc.pairs, Total: 36, Unanimous: tc.unanimous, Status: tc.old, Candidates: []BehaviorCandidate{{"gpt-6.3-astra", "gpt", 24, 30}}}
		require.NoError(t, m.save(ctx, 1, r))
		pair := checkPair(r.GroupID, r.Model)
		cards := &ChannelMonitorV2GroupCards{ModelItems: []ChannelMonitorV2GroupCard{{ChannelMonitorV2MatrixRow: ChannelMonitorV2MatrixRow{GroupID: &r.GroupID, Model: r.Model}}}}
		require.Equal(t, tc.status, m.statuses(ctx, cards)[pair])
		job, err := svc.CheckJob(ctx, 1, r.ModelCheckTarget, r.ID)
		require.NoError(t, err)
		require.Equal(t, tc.status, job.Status)
		require.Equal(t, "deepseek", job.Behavior.Family)
		require.Empty(t, job.Behavior.Candidates)
		require.Equal(t, tc.pairs, job.Behavior.Pairs)
		require.Equal(t, "unknown", job.Evidence[0].Verdict)
		pub, err := m.store.List(ctx, r.shared(), 0, 0)
		require.NoError(t, err)
		require.Contains(t, pub[0], "gpt-6.3-astra")
		var result ModelCheckReport
		require.NoError(t, json.Unmarshal([]byte(pub[0]), &result))
		result.projectFingerprint()
		result.projectFingerprint()
		require.Equal(t, job.Behavior, result.Behavior)
		require.Equal(t, tc.status, result.Status)
		require.NoError(t, m.save(ctx, 1, result))
		require.Equal(t, tc.status, m.statuses(ctx, cards)[pair])
	}
	r := behaviorTrial(DefaultModelCheckSettings(), threePicks("A"), false)
	r.Identity.ShapeAgreement = 3
	r.Behavior.Family = ""
	r.Status = "matched"
	r.Behavior.Status = "behaviorClosest"
	r.Evidence[0].Verdict = "pass"
	r.Behavior.Candidates = []BehaviorCandidate{{"gpt-sample", "gpt", 36, 36}, {name, "deepseek", 24, 30}}
	r.projectFingerprint()
	require.Equal(t, "behaviorSingle", r.Behavior.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, consistencyPassed, r.Status)
}

func TestModelCheckAdvisoryBlindAnswers(t *testing.T) {
	const model = "deepseek-v4.1-flash-1214"
	pattern := threePicks("A")
	pattern[2] = "AAAAAAAAABBB"
	cfg := DefaultModelCheckSettings()
	makeReport := func() ModelCheckReport {
		r := ModelCheckReport{ID: uuid.NewString(), ModelCheckTarget: ModelCheckTarget{GroupID: 27, Model: model, Kind: fingerprintKind}, At: time.Now(), Valid: 3, Attempts: 3}
		for _, picks := range pattern {
			r.Samples = append(r.Samples, CheckSample{Valid: true, Echo: model, Family: "deepseek", Protocol: "Chat", Format: true, Blind: []string{"pass", "pass", "pass", "pass"}, picks: picks, shape: "json"})
		}
		r.Samples[1].Blind[2] = "miss"
		return r
	}
	r := makeReport()
	r.summarize(nil, true)
	r.assessBehavior(cfg, true)
	require.Equal(t, consistencyPassed, r.Status)
	require.Equal(t, "miss", r.Evidence[2].Verdict)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, 30, r.Behavior.Pairs)
	require.False(t, r.CanEnroll)
	require.Nil(t, r.capture)

	// The original 11/12 report had no comparisons. Project it identically
	// for its owner, the anonymous history, job polling and the list badge.
	r.Status, r.Behavior.Status = "different", "behaviorControls"
	m, mr := checkTestStore(t)
	ctx := context.Background()
	require.NoError(t, m.save(ctx, 8, r))
	svc := &ChannelMonitorV2Service{checks: m}
	cards := &ChannelMonitorV2GroupCards{ModelItems: []ChannelMonitorV2GroupCard{{ChannelMonitorV2MatrixRow: ChannelMonitorV2MatrixRow{GroupID: &r.GroupID, Model: model}}}}
	mr.FastForward(time.Hour)
	ttl := mr.TTL(r.shared())
	require.Equal(t, consistencyPassed, m.statuses(ctx, cards)[checkPair(r.GroupID, model)])
	got, err := svc.CheckJob(ctx, 8, r.ModelCheckTarget, r.ID)
	require.NoError(t, err)
	require.Equal(t, consistencyPassed, got.Status)
	for _, key := range []string{r.mine(8), r.shared()} {
		raw, err := m.store.List(ctx, key, 0, 0)
		require.NoError(t, err)
		var saved ModelCheckReport
		require.NoError(t, json.Unmarshal([]byte(raw[0]), &saved))
		require.Equal(t, "different", saved.Status)
		saved.projectFingerprint()
		require.Equal(t, consistencyPassed, saved.Status)
		require.Equal(t, "behaviorCollected", saved.Behavior.Status)
		require.Equal(t, "miss", saved.Samples[1].Blind[2])
		require.Equal(t, "unknown", saved.Evidence[0].Verdict)
	}
	require.Equal(t, ttl, mr.TTL(r.shared()))

	for _, tc := range []struct {
		name string
		edit func(*ModelCheckReport)
		want string
	}{
		{"echo conflict", func(r *ModelCheckReport) { r.Samples[1].Echo = "deepseek-other" }, "different"},
		{"wrong family", func(r *ModelCheckReport) { r.Samples[1].Family = "gpt" }, "different"},
		{"unknown identity and irregular format", func(r *ModelCheckReport) { r.Samples[1].Format = false }, "limited"},
		{"matching native", func(r *ModelCheckReport) {
			for i := range r.Samples {
				r.Samples[i].signature = "native"
			}
		}, "matched"},
		{"conflicting native", func(r *ModelCheckReport) {
			for i := range r.Samples {
				r.Samples[i].signature = "other"
			}
		}, "different"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := makeReport()
			tc.edit(&r)
			r.summarize([]CheckReference{{Model: model, Signature: "native"}, {Model: "deepseek-other", Signature: "other"}}, true)
			r.assessBehavior(cfg, true)
			require.Equal(t, tc.want, r.Status)
			require.Empty(t, r.Reference)
			require.False(t, r.CanEnroll)
			r.projectFingerprint()
			require.Equal(t, tc.want, r.Status)
		})
	}
	for _, name := range []string{model, "deepseek-other"} {
		picks := threePicks("D")
		if name == model {
			picks = pattern
		}
		cfg.profiles = append(cfg.profiles, behaviorProfile{Model: name, behaviorCapture: behaviorCapture{Version: cfg.behaviorVersion(), Pattern: picks}})
	}
	r = makeReport()
	r.summarize(nil, false)
	r.assessBehavior(cfg, false)
	require.Equal(t, "behaviorClosest", r.Behavior.Status)
	require.Equal(t, "matched", r.Status)
	require.Equal(t, "miss", r.Evidence[2].Verdict)
}

func TestModelCheckTwoValidSamples(t *testing.T) {
	const model = "claude-opus-5-5"
	trial := func() ModelCheckReport {
		r := ModelCheckReport{ID: uuid.NewString(), At: time.Now(),
			ModelCheckTarget: ModelCheckTarget{GroupID: 7, Model: model, Kind: fingerprintKind}, Attempts: 3, Valid: 2}
		r.Samples = []CheckSample{{Echo: model, Family: "claude", Protocol: "Messages", Reason: "truncated"}}
		for range 2 {
			r.Samples = append(r.Samples, CheckSample{Echo: model, Family: "claude", Protocol: "Messages", Format: true,
				Valid: true, shape: "json", picks: "AAAAAAAAAAAA", Blind: []string{"pass", "pass", "pass", "pass"}})
		}
		r.summarize(nil, true)
		return r
	}
	cfg := DefaultModelCheckSettings()
	r := trial()
	r.assessBehavior(cfg, true)
	require.Equal(t, samplePassed, r.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, "pass", r.Evidence[1].Verdict)
	require.Equal(t, "pass", r.Evidence[3].Verdict)
	require.Equal(t, "unknown", r.Evidence[4].Verdict)
	require.False(t, r.CanEnroll)
	require.Equal(t, "truncated", r.Samples[0].Reason)
	require.Equal(t, 2, r.Behavior.Samples)
	require.Zero(t, r.Behavior.Pairs)
	m, _ := checkTestStore(t)
	ctx := context.Background()
	require.NoError(t, m.save(ctx, 8, r))
	public, err := m.store.List(ctx, r.shared(), 0, 0)
	require.NoError(t, err)
	require.Len(t, public, 1)
	require.Contains(t, public[0], samplePassed)
	require.NotContains(t, public[0], "truncated")

	legacy := func() ModelCheckReport {
		old := trial()
		old.Behavior = r.Behavior
		return old
	}
	old := legacy()
	require.NoError(t, m.save(ctx, 8, old))
	cards := &ChannelMonitorV2GroupCards{ModelItems: []ChannelMonitorV2GroupCard{{ChannelMonitorV2MatrixRow: ChannelMonitorV2MatrixRow{GroupID: &old.GroupID, Model: model}}}}
	require.Equal(t, samplePassed, m.statuses(ctx, cards)[checkPair(old.GroupID, model)])
	svc := &ChannelMonitorV2Service{checks: m}
	got, err := svc.CheckJob(ctx, 8, old.ModelCheckTarget, old.ID)
	require.NoError(t, err)
	require.Equal(t, samplePassed, got.Status)
	require.Equal(t, "truncated", got.Samples[0].Reason)
	for name, edit := range map[string]func(*ModelCheckReport){
		"incomplete echo differs": func(r *ModelCheckReport) { r.Samples[0].Echo = "claude-other" },
		"missing echo":            func(r *ModelCheckReport) { r.Samples[0].Echo = "" },
		"different family":        func(r *ModelCheckReport) { r.Samples[1].Family = "gpt" },
		"protocol":                func(r *ModelCheckReport) { r.Samples[1].Protocol = "Chat" },
		"one reply":               func(r *ModelCheckReport) { r.Samples[2].Valid = false },
		"different shape":         func(r *ModelCheckReport) { r.Identity.ShapeAgreement = 1 },
		"native conflict":         func(r *ModelCheckReport) { r.Identity.NativeSamples, r.Identity.NativeAgreement = 2, 1 },
		"other baseline":          func(r *ModelCheckReport) { r.Candidates = []CheckCandidate{{Model: "claude-other", Hits: 2}} },
		"no answers":              func(r *ModelCheckReport) { r.Behavior = nil },
		"incomplete behavior":     func(r *ModelCheckReport) { r.Samples[2].Blind = nil },
	} {
		t.Run(name, func(t *testing.T) {
			test := legacy()
			edit(&test)
			test.projectFingerprint()
			require.Equal(t, "limited", test.Status)
		})
	}
}
