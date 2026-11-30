//go:build unit

package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestDeepSeekHarnessNativeResponsesAcceptsLegacyCompletedEvent(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, harness := range []bool{false, true} {
			t.Run(fmt.Sprintf("passthrough=%t harness=%t", passthrough, harness), func(t *testing.T) {
				r := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(r)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				if harness {
					c.Request.Header.Set("User-Agent", "deepseek-harness/0.2.3-alpha.3")
				}
				resp := &http.Response{
					StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
					Body: io.NopCloser(strings.NewReader(
						"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Note found.\"}\n\n" +
							"event: response.done\ndata:{\"response\":{\"id\":\"resp_note\",\"status\":\"completed\",\"error\":null,\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n",
					)),
				}
				s := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
				account := newOpenAIImageGenerationControlTestAccount()
				if passthrough {
					result, err := s.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.4", "gpt-5.4")
					require.NoError(t, err)
					require.Equal(t, 2, result.usage.OutputTokens)
				} else {
					result, err := s.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.4", "gpt-5.4")
					require.NoError(t, err)
					require.Equal(t, 2, result.usage.OutputTokens)
				}
				require.Contains(t, r.Body.String(), "Note found.")
				if harness {
					require.Contains(t, r.Body.String(), `"type":"response.completed"`)
				} else {
					require.NotContains(t, r.Body.String(), `"type":"response.completed"`)
				}
			})
		}
	}
}

func TestForwardAsChatCompletions_DeepSeekHarnessDesktop(t *testing.T) {
	const harnessAgent = "deepseek-harness/0.2.3-alpha.3 (+https://github.com/deepseek-ai/deepseek-harness) dsh-profile/desktop"
	for _, tc := range []struct {
		name, platform, baseURL, userAgent string
		normalized                         bool
	}{
		{"DeepSeek group", PlatformDeepseek, "https://api.deepseek.com", harnessAgent, true},
		{"mapped account", PlatformOpenAI, "https://api.deepseek.com", harnessAgent, true},
		{"other Chat provider", PlatformOpenAI, "https://upstream.example", harnessAgent, false},
		{"other client", PlatformDeepseek, "https://api.deepseek.com", "another-client/1.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"configured-model","stream":true,"store":false,"max_completion_tokens":4096,"max_tokens":2048,"thinking":{"type":"enabled"},"reasoning_effort":"high","messages":[` +
				`{"role":"developer","content":"Use the supplied notes."},{"role":"user","content":"Read the note."},` +
				`{"role":"assistant","content":null,"reasoning_content":"Read the note first.","tool_calls":[{"id":"call_note","type":"function","function":{"name":"read_note","arguments":"{}"}}]},` +
				`{"role":"tool","tool_call_id":"call_note","content":"Example note."}],"tools":[{"type":"function","function":{"name":"read_note","parameters":{"type":"object"}}}]}`)
			original := bytes.Clone(body)
			account := rawChatCompletionsTestAccount()
			account.Platform = tc.platform
			account.Credentials["base_url"] = tc.baseURL
			account.Credentials["api_protocol"] = APIProtocolChatCompletions
			account.Extra = map[string]any{openai_compat.ExtraKeyResponsesSupported: false}
			upstream := &chatRoleContractUpstream{strict: tc.baseURL == "https://api.deepseek.com"}
			s := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			c.Request.Header.Set("User-Agent", tc.userAgent)
			result, err := s.ForwardAsChatCompletions(c.Request.Context(), c, account, body, "", "")
			require.NoError(t, err)
			require.Equal(t, 1, result.Usage.OutputTokens)
			require.Contains(t, w.Body.String(), "[DONE]")
			require.Equal(t, original, body)
			if tc.normalized {
				require.Equal(t, int64(4096), gjson.GetBytes(upstream.lastBody, "max_tokens").Int())
				require.False(t, gjson.GetBytes(upstream.lastBody, "max_completion_tokens").Exists())
				require.False(t, gjson.GetBytes(upstream.lastBody, "store").Exists())
				require.Equal(t, "system", gjson.GetBytes(upstream.lastBody, "messages.0.role").String())
			} else {
				require.Equal(t, int64(2048), gjson.GetBytes(upstream.lastBody, "max_tokens").Int())
				require.Equal(t, int64(4096), gjson.GetBytes(upstream.lastBody, "max_completion_tokens").Int())
				require.Equal(t, gjson.False, gjson.GetBytes(upstream.lastBody, "store").Type)
			}
			require.Equal(t, "enabled", gjson.GetBytes(upstream.lastBody, "thinking.type").String())
			require.Equal(t, "high", gjson.GetBytes(upstream.lastBody, "reasoning_effort").String())
			require.Equal(t, "Read the note first.", gjson.GetBytes(upstream.lastBody, "messages.2.reasoning_content").String())
			require.Equal(t, "call_note", gjson.GetBytes(upstream.lastBody, "messages.3.tool_call_id").String())
		})
	}
}

