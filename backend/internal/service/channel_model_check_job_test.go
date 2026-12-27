//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestModelCheckJobLeaseAndVisibility(t *testing.T) {
	m, mr := checkTestStore(t)
	ctx := context.Background()
	service := &ChannelMonitorV2Service{checks: m}
	target := ModelCheckTarget{7, "gpt-check", fingerprintKind}
	r := ModelCheckReport{ID: uuid.NewString(), At: time.Now(), Status: "running", ModelCheckTarget: target}
	raw, _ := json.Marshal(r)
	r.runningData = string(raw)
	for _, ticket := range []string{"one", "two"} {
		require.NoError(t, m.store.Put(ctx, checkTicket(1, ticket), "v", time.Minute))
	}
	require.NoError(t, m.claim(ctx, 1, "one", "v", 5, target, r.runningData))
	mr.FastForward(10 * time.Second)
	require.Error(t, m.claim(ctx, 1, "two", "v", 5, target, r.runningData))
	pending, err := service.CheckJob(ctx, 1, target, r.ID)
	require.NoError(t, err)
	require.Equal(t, "running", pending.Status)
	_, err = service.CheckJob(ctx, 2, target, r.ID)
	require.Error(t, err)
	r.Status = "limited"
	r.Reference = strings.Repeat("e", 64)
	r.Valid = 1
	r.Attempts = 3
	r.Samples = []CheckSample{{Valid: true, Charges: []CheckCharge{{RequestID: "private-id", Cost: 1.234}}}}
	require.NoError(t, m.save(ctx, 1, r))
	found, err := service.CheckJob(ctx, 1, target, r.ID)
	require.NoError(t, err)
	require.Equal(t, "limited", found.Status)
	require.Len(t, found.Samples[0].Charges, 1)
	_, err = service.CheckJob(ctx, 2, target, r.ID)
	require.Error(t, err)
	summary, _ := m.store.List(ctx, target.shared(), 0, 0)
	require.Len(t, summary, 1)
	for _, secret := range []string{"private-id", r.ID, r.Reference, "charges"} {
		require.NotContains(t, summary[0], secret)
	}
	require.NoError(t, m.claim(ctx, 1, "two", "v", 5, target, "replacement"))
	require.NoError(t, m.save(ctx, 1, r))
	require.Equal(t, "replacement", testRedisStore(m).Get(ctx, target.active(1)).Val())
}

type checkBillingRepo struct {
	UsageBillingRepository
	command *UsageBillingCommand
}

func (repo *checkBillingRepo) Apply(_ context.Context, c *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	repo.command = c
	return &UsageBillingApplyResult{Applied: true}, nil
}

