package service

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestZCodeChatTail(t *testing.T) {
	const created = `{"type":"response.created","response":{"id":"resp_test","status":"in_progress","output":[]}}`
	const text = `{"type":"response.output_text.delta","delta":"hello"}`
	const textDone = `{"type":"response.output_text.done","text":"hello"}`
	const partDone = `{"type":"response.content_part.done","part":{"type":"output_text","text":"hello"}}`
	const itemDone = `{"type":"response.output_item.done","item":{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello"}]}}`
	const status = `{"response":{"id":"resp_test","status":"completed","output":[],"usage":{"input_tokens":7,"output_tokens":2}}}`
	const stop = `{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
	const usage = `{"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`
	const add = `{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":""}}`
	const args = `{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{"}`
	const argsDone = `{"type":"response.function_call_arguments.done","output_index":1,"arguments":"{}"}`
	const toolDone = `{"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","status":"completed","arguments":"{}"}}`
	const toolFinish = `{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`
	const done = "[DONE]"
	second := func(data string) string {
		return strings.NewReplacer(`"output_index":1`, `"output_index":2`, "fc_1", "fc_2", "call_1", "call_2").Replace(data)
	}
	for _, test := range []struct {
		name   string
		frames []string
		finish string
	}{
		{"text and metadata", []string{text, textDone, `{"type":"response.metadata","metadata":{"id":"test"}}`, done}, "stop"},
		{"all text events", []string{text, textDone, partDone, itemDone, done}, "stop"},
		{"completed message only", []string{text, itemDone, done}, "stop"},
		{"anonymous snapshot", []string{text, status, done}, "stop"},
		{"flat response", []string{text, `{"object":"response","id":"resp_test","status":"completed","output":[]}`, done}, "stop"},
		{"chat final and usage", []string{text, stop, usage, done}, "stop"},
		{"joined sentinel", []string{text, stop + "\ndata: [DONE]"}, "stop"},
		{"named item", []string{text, "event: response.output_item.done\ndata: " + strings.Replace(itemDone, `"type":"response.output_item.done",`, "", 1), done}, "stop"},
		{"parallel tools", []string{add, second(add), args, second(argsDone), argsDone, toolDone, second(toolDone), usage, done}, "tool_calls"},
		{"tool finish", []string{add, args, argsDone, toolFinish, done}, "tool_calls"},
		{"tool and text", []string{text, textDone, add, argsDone, toolDone, done}, "tool_calls"},
		{"standard remains authoritative", []string{text, `{"type":"response.completed","response":{"status":"completed"}}`, done}, "stop"},
		{"other client", []string{text, textDone, done}, ""},
		{"partial", []string{text, done}, ""},
		{"unknown", []string{text, `{"type":"secret_event","status":"private","text":"secret_data"}`, done}, ""},
		{"metadata alone", []string{text, `{"type":"response.metadata"}`, done}, ""},
		{"usage alone", []string{text, usage, done}, ""},
		{"mismatched text", []string{text, strings.Replace(textDone, "hello", "hello world", 1), done}, ""},
		{"mismatched id", []string{text, strings.Replace(status, "resp_test", "resp_2", 1), done}, ""},
		{"mismatched message", []string{text, textDone, strings.Replace(itemDone, "hello", "oops", 1), done}, ""},
		{"unfinished next part", []string{text, textDone, text, done}, ""},
		{"missing sentinel", []string{text, textDone}, ""},
		{"no text after reasoning", []string{`{"type":"response.reasoning_text.delta","delta":"hello"}`, stop, done}, ""},
		{"malformed", []string{text, "invalid", textDone, done}, ""},
		{"named error", []string{text, textDone, "event: error\ndata: [DONE]"}, ""},
		{"error after proof", []string{text, textDone, `{"type":"response.metadata","error":{"code":"secret_data"}}`, done}, ""},
		{"incomplete", []string{text, textDone, `{"response":{"status":"incomplete"}}`, done}, ""},
		{"untrusted finish", []string{text, strings.Replace(stop, "stop", "secret_data", 1), done}, ""},
		{"finish with more content", []string{text, strings.Replace(stop, "{}", `{"content":"world"}`, 1), done}, ""},
		{"conflicting finish", []string{text, textDone, strings.Replace(stop, "stop", "length", 1), done}, ""},
		{"partial tool", []string{add, args, toolFinish, done}, ""},
		{"unclosed tool", []string{text, textDone, add, argsDone, done}, ""},
		{"missing parallel tool", []string{add, second(add), argsDone, toolDone, done}, ""},
		{"bad json", []string{add, strings.Replace(argsDone, "{}", "{", 1), toolFinish, done}, ""},
		{"different args", []string{add, argsDone, strings.Replace(toolDone, "{}", "{ }", 1), done}, ""},
		{"different call id", []string{add, argsDone, second(toolDone), done}, ""},
		{"wrong finish for tools", []string{add, argsDone, toolDone, stop, done}, ""},
		{"orphan arguments", []string{text, textDone, args, done}, ""},
		{"mixed fields", []string{text, textDone, `{"type":"response.metadata","delta":"unconverted"}`, done}, ""},
		{"duplicate status", []string{text, `{"response":{"status":"failed","status":"completed"}}`, done}, ""},
		{"duplicate message output", []string{text, `{"response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"hello"}]},{"type":"message","content":[{"type":"output_text","text":"hello"}]}]}}`, done}, ""},
		{"usage before zero", []string{text, textDone, usage, `{"type":"response.usage","usage":{"input_tokens":0,"output_tokens":0}}`, done}, "stop"},
		{"cancel after text", []string{text, textDone, `{"response":{"status":"cancelled"}}`, done}, ""},
		{"explicit unknown event after done", []string{text, textDone, `{"type":"secret_event"}`, done}, ""},
		{"missing close on second text", []string{text, textDone, `{"type":"response.output_text.delta","output_index":1,"delta":"partial"}`, done}, ""},
		{"custom tool", []string{
			`{"type":"response.output_item.added","item":{"type":"custom_tool_call","name":"write","call_id":"a"}}`,
			`{"type":"response.custom_tool_call_input.done","input":"example"}`,
			`{"type":"response.output_item.done","item":{"type":"custom_tool_call","name":"write","call_id":"a","input":"example"}}`, done}, "tool_calls"},
	} {
		for _, interval := range []int{0, 10} {
			t.Run(fmt.Sprintf("%s/keepalive=%d", test.name, interval), func(t *testing.T) {
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
				if test.name != "other client" {
					c.Request.Header.Set("User-Agent", "ZCode/4.2.0 ai-sdk/provider")
				}
				var stream strings.Builder
				for _, frame := range append([]string{created}, test.frames...) {
					if !strings.HasPrefix(frame, "event:") {
						stream.WriteString("data: ")
					}
					stream.WriteString(frame + "\n\n")
				}
				upstream := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream.String()))}
				cfg := structuredInputRetryTestConfig()
				cfg.Gateway.StreamKeepaliveInterval = interval
				gateway := &OpenAIGatewayService{cfg: cfg}
				result, err := gateway.handleChatStreamingResponse(upstream, c, structuredInputRetryTestAccount(), "model", "model", "model", time.Now(), 100, true)
				wire := recorder.Body.String()
				diagnostic := c.GetString(OpsUpstreamErrorMessageKey)
				require.NotNil(t, result)
				if test.finish == "" {
					require.ErrorIs(t, err, ErrOpenAIUpstreamStreamTruncated)
					require.NotContains(t, wire, "[DONE]")
					require.NotContains(t, wire, `"finish_reason":"`)
					require.Contains(t, diagnostic, "retry=false")
					require.NotContains(t, diagnostic, "private")
					require.NotContains(t, diagnostic, "secret")
					require.NotContains(t, diagnostic, "hello")
					if test.name == "unknown" {
						require.Contains(t, diagnostic, "tail=response.created,response.output_text.delta,other")
					}
					if test.name == "other client" {
						require.NotContains(t, diagnostic, "tail=")
					}
					return
				}
				require.NoError(t, err)
				require.Empty(t, diagnostic)
				require.Equal(t, 1, strings.Count(wire, `"finish_reason":"`+test.finish+`"`))
				require.Equal(t, 1, strings.Count(wire, "[DONE]"))
				require.True(t, strings.HasSuffix(wire, "data: [DONE]\n\n"))
				if test.frames[0] == text {
					require.Equal(t, 1, strings.Count(wire, "hello"))
				}
				if strings.Contains(stream.String(), `"usage"`) {
					require.Equal(t, 7, result.Usage.InputTokens)
					require.Equal(t, 2, result.Usage.OutputTokens)
					require.Equal(t, 1, strings.Count(wire, `"prompt_tokens":7`))
					require.Contains(t, wire, `"completion_tokens":2`)
				} else {
					require.Zero(t, result.Usage.InputTokens)
					require.NotContains(t, wire, `"usage":{`)
				}
			})
		}
	}
}
