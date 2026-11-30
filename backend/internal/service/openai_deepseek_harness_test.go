//go:build unit

package service

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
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

func TestDeepSeekHarnessNormalizersKeepExplicitLimitsAndFailures(t *testing.T) {
	maxTokens := 512
	loose, strict := false, true
	request := &apicompat.ChatCompletionsRequest{
		MaxCompletionTokens: &maxTokens,
		Tools: []apicompat.ChatTool{
			{Function: &apicompat.ChatFunction{Name: "lookup", Strict: &loose}},
			{Function: &apicompat.ChatFunction{Name: "read", Strict: &strict}},
		},
	}
	normalizeDeepSeekHarnessChatRequest(request, &Account{Platform: PlatformDeepseek})
	require.Nil(t, request.MaxCompletionTokens)
	require.Equal(t, 512, *request.MaxTokens)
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
