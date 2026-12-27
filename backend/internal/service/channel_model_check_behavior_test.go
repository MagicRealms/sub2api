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
		prompt, c, _ := makeCheckPrompt(fingerprintKind, cfg)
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
	add("gemini-test", b)
	add("claude-test", c)
	add("qwen-test", d)
	r = behaviorTrial(cfg, a, false)
	require.Equal(t, "matched", r.Status)
	require.Equal(t, "behaviorClosest", r.Behavior.Status)
	require.Equal(t, 12, r.Behavior.Unanimous)
	require.Len(t, r.Behavior.Candidates, 3)
	require.Equal(t, "gpt-sample", r.Behavior.Candidates[0].Model)
	require.Equal(t, "pass", r.Evidence[0].Verdict)
	r = behaviorTrial(cfg, b, false)
	require.Equal(t, "gemini-test", r.Behavior.Candidates[0].Model)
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