func TestDeepSeekHarnessChatBodyPreservesExplicitValues(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"max_tokens":512,"thinking":{"type":"disabled"}}`, `{"max_tokens":512,"thinking":{"type":"disabled"}}`},
		{`{"max_completion_tokens":null,"max_tokens":512,"store":true}`, `{"max_tokens":512,"store":true}`},
		{`{"max_completion_tokens":0}`, `{"max_tokens":0}`},
	} {
		normalized, err := normalizeDeepSeekHarnessChatBody([]byte(tc.input))
		require.NoError(t, err)
		require.JSONEq(t, tc.want, string(normalized))
	}
}

func TestForwardResponses_DeepSeekHarnessKeepsOutputLimitOnChatFallback(t *testing.T) {
	body := []byte(`{"model":"deepseek-chat","max_output_tokens":4096,"input":"Summarize this note."}`)
	c := newDeepSeekChatFallbackContext(t, body)
	c.Request.Header.Set("User-Agent", "deepseek-harness/0.2.3-alpha.3 dsh-profile/desktop")
	upstream := newOKChatCompletionsUpstream("req_harness_chat_fallback", deepSeekChatFallbackOKBody)
	s := &OpenAIGatewayService{cfg: deepSeekChatFallbackTestConfig(), httpUpstream: upstream}
	result, err := s.Forward(c.Request.Context(), c, openaiPlatformDeepSeekAccount(), body)
	require.NoError(t, err)
	require.Equal(t, 2, result.Usage.OutputTokens)
	require.Equal(t, int64(4096), gjson.GetBytes(upstream.lastBody, "max_tokens").Int())
	require.False(t, gjson.GetBytes(upstream.lastBody, "max_completion_tokens").Exists())
}

func TestDeepSeekHarnessNormalizersKeepExplicitStrictModeAndFailures(t *testing.T) {
	loose, strict := false, true
	request := &apicompat.ChatCompletionsRequest{
		Tools: []apicompat.ChatTool{
			{Function: &apicompat.ChatFunction{Name: "lookup", Strict: &loose}},
			{Function: &apicompat.ChatFunction{Name: "read", Strict: &strict}},
		},
	}
	normalizeDeepSeekHarnessChatTools(request)
	require.Nil(t, request.Tools[0].Function.Strict)
	require.True(t, *request.Tools[1].Function.Strict)

	for _, payload := range []string{
		`{"type":"response.done","response":{"status":"incomplete"}}`,
		`{"type":"response.done","response":{"status":"completed","error":{"code":"server_error"}}}`,
		`{"type":"response.done","response":{"status":"completed","incomplete_details":{"reason":"max_output_tokens"}}}`,
	} {
		normalized, changed := normalizeDeepSeekHarnessResponsesDone([]byte(payload))
		require.False(t, changed)
		require.Equal(t, payload, string(normalized))
	}
}
