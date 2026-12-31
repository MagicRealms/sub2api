package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestCachesSecurityAuditCompletionSkipsWebSocketStages(t *testing.T) {
	require.True(t, cachesSecurityAuditCompletion("http"))
	require.True(t, cachesSecurityAuditCompletion(""))
	require.False(t, cachesSecurityAuditCompletion("first_turn"))
	require.False(t, cachesSecurityAuditCompletion("subsequent_turn"))
	require.True(t, isSecurityAuditWebSocketStage("first_turn"))
	require.True(t, isSecurityAuditWebSocketStage("subsequent_turn"))
	require.False(t, isSecurityAuditWebSocketStage("http"))
}

func TestRunSecurityAuditDoesNotSkipSubsequentWebSocketTurns(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := &turnCountingEngine{mode: securityaudit.ModeAsync}
	coordinator := securityaudit.NewCoordinator(nil, engine)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	subject := middleware2.AuthSubject{UserID: 7, Concurrency: 1}
	first := runSecurityAudit(c, nil, coordinator, nil, nil, subject, "openai_responses", "gpt-test",
		[]byte(`{"type":"response.create","response":{"input":"benign"}}`), "first_turn")
	require.NotNil(t, first)
	require.True(t, first.AllowNextStage)
	require.Equal(t, int64(1), engine.enqueues.Load())
	_, cached := c.Get(securityAuditCompletedContextKey)
	require.False(t, cached, "WebSocket stages must not set the HTTP completion cache")

	// Even if an HTTP path previously cached completion on this Context, WS turns
	// must still audit every response.create payload.
	c.Set(securityAuditCompletedContextKey, true)

	second := runSecurityAudit(c, nil, coordinator, nil, nil, subject, "openai_responses", "gpt-test",
		[]byte(`{"type":"response.create","response":{"input":"malicious follow-up"}}`), "subsequent_turn")
	require.NotNil(t, second)
	require.Equal(t, int64(2), engine.enqueues.Load(), "subsequent WebSocket turns must be audited again")
}

func TestRunSecurityAuditDeduplicatesRepeatedPayloadWithinWebSocketTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := &turnCountingEngine{mode: securityaudit.ModeBlocking}
	coordinator := securityaudit.NewCoordinator(nil, engine)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	payload := []byte(`{"type":"response.create","response":{"input":"same turn"}}`)
	c.Set(securityAuditWSTurnContextKey, 2)
	first := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	second := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	require.NotNil(t, first)
	require.NotNil(t, second)
	require.True(t, first.AllowNextStage)
	require.True(t, second.AllowNextStage)
	require.Equal(t, int64(1), engine.evaluates.Load())

	// The cache holds only one successful same-turn result.
	entry, exists := c.Get(securityAuditWSDedupeContextKey)
	require.True(t, exists)
	require.IsType(t, securityAuditWSDedupeEntry{}, entry)

	c.Set(securityAuditWSTurnContextKey, 3)
	runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	require.Equal(t, int64(2), engine.evaluates.Load())
}

func TestRunSecurityAuditDoesNotCacheFailedWebSocketDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := &turnCountingEngine{
		mode: securityaudit.ModeBlocking,
		decisions: []*securityaudit.PromptDecision{
			{Kind: securityaudit.DecisionUnavailable, AllowNextStage: false},
			{Kind: securityaudit.DecisionAllow, AllowNextStage: true},
		},
	}
	coordinator := securityaudit.NewCoordinator(nil, engine)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(securityAuditWSTurnContextKey, 2)
	payload := []byte(`{"type":"response.create","response":{"input":"retry me"}}`)

	first := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	_, cachedAfterFailure := c.Get(securityAuditWSDedupeContextKey)
	second := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")

	require.False(t, first.AllowNextStage)
	require.False(t, cachedAfterFailure)
	require.True(t, second.AllowNextStage)
	require.Equal(t, int64(2), engine.evaluates.Load())
}

