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

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	historyRejection = `{"error":{"type":"invalid_request","code":"invalid_request","param":"","message":"请求未完成。 request_id: example 上游说明：The encrypted content for item amsg_demo-1 could not be verified. Reason: encrypted content hydration failed: Encrypted content could not be decrypted or parsed."}}`
	historyItem      = `{"type":"agent_message","id":"amsg_demo-1","author":"/root","recipient":"/root/worker","content":[{"type":"input_text","text":"visible"},{"type":"encrypted_content","encrypted_content":"opaque"},{"type":"input_text","text":"suffix"}]}`
	historyUser      = `{"role":"user","content":[{"type":"input_text","text":"continue"}]}`
	historyCall      = `{"type":"function_call","name":"read","call_id":"call_1","arguments":"{}"}`
	historyOutput    = `{"type":"function_call_output","call_id":"call_1","output":[{"type":"input_text","text":"first"},{"type":"input_text","text":"second"}]}`
	historyBody      = `{"model":"gpt-5","stream":false,"store":false,"input":[` + historyUser + `,` + historyItem + `,` + historyCall + `,` + historyOutput + `]}`
)

func TestAgentHistoryRejectedEnvelope(t *testing.T) {
	for _, code := range []string{"invalid_request", "invalid_encrypted_content", "thinking_signature_invalid"} {
		require.Equal(t, "amsg_demo-1", rejectedAgentHistoryID(400, []byte(strings.ReplaceAll(historyRejection, "invalid_request", code))))
	}
	require.Empty(t, rejectedAgentHistoryID(502, []byte(historyRejection)))
	for _, s := range []string{
		"{}", historyRejection + "bad",
		strings.ReplaceAll(historyRejection, "amsg_", "rs_"),
		strings.ReplaceAll(historyRejection, "example", "amsg_second"),
		strings.ReplaceAll(historyRejection, "hydration failed", "unavailable"),
		strings.ReplaceAll(historyRejection, "invalid_request", "content_policy"),
		strings.ReplaceAll(historyRejection, "example", "safety policy"),
		`{"usage":{"input_tokens":7},` + historyRejection[1:],
		`{"response":{},` + historyRejection[1:],
		`{"output":[],` + historyRejection[1:],
		`{"error":{},` + historyRejection[1:],
	} {
		require.Empty(t, rejectedAgentHistoryID(400, []byte(s)))
	}
}

func TestAgentHistoryPreservesInput(t *testing.T) {
	other := strings.ReplaceAll(historyItem, "demo-1", "another")
	const preceding = `{"type":"reasoning","encrypted_content":"keep-reasoning","id":"rs_1"},{"type":"compaction","encrypted_content":"keep-summary"}`
	const lead = `  {"metadata":{"number":9007199254740993},"input":[`
	for _, tail := range []string{historyUser, historyCall + "," + historyOutput} {
		for _, opaque := range []bool{false, true} {
			item := historyItem
			if opaque {
				item = `{"type":"agent_message","id":"amsg_demo-1","content":[{"type":"encrypted_content","encrypted_content":"opaque"}]}`
			}
			body := lead + preceding + "," + other + "," + historyUser + "," + item + "," + tail + `],"stream":true} `
			buf := []byte(body)
			out, hashes := recoverAgentHistory(context.Background(), buf, "amsg_demo-1", nil)
			require.Equal(t, body, string(buf))
			require.Equal(t, []string{openAIEncryptedContentDigest(item)}, hashes)
			visible := strings.Replace(item, `,{"type":"encrypted_content","encrypted_content":"opaque"}`, "", 1) + ","
			if opaque {
				visible = ""
			}
			expected := strings.Replace(body, item+",", visible, 1)
			require.Equal(t, expected, string(out))
			require.True(t, gjson.ValidBytes(out))
			again, _ := recoverAgentHistory(context.Background(), out, "amsg_demo-1", nil)
			require.Nil(t, again)
		}
	}
}

func TestAgentHistoryProtectsCurrentOrAmbiguousItems(t *testing.T) {
	for _, input := range []string{
		historyItem, historyUser + "," + historyItem, historyItem + "," + historyCall,
		historyItem + `,{"role":"user","content":" "}`,
		historyItem + `,{"role":"system","content":"keep"}`,
		historyItem + `,{"type":"item_reference","id":"amsg_demo-1"},` + historyUser,
		historyItem + `,{"item_id":"amsg_demo-1"},` + historyUser,
		historyItem + "," + historyItem + "," + historyUser,
		strings.Replace(historyItem, `"author"`, `"role":"user","author"`, 1) + "," + historyUser,
		strings.Replace(historyItem, `"author"`, `"status":"in_progress","author"`, 1) + "," + historyUser,
		strings.Replace(historyItem, `"author"`, `"id":"other","author"`, 1) + "," + historyUser,
		strings.Replace(historyItem, `"type":"input_text"`, `"type":"image"`, 1) + "," + historyUser,
		strings.Replace(historyItem, `"opaque"`, `"opaque","text":"extra"`, 1) + "," + historyUser,
		strings.Replace(historyItem, "agent_message", "message", 1) + "," + historyUser,
		strings.Replace(historyItem, "demo-1", "other", 1) + "," + historyUser,
	} {
		out, _ := recoverAgentHistory(context.Background(), []byte(`{"input":[`+input+`]}`), "amsg_demo-1", nil)
		require.Nil(t, out, input)
	}
	for _, extra := range []string{`"store":true`, `"conversation":"c_1"`, `"previous_response_id":"resp_1"`, `"background":true`, `"input":[]`} {
		out, _ := recoverAgentHistory(context.Background(), []byte(`{`+extra+`,"input":[`+historyItem+","+historyUser+`]}`), "amsg_demo-1", nil)
		require.Nil(t, out)
	}
}

