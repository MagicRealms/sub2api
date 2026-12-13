//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatContentPolicyVerdict(t *testing.T) {
	const start = `data: {"type":"response.created","response":{"id":"resp_fake","status":"in_progress"}}` + "\n\n"
	const output = `data: {"type":"response.output_text.delta","delta":"safe prefix"}` + "\n\n"
	const thinking = `data: {"type":"response.reasoning_text.delta","delta":"step"}` + "\n\n"
	const tool = `data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","call_id":"call_demo","name":"demo"}}` + "\n\n"
	const blocked = `data: {"type":"response.failed","response":{"status":"failed","error":{"code":"content_policy_violation","message":"Please try again with a different prompt https://private.example"},"usage":{"input_tokens":9,"output_tokens":2,"total_tokens":11}}}` + "\n\n"
	const messageOnly = `data: {"type":"error","error":{"message":"Invalid prompt: potentially violating our usage policy. Please try again https://private.example"}}` + "\n\n"
	const flat = `data: {"type":"error","code":"content_policy_violation","message":"try again"}` + "\n\n"
	for _, tc := range []struct {
		name, ua, body      string
		heartbeat, filtered bool
		status              int
	}{
		{"heartbeat", "ZCode/4.2.0", start + blocked, true, true, 200},
		{"direct", "ZCode/4.2.0", blocked, false, true, 200},
		{"message only", "zcode/4.2.0", messageOnly, true, true, 200},
		{"flat error", "ZCode/4.2.0", flat, false, true, 200},
		{"reasoning", "ZCode/4.2.0", start + thinking + blocked, false, true, 200},
		{"tool", "ZCode/4.2.0", start + tool + blocked, false, false, 200},
		{"partial", "ZCode/4.2.0", start + output + blocked, false, false, 200},
		{"other SSE", "example", blocked, true, false, 200},
		{"other JSON", "example", blocked, false, false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			ctx := WithAPIKeyGroupRoute(context.Background(), 1, &Group{ID: 1}, nil)
			ctx = errorprivacy.WithClientReasonMarker(ctx, &errorprivacy.ClientReasonMarker{})
			c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
			c.Request.Header.Set("User-Agent", tc.ua)
			if tc.heartbeat {
				c.Writer.Header().Set("Content-Type", "text/event-stream")
				_, _ = c.Writer.WriteString(": heartbeat\n\n")
			}
			resp := &http.Response{Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}
			s := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig()}
			result, err := s.handleChatStreamingResponse(resp, c, structuredInputRetryTestAccount(), "public", "billing", "private-model", time.Now(), 100, true)
			require.ErrorIs(t, err, ErrChatContentPolicy)
			require.True(t, APIKeyGroupRouteAuditRejected(ctx))
			require.True(t, IsResponseCommitted(c))
			require.Equal(t, tc.status, rec.Code)
			wire := rec.Body.String()
			require.NotContains(t, wire, "private")
			require.Contains(t, wire, chatContentPolicyCode)
			require.Contains(t, wire, "内容检查")
			if strings.Contains(tc.body, blocked) {
				require.NotNil(t, result)
				require.EqualValues(t, 9, result.Usage.InputTokens)
				require.EqualValues(t, 2, result.Usage.OutputTokens)
			}
			if tc.status == 200 {
				mark, ok := GetOpsStreamError(c)
				require.True(t, ok)
				require.True(t, mark.RequestScoped)
				require.Equal(t, chatContentPolicyCode, mark.Code)
				require.Equal(t, 400, mark.IntendedStatus)
			} else {
				require.True(t, IsOpsRequestScopedError(c))
			}
			if tc.filtered {
				require.Equal(t, 1, strings.Count(wire, "[DONE]"))
				frames := strings.Split(wire, "data: ")
				require.GreaterOrEqual(t, len(frames), 3)
				frame := frames[len(frames)-2]
				if tc.name == "reasoning" {
					require.Contains(t, wire, `"reasoning_content":"step"`)
					require.Equal(t, "resp_fake", gjson.Get(frame, "id").String())
					require.Equal(t, gjson.Get(frames[1], "created").Int(), gjson.Get(frame, "created").Int())
				}
				require.Equal(t, "content_filter", gjson.Get(frame, "choices.0.finish_reason").String())
				require.Equal(t, chatContentPolicyCode, gjson.Get(frame, "choices.0.error.code").String())
				require.False(t, gjson.Get(frame, "error").Exists())
				require.False(t, gjson.Get(frame, "choices.0.delta.content").Exists())
			} else {
				if tc.name == "partial" {
					require.Contains(t, wire, "safe prefix")
				}
				if tc.name == "tool" {
					require.Contains(t, wire, "call_demo")
				}
				require.NotContains(t, wire, "[DONE]")
				require.NotContains(t, wire, `"finish_reason":"content_filter"`)
			}
		})
	}
}

func TestZCodeHeaderBackoffRouting(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	svc, accounts := strictPriorityTestService()
	svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true", "true")
	group := strictPriorityTestGroup
	const model = "gpt-6.1-sol"
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	request.Header.Set("User-Agent", "ZCode/4.2.0")
	route := func(size int, body string) context.Context {
		return WithZCodeChatRouting(WithOpenAIRouteBudget(context.Background(), time.Now(), size), request, []byte(body))
	}
	chat := func() context.Context { return route(12, `{"stream":true}`) }
	selectID := func(ctx context.Context, excluded map[int64]struct{}, want int64) {
		sel, _, err := svc.SelectAccountWithScheduler(ctx, &group, "", "", model, excluded, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		require.NotNil(t, sel)
		if sel.ReleaseFunc != nil {
			defer sel.ReleaseFunc()
		}
		require.Equal(t, want, sel.Account.ID)
	}
	primary := &accounts[0]
	actual := canonicalOpenAIAccountSchedulingModel(primary, model)
	selectID(chat(), nil, primary.ID)
	svc.ObserveOpenAIRouteResult(chat(), primary, actual, ErrChatContentPolicy)
	selectID(chat(), nil, primary.ID)
	svc.ObserveOpenAIRouteResult(chat(), primary, actual, &UpstreamFailoverError{Reason: openAIHeaderTimeoutReason})
	svc.ObserveOpenAIRouteResult(chat(), primary, actual, nil)
	selectID(chat(), nil, accounts[1].ID)
	selectID(chat(), map[int64]struct{}{accounts[1].ID: {}, accounts[2].ID: {}}, primary.ID)
	selectID(route(6<<20, `{}`), nil, primary.ID)
	selectID(route(10, `{"previous_response_id":"resp_1"}`), nil, primary.ID)
	selectID(WithOpenAIRouteBudget(context.Background(), time.Now(), 10), nil, primary.ID)
	hints := svc.zcodeTimeoutState(chat())
	require.False(t, hints.isBlocked(primary.ID, actual, time.Now().Add(zcodeHeaderBackoff+time.Second)))
	require.False(t, hints.isBlocked(primary.ID, "another-model", time.Now()))
	require.Nil(t, svc.zcodeTimeoutState(WithAccountFinalFallbackAttempt(chat(), NewAccountFinalFallbackState(), &Group{ID: 1}, true)))
}