func TestRunSecurityAuditDoesNotCacheFlaggedWebSocketDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := &turnCountingEngine{
		mode: securityaudit.ModeBlocking,
		decisions: []*securityaudit.PromptDecision{
			{Kind: securityaudit.DecisionFlag, AllowNextStage: true},
			{Kind: securityaudit.DecisionAllow, AllowNextStage: true},
		},
	}
	coordinator := securityaudit.NewCoordinator(nil, engine)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(securityAuditWSTurnContextKey, 2)
	payload := []byte(`{"type":"response.create","response":{"input":"retry flagged"}}`)

	first := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	_, cachedAfterFlag := c.Get(securityAuditWSDedupeContextKey)
	second := runSecurityAudit(c, nil, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")

	require.Equal(t, securityaudit.DecisionFlag, first.Kind)
	require.True(t, first.AllowNextStage)
	require.False(t, cachedAfterFlag)
	require.Equal(t, securityaudit.DecisionAllow, second.Kind)
	require.Equal(t, int64(2), engine.evaluates.Load())
}

func TestRunSecurityAuditLogsWebSocketChecksAndCacheHits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := &turnCountingEngine{mode: securityaudit.ModeBlocking}
	coordinator := securityaudit.NewCoordinator(nil, engine)
	core, logs := observer.New(zap.DebugLevel)
	reqLog := zap.New(core)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(securityAuditWSTurnContextKey, 2)
	payload := []byte(`{"type":"response.create","response":{"input":"same turn"}}`)

	runSecurityAudit(c, reqLog, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")
	runSecurityAudit(c, reqLog, coordinator, nil, nil, middleware2.AuthSubject{UserID: 7}, "openai_responses", "gpt-test", payload, "subsequent_turn")

	startLogs := logs.FilterMessage("security_audit.gateway_check_start").All()
	require.Len(t, startLogs, 1)
	assert.Equal(t, zap.DebugLevel, startLogs[0].Level)
	require.Equal(t, false, startLogs[0].ContextMap()["cached"])

	doneLogs := logs.FilterMessage("security_audit.gateway_check_done").All()
	require.Len(t, doneLogs, 2)
	for _, entry := range doneLogs {
		assert.Equal(t, zap.DebugLevel, entry.Level)
	}
	require.Equal(t, false, doneLogs[0].ContextMap()["cached"])
	require.Equal(t, true, doneLogs[1].ContextMap()["cached"])
	require.Equal(t, "allow", doneLogs[1].ContextMap()["decision"])
	require.Equal(t, "subsequent_turn", doneLogs[1].ContextMap()["stage"])
	require.Equal(t, int64(1), engine.evaluates.Load())
}

func TestSecurityAuditAppliesProtectedGroupAndMarksRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	protected := true
	group := &service.Group{ID: 3, SecurityProtection: service.GroupSecurityProtection{PromptAudit: &protected}}
	key := &service.APIKey{ID: 2, GroupID: &group.ID, Group: group}
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request = req.WithContext(service.WithAPIKeyGroupRoute(req.Context(), key.ID, group, group))
	subject := middleware2.AuthSubject{UserID: 7}
	body := []byte(`{"input":"benign test input"}`)
	legacy := buildContentModerationInput(c, key, subject, "openai_responses", "gpt-test", body)
	request := buildSecurityAuditRequestFromLegacy(key, legacy, body, "http")
	require.True(t, request.GroupPromptAuditEnabled)
	require.False(t, request.GroupContentAuditEnabled)

	engine := &turnCountingEngine{
		mode:      securityaudit.ModeBlocking,
		decisions: []*securityaudit.PromptDecision{{Kind: securityaudit.DecisionUnavailable}},
	}
	decision := runSecurityAudit(c, nil, securityaudit.NewCoordinator(nil, engine), nil, key, subject, "openai_responses", "gpt-test", body, "http")
	require.False(t, decision.AllowNextStage)
	require.True(t, service.APIKeyGroupRouteAuditRejected(c.Request.Context()))
}

type turnCountingEngine struct {
	mode      securityaudit.Mode
	enqueues  atomic.Int64
	evaluates atomic.Int64
	decisions []*securityaudit.PromptDecision
}

func (e *turnCountingEngine) ModeForRequest(securityaudit.Request) securityaudit.Mode { return e.mode }
func (e *turnCountingEngine) Enqueue(context.Context, securityaudit.Request) error {
	e.enqueues.Add(1)
	return nil
}
func (e *turnCountingEngine) Evaluate(context.Context, securityaudit.Request) (*securityaudit.PromptDecision, error) {
	call := e.evaluates.Add(1)
	if int(call) <= len(e.decisions) {
		return e.decisions[call-1], nil
	}
	return &securityaudit.PromptDecision{Kind: securityaudit.DecisionAllow, AllowNextStage: true}, nil
}