func newAgentHistoryTestContext(session string, key, group int64) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("session-id", session)
	c.Set("api_key", &APIKey{ID: key, GroupID: &group})
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	return c
}

func TestAgentHistoryHTTPAndScopedReplay(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		response := func(status int, body string) *http.Response {
			return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
		}
		const success = `{"id":"resp_ok","usage":{"input_tokens":7,"output_tokens":3},"output":[]}`
		upstream := &httpUpstreamRecorder{responses: []*http.Response{response(400, historyRejection), response(200, success), response(200, success)}}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		account := &Account{ID: 4, Name: "a", Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Concurrency: 1, Credentials: map[string]any{"api_key": "test", "base_url": "https://example.com"}, Extra: map[string]any{"use_responses_api": true, "openai_passthrough": passthrough}}
		for range 2 {
			c := newAgentHistoryTestContext("s", 2, 3)
			result, err := svc.Forward(context.Background(), c, account, []byte(historyBody))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, 7, result.Usage.InputTokens)
			require.Equal(t, passthrough, c.GetBool("openai_passthrough"))
		}
		require.Len(t, upstream.bodies, 3)
		require.Contains(t, string(upstream.bodies[0]), "opaque")
		for _, b := range upstream.bodies[1:] {
			require.NotContains(t, string(b), "opaque")
			require.Equal(t, "suffix", gjson.GetBytes(b, "input.1.content.1.text").Str)
			require.JSONEq(t, historyOutput, gjson.GetBytes(b, "input.3").Raw)
		}
		for _, tc := range []struct {
			session        string
			key, group, id int64
			body           string
		}{
			{"", 2, 3, 4, historyBody}, {"s2", 2, 3, 4, historyBody}, {"s", 1, 3, 4, historyBody}, {"s", 2, 1, 4, historyBody}, {"s", 2, 3, 5, historyBody}, {"s", 2, 3, 4, strings.Replace(historyBody, "opaque", "different", 1)},
		} {
			h, buf := svc.prepareAgentHistory(context.Background(), newAgentHistoryTestContext(tc.session, tc.key, tc.group), &Account{ID: tc.id, Platform: PlatformOpenAI}, []byte(tc.body))
			h.close()
			require.Equal(t, tc.body, string(buf))
		}
	}
}

func TestAgentHistoryRetryGuard(t *testing.T) {
	for _, tc := range []string{"cancel", "committed", "written", "billed", "memory", "audit", "deadline", "budget", "once"} {
		t.Run(tc, func(t *testing.T) {
			c := newAgentHistoryTestContext("", 1, 2)
			ctx := WithAPIKeyGroupRoute(context.Background(), 1, nil, nil)
			buf := []byte(historyBody)
			g := newOpenAIResponsesRejectedFieldRetryState(buf)
			switch tc {
			case "cancel":
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				c.Request = c.Request.WithContext(canceled)
			case "committed":
				c.Set(ResponseCommittedKey, true)
			case "written":
				_, _ = c.Writer.WriteString("text")
			case "billed":
				MarkAPIKeyGroupRouteBilled(ctx)
			case "audit":
				MarkAPIKeyGroupRouteAuditRejected(ctx)
			case "memory":
				small, release := httputil.WithRequestBodyMemoryBudget(ctx, httputil.NewBodyMemoryBudget(1))
				defer release()
				ctx = small
			case "deadline":
				ctx = WithOpenAIRouteBudget(ctx, time.Now().Add(-time.Hour), len(buf))
			case "budget":
				g.budget.attempts = maxOpenAIResponsesRejectedFieldRetries
			}
			h, _ := (&OpenAIGatewayService{}).prepareAgentHistory(ctx, c, &Account{ID: 9, Platform: PlatformOpenAI}, buf)
			defer h.close()
			if tc == "once" {
				require.NotNil(t, h.retry(c, buf, "amsg_demo-1", g))
				g = newOpenAIResponsesRejectedFieldRetryState(buf)
			}
			require.Nil(t, h.retry(c, buf, "amsg_demo-1", g))
		})
	}
}