func TestModelCheckPaidBufferAndSettlement(t *testing.T) {
	key := &APIKey{ID: 7, UserID: 9, Key: "fake-key", User: &User{ID: 9}, Quota: 7}
	svc := &ChannelMonitorV2Service{probe: NewChannelMonitorService(nil, nil)}
	keys := NewAPIKeyService(localMonitorSelectedKeys{key: key}, nil, nil, nil, nil, nil, nil)
	ok := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><g style="fill:red; stroke:blue"><circle r="10"/><animateMotion dur="1s" path="M0 0L10 20"/></g></svg>`
	for _, tc := range []struct {
		desc, art, reason, state string
		size                     int
		charge                   float64
	}{
		{"large valid", ok, "", "settled", 180 << 10, .125},
		{"raw overflow", ok, "tooLarge", "waived", 2 << 20, 0},
		{"unsafe", strings.Replace(ok, "<circle", "<script/><circle", 1), "previewBlocked", "waived", 1, 0},
		{"truncated", ok[:len(ok)-8], "truncated", "settled", 1, .125},
		{"oversize document", strings.Replace(ok, "<g", "<!--"+strings.Repeat("z", maxAnimationBytes)+"--><g", 1), "tooLarge", "waived", 1, 0},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			calls := 0
			bills := 0
			repo := &checkBillingRepo{}
			svc.probe.SetLocalProbeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				require.Equal(t, "/v1/responses", r.URL.Path)
				require.True(t, CanUsePinnedMonitorRoute(r.Context(), key))
				var req struct {
					Stream    bool
					Reasoning struct{ Effort string }
					Max       int `json:"max_output_tokens"`
				}
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				require.Equal(t, "max", req.Reasoning.Effort)
				require.Equal(t, 32000, req.Max)
				require.True(t, req.Stream)
				require.Equal(t, "text/event-stream", r.Header.Get("Accept"))
				_, _ = fmt.Fprintf(w, `{"extra":"%s","output":[{"type":"reasoning","content":[{"text":"ignore"}]},{"type":"message","content":[{"text":%q},{"text":%q}]}]}`, strings.Repeat("z", tc.size), tc.art[:6], tc.art[6:])
				require.True(t, HoldModelCheckUsage(r.Context(), func(ctx context.Context) {
					bills++
					params := &postUsageBillingParams{APIKey: key, User: key.User, Cost: &CostBreakdown{ActualCost: .125, TotalCost: 1}, Account: &Account{ID: 1}}
					u := &UsageLog{ActualCost: .125, TotalCost: 1, InputTokens: 10, OutputTokens: 8, CacheReadTokens: 3}
					applied, err := applyUsageBilling(ctx, "probe", u, params, &billingDeps{deferredService: &DeferredService{}}, repo)
					require.NoError(t, err)
					require.True(t, applied)
					require.Equal(t, tc.charge, u.ActualCost)
					require.Equal(t, float64(1), orderedRouteAccountTotal(params.Cost))
				}))
			}), keys)
			p := &checkPlan{key: key, group: &Group{Platform: PlatformOpenAI}, requests: 1, config: DefaultModelCheckSettings(), quote: ModelCheckQuote{OutputTokens: 32000}}
			sample, art := svc.checkOnce(context.Background(), 9, "127.0.0.1", p, ModelCheckInput{KeyID: 7, ModelCheckTarget: ModelCheckTarget{7, "gpt-test", svgKind}})
			require.Equal(t, 1, calls)
			require.Equal(t, 1, bills)
			require.Equal(t, tc.charge, repo.command.BalanceCost)
			require.Equal(t, tc.reason, sample.Reason)
			require.Equal(t, tc.reason == "", art != "")
			require.Len(t, sample.Charges, 1)
			require.Equal(t, tc.state, sample.Charges[0].State)
			require.Equal(t, 13, sample.Charges[0].Input)
		})
	}
	require.False(t, HoldModelCheckUsage(context.Background(), func(context.Context) {}))
	u := &checkUsage{}
	calls := 0
	ctx := context.WithValue(context.Background(), checkUsageKey{}, u)
	require.True(t, HoldModelCheckUsage(ctx, func(context.Context) { calls++ }))
	u.settle(9, 7, true)
	u.settle(9, 7, true)
	require.Equal(t, 1, calls)
	require.False(t, HoldModelCheckUsage(ctx, func(context.Context) {}))
}

func TestModelCheckSampleEvidenceAndCalibration(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	target := ModelCheckTarget{2, "gpt-test", fingerprintKind}
	var samples []CheckSample
	prompts := map[string]bool{}
	length := 0
	for i := range 3 {
		prompt, c, _ := makeCheckPrompt(fingerprintKind, cfg)
		prompts[prompt] = true
		if i == 0 {
			length = len(prompt)
		}
		require.Equal(t, length, len(prompt))
		answer := fmt.Sprintf(`{"tag":"%s","calc":"%s","reverse":"%s","phrase":"%s"}`, c.tag, c.number, c.order, c.phrase)
		response := fmt.Sprintf(`{"model":"gpt-test","system_fingerprint":"demo","content":[{"type":"thinking","text":"ignore"},{"text":%q},{"text":%q}]}`, answer[:8], answer[8:])
		sample, _ := readCheckSample(strings.NewReader(response), target, c)
		require.True(t, sample.Valid)
		require.Equal(t, []string{"pass", "pass", "pass", "pass"}, sample.Blind)
		samples = append(samples, sample)
	}
	require.Len(t, prompts, 3)
	r := ModelCheckReport{ModelCheckTarget: target, Valid: 3, Samples: samples}
	r.summarize(nil, true)
	require.Equal(t, "limited", r.Status)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Len(t, r.Reference, 64)
	require.Equal(t, &CheckIdentity{NativeSamples: 3, NativeAgreement: 3, ShapeAgreement: 3, Reason: "noBaseline"}, r.Identity)
	refs := []CheckReference{{"gpt-test", r.Reference}, {"gpt-another", r.Reference}}
	require.True(t, validCheckReferences(refs))
	require.False(t, validCheckReferences(append(refs, refs[0])))
	r = ModelCheckReport{ModelCheckTarget: target, Valid: 3, Samples: samples}
	r.summarize(refs, false)
	require.Empty(t, r.Reference)
	require.Len(t, r.Candidates, 2)
	require.Equal(t, "ambiguousFingerprint", r.Identity.Reason)
	require.Equal(t, "limited", r.Status)
	samples[0].Blind[2] = "miss"
	r = ModelCheckReport{ModelCheckTarget: target, Valid: 3, Samples: samples}
	r.summarize(refs[:1], false)
	require.Equal(t, "different", r.Status)
	require.Equal(t, "miss", r.Evidence[2].Verdict)
	require.Empty(t, r.Identity.Reason)
	require.Equal(t, "pass", r.Evidence[0].Verdict)
	for text, reason := range map[string]string{
		`{"output_text":"not json"}`:                                 "badAnswer",
		`{"output_text":"{}"}`:                                       "badAnswer",
		`{"choices":[{"finish_reason":"length"}]}`:                   "truncated",
		`{"content":[],"stop_reason":"refusal"}`:                     "refused",
		`{"status":"incomplete"}`:                                    "truncated",
		`{"output":[{"type":"reasoning","content":[{"text":"x"}]}]}`: "emptyOutput",
		`{}{}`: "badResponse",
	} {
		s, _ := readCheckSample(strings.NewReader(text), target, blindCheck{})
		require.False(t, s.Valid)
		require.Equal(t, reason, s.Reason)
	}
}

func TestModelCheckIndependentRequestsCompleteInHistory(t *testing.T) {
	m, _ := checkTestStore(t)
	ctx := context.Background()
	key := &APIKey{ID: 8, UserID: 12, Key: "test-credential", User: &User{ID: 12}}
	s := &ChannelMonitorV2Service{checks: m, probe: NewChannelMonitorService(nil, nil)}
	keys := NewAPIKeyService(localMonitorSelectedKeys{key: key}, nil, nil, nil, nil, nil, nil)
	cfg := DefaultModelCheckSettings()
	p := &checkPlan{key: key, group: &Group{Platform: PlatformOpenAI}, requests: 3, config: cfg, quote: ModelCheckQuote{OutputTokens: 6144}}
	p.prompt, p.challenge, _ = makeCheckPrompt(fingerprintKind, cfg)
	prompts := map[string]bool{}
	s.probe.SetLocalProbeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input string }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		prompts[req.Input] = true
		c := p.challenge
		answer := fmt.Sprintf(`{"tag":"%s","calc":"%s","reverse":"%s","phrase":"%s"}`, c.tag, c.number, c.order, c.phrase)
		_, _ = fmt.Fprintf(w, `{"model":"gpt-test","output_text":%q}`, answer)
	}), keys)
	input := ModelCheckInput{KeyID: 8, ModelCheckTarget: ModelCheckTarget{7, "gpt-test", fingerprintKind}}
	job := ModelCheckReport{ID: uuid.NewString(), At: time.Now(), Status: "running", ModelCheckTarget: input.ModelCheckTarget}
	raw, _ := json.Marshal(job)
	job.runningData = string(raw)
	require.NoError(t, m.store.Put(ctx, job.active(12), job.runningData, time.Minute))
	modelCheckSlots <- struct{}{}
	s.executeCheck(12, "127.0.0.1", p, input, job)
	require.Len(t, prompts, 3)
	for range 3 {
		result, err := s.CheckJob(ctx, 12, input.ModelCheckTarget, job.ID)
		require.NoError(t, err)
		require.Equal(t, 3, result.Valid)
		require.Len(t, result.Evidence, 5)
		require.Equal(t, "limited", result.Status)
		require.Empty(t, result.Candidates)
	}
	require.Len(t, prompts, 3)
}

func TestModelCheckAnimationDeadline(t *testing.T) {
	target := ModelCheckTarget{7, "gpt-test", svgKind}
	require.Equal(t, 15*time.Minute, target.timeout())
	require.Equal(t, 20*time.Minute, target.leaseTTL())
	fingerprint := ModelCheckTarget{7, "gpt-test", fingerprintKind}
	require.Equal(t, 5*time.Minute, fingerprint.timeout())
	require.Equal(t, 8*time.Minute, fingerprint.leaseTTL())

	key := &APIKey{ID: 7, UserID: 9, Key: "fake-key", User: &User{ID: 9}, Quota: 7}
	svc := &ChannelMonitorV2Service{probe: NewChannelMonitorService(nil, nil)}
	keys := NewAPIKeyService(localMonitorSelectedKeys{key: key}, nil, nil, nil, nil, nil, nil)
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><circle r="20"><animate attributeName="cx" values="0;200;0" dur="3s" repeatCount="indefinite"/></circle></svg>`
	delta := fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%q}\n\n", svg)
	const done = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[]}}\n\n"
	for _, tc := range []struct {
		name, body, reason, state string
		status                    int
	}{
		{"complete SSE", delta + done, "", "settled", 200},
		{"complete JSON", fmt.Sprintf(`{"output_text":%q}`, svg), "", "settled", 200},
		{"no terminal", delta, "animationDeadline", "waived", 200},
		{"partial event", delta + "data: {", "animationDeadline", "waived", 200},
		{"partial JSON", `{"output_text":`, "animationDeadline", "waived", 200},
		{"no output", "", "animationDeadline", "waived", 200},
		{"unsafe", strings.Replace(delta, "<circle", "<script/><circle", 1) + done, "previewBlocked", "waived", 200},
		{"upstream timeout", "", "timedOut", "settled", 504},
		{"upstream refusal", delta + "data: {\"type\":\"response.refusal.done\"}\n\n", "refused", "settled", 200},
		{"upstream failure", delta + "data: {\"type\":\"response.failed\"}\n\n", "truncated", "settled", 200},
		{"failed JSON", fmt.Sprintf(`{"status":"failed","output_text":%q}`, svg), "truncated", "settled", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, bills int
			repo := &checkBillingRepo{}
			svc.probe.SetLocalProbeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				// Simulate a gateway draining and recording usage after the local deadline.
				<-r.Context().Done()
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
				require.True(t, HoldModelCheckUsage(r.Context(), func(ctx context.Context) {
					bills++
					params := &postUsageBillingParams{APIKey: key, User: key.User, Cost: &CostBreakdown{ActualCost: .125, TotalCost: 1}, Account: &Account{ID: 1}}
					u := &UsageLog{ActualCost: .125, TotalCost: 1, InputTokens: 377, CacheReadTokens: 3328, OutputTokens: 23882}
					applied, err := applyUsageBilling(ctx, "probe", u, params, &billingDeps{deferredService: &DeferredService{}}, repo)
					require.NoError(t, err)
					require.True(t, applied)
					require.Equal(t, float64(1), orderedRouteAccountTotal(params.Cost))
				}))
			}), keys)
			p := &checkPlan{key: key, group: &Group{Platform: PlatformOpenAI}, requests: 1, config: DefaultModelCheckSettings(), quote: ModelCheckQuote{OutputTokens: 32000}}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
			defer cancel()
			sample, art := svc.checkOnce(ctx, 9, "127.0.0.1", p, ModelCheckInput{KeyID: 7, ModelCheckTarget: target})
			require.Equal(t, 1, calls)
			require.Equal(t, 1, bills)
			require.Equal(t, tc.reason, sample.Reason)
			require.Equal(t, tc.reason == "", art != "")
			require.Len(t, sample.Charges, 1)
			require.Equal(t, tc.state, sample.Charges[0].State)
			require.Equal(t, 3705, sample.Charges[0].Input)
			require.Equal(t, 23882, sample.Charges[0].Output)
			if tc.state == "waived" {
				require.Zero(t, repo.command.BalanceCost)
				require.Zero(t, repo.command.APIKeyQuotaCost)
			} else {
				require.Equal(t, .125, repo.command.BalanceCost)
			}
		})
	}
}