type groupAuditCounter struct{ calls atomic.Int64 }

func (e *groupAuditCounter) Check(context.Context, securityaudit.Request) (*securityaudit.LegacyDecision, error) {
	e.calls.Add(1)
	return &securityaudit.LegacyDecision{Allowed: true}, nil
}

func TestGroupProtectionIndependentAuditSwitches(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		name                     string
		content, prompt          *bool
		legacyCalls, promptCalls int64
	}{
		{"missing follows site", nil, nil, 1, 1},
		{"both on", &on, &on, 1, 1},
		{"content only", &on, &off, 1, 0},
		{"prompt only", &off, &on, 0, 1},
		{"both off", &off, &off, 0, 0},
	} {
		for _, mode := range []securityaudit.Mode{securityaudit.ModeBlocking, securityaudit.ModeAsync} {
			for _, stage := range []string{"http", "first_turn", "subsequent_turn", "fallback"} {
				t.Run(tc.name+"/"+string(mode)+"/"+stage, func(t *testing.T) {
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					group := &service.Group{ID: 9, SecurityProtection: service.GroupSecurityProtection{ContentAudit: tc.content, PromptAudit: tc.prompt}}
					key := &service.APIKey{ID: 2, GroupID: &group.ID, Group: group}
					legacy, engine := &groupAuditCounter{}, &turnCountingEngine{mode: mode}
					result := runSecurityAudit(c, nil, securityaudit.NewCoordinator(legacy, engine), nil, key, middleware2.AuthSubject{}, "openai_responses", "test", []byte(`{"input":"hello"}`), stage)
					require.True(t, result == nil || result.AllowNextStage)
					require.Equal(t, tc.legacyCalls, legacy.calls.Load())
					require.Equal(t, tc.promptCalls, engine.enqueues.Load()+engine.evaluates.Load())
				})
			}
		}
	}
}

func TestGroupProtectionDoesNotReuseExemptionAcrossRoutes(t *testing.T) {
	on, off := true, false
	for _, stage := range []string{"http", "subsequent_turn"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Set(securityAuditWSTurnContextKey, 1)
		engine := &turnCountingEngine{mode: securityaudit.ModeBlocking, decisions: []*securityaudit.PromptDecision{{Kind: securityaudit.DecisionBlock}}}
		coordinator := securityaudit.NewCoordinator(&groupAuditCounter{}, engine)
		run := func(id int64, prompt *bool) *securityaudit.Decision {
			group := &service.Group{ID: id, SecurityProtection: service.GroupSecurityProtection{ContentAudit: &on, PromptAudit: prompt}}
			key := &service.APIKey{ID: 2, GroupID: &group.ID, Group: group}
			return runSecurityAudit(c, nil, coordinator, nil, key, middleware2.AuthSubject{}, "openai_responses", "test", []byte(`{"input":"hello"}`), stage)
		}
		first := run(1, &off)
		require.True(t, first == nil || first.AllowNextStage)
		second := run(2, &on)
		require.NotNil(t, second)
		require.False(t, second.AllowNextStage)
		require.Equal(t, int64(1), engine.evaluates.Load())
	}
}

func TestSecurityAuditNonAllowLogsAtInfo(t *testing.T) {
	for _, kind := range []securityaudit.DecisionKind{securityaudit.DecisionBlock, securityaudit.DecisionFlag, securityaudit.DecisionUnavailable, securityaudit.DecisionInvalid} {
		core, logs := observer.New(zap.DebugLevel)
		logSecurityAuditDone(zap.New(core), securityaudit.Request{}, securityaudit.Decision{Kind: kind, ErrorCode: "test_code"}, false)
		entries := logs.FilterMessage("security_audit.gateway_check_done").All()
		require.Len(t, entries, 1)
		require.Equal(t, zap.InfoLevel, entries[0].Level)
		require.Equal(t, string(kind), entries[0].ContextMap()["decision"])
		require.Equal(t, "test_code", entries[0].ContextMap()["error_code"])
	}
}
