//go:build unit

package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelCheckSVGStream(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><title>鹈鹕</title><circle r="20"><animate attributeName="cx" values="0;200;0" dur="3s" repeatCount="indefinite"/></circle></svg>`
	const completed = "event: response.completed\r\ndata: {\"response\":{\"status\":\"completed\",\"output\":[]}}\r\n\r\n"
	delta := fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%q}\n\n", svg)
	for _, tc := range []struct{ name, wire, protocol, reason string }{
		{"split", ": heartbeat\r\n\r\ndata: {\"type\":\"response.reasoning_text.delta\",\"delta\":\"ignore\"}\n\n" + delta + completed, "Responses", ""},
		{"snapshot", delta + fmt.Sprintf("data: {\"type\":\"response.output_text.done\",\"text\":%q}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"output_text\":%q}}\n\n", svg, svg), "Responses", ""},
		{"item", fmt.Sprintf("data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":%q}]}}\n\n", svg) + completed, "Responses", ""},
		{"done", fmt.Sprintf("event: response.output_text.done\ndata: {\"text\":%q}\n\n", svg) + completed, "Responses", ""},
		{"chat", fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\ndata: [DONE]", svg), "Chat", ""},
		{"messages", fmt.Sprintf("event: content_block_delta\ndata: {\"delta\":{\"type\":\"text_delta\",\"text\":%q}}\n\nevent: message_stop\ndata: {}\n\n", svg), "Messages", ""},
		{"no terminal", delta, "", "truncated"},
		{"short completed snapshot", delta + fmt.Sprintf("data: {\"type\":\"response.completed\",\"response\":{\"output_text\":%q}}\n\n", svg[:45]), "Responses", ""},
		{"unrelated snapshot", delta + "data: {\"type\":\"response.completed\",\"response\":{\"output_text\":\"<svg><g>\"}}\n\n", "", "truncated"},
		{"blocked snapshot", delta + "data: {\"type\":\"response.completed\",\"response\":{\"output_text\":\"<svg><script/></svg>\"}}\n\n", "", "previewBlocked"},
		{"incomplete", delta + "data: {\"type\":\"response.incomplete\"}\n\n" + completed, "", "truncated"},
		{"too short", delta + "data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\n", "", "truncated"},
		{"error", delta + "data: {\"error\":{\"code\":\"failed\"}}\n\n", "", "truncated"},
		{"refusal", delta + "data: {\"type\":\"response.refusal.done\"}\n\n", "", "refused"},
		{"invalid", delta + "data: not-json\n\n", "", "badResponse"},
		{"empty", completed, "", "emptyOutput"},
		{"unsafe", strings.Replace(delta, "<circle", "<script/><circle", 1) + completed, "", "previewBlocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &checkSVGStream{}
			w := &localMonitorResponse{animation: a, header: make(http.Header)}
			for _, b := range []byte(tc.wire) {
				_, err := w.Write([]byte{b})
				require.NoError(t, err)
			}
			require.True(t, a.started)
			require.Zero(t, w.body.Len())
			sample, art := a.result(false)
			require.Equal(t, tc.reason, sample.Reason)
			if tc.reason != "" {
				require.Empty(t, art)
				return
			}
			require.True(t, sample.Valid)
			require.Equal(t, tc.protocol, sample.Protocol)
			require.Equal(t, 1, strings.Count(art, "<svg"))
		})
	}
	for _, wire := range []string{strings.Repeat("a", checkSVGReplyLimit+1), strings.Repeat(fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%q}\n\n", strings.Repeat("a", 1<<20)), 3)} {
		var a checkSVGStream
		a.write([]byte(wire))
		sample, art := a.result(false)
		require.Equal(t, "tooLarge", sample.Reason)
		require.Empty(t, art)
	}
}

func TestModelCheckSVGLengthStop(t *testing.T) {
	const svg = `<svg><circle r="20"><animate attributeName="cx" values="1;2" dur="2s"/></circle></svg>`
	const limited = `"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}`
	const chatStop = "data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\n"
	chat := fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", svg)
	for _, tc := range []struct{ name, wire, reason string }{
		{"chat", chat + chatStop + "data: [DONE]\n\n", ""},
		{"empty", chatStop, "outputLimitEmpty"},
		{"partial", strings.Replace(chat, "</svg>", "", 1) + chatStop, "outputLimit"},
		{"messages", fmt.Sprintf("event: content_block_delta\ndata: {\"delta\":{\"type\":\"text_delta\",\"text\":%q}}\n\nevent: message_delta\ndata: {\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\n", svg), ""},
		{"responses", fmt.Sprintf(`data: {"type":"response.incomplete","response":{%s,"output":[{"type":"message","status":"incomplete","content":[{"type":"output_text","text":%q}]}]}}`, limited, svg), ""},
		{"filtered", chat + chatStop + `data: {"choices":[{"finish_reason":"content_filter"}]}`, "refused"},
		{"refused", chat + `data: {"choices":[{"finish_reason":"length","delta":{"refusal":"no"}}]}`, "refused"},
		{"failed", chat + chatStop + `data: {"error":{"type":"failed"}}`, "truncated"},
		{"unsafe", strings.Replace(chat, "<circle", "<script/><circle", 1) + chatStop, "previewBlocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stream checkSVGStream
			stream.write([]byte(tc.wire))
			s, art := stream.result(false)
			require.Equal(t, tc.reason, s.Reason)
			require.Equal(t, tc.reason == "", s.Valid)
			require.Equal(t, s.Valid, art != "")
			if s.Valid {
				require.NotEmpty(t, publicAnimation(art))
			}
		})
	}
	for _, tc := range []struct{ body, reason string }{
		{fmt.Sprintf(`{"choices":[{"finish_reason":"length","message":{"content":%q}}]}`, svg), ""},
		{fmt.Sprintf(`{%s,"output_text":%q}`, limited, svg), ""},
		{fmt.Sprintf(`{"stop_reason":"max_tokens","content":[{"type":"text","text":%q}]}`, svg), ""},
		{fmt.Sprintf(`{"status":"incomplete","output_text":%q}`, svg), "truncated"},
		{fmt.Sprintf(`{%s,"output_text":%q,"error":{"type":"failed"}}`, limited, svg), "truncated"},
		{fmt.Sprintf(`{"choices":[{"finish_reason":"length","message":{"refusal":"no","content":%q}}]}`, svg), "refused"},
		{`{"choices":[{"finish_reason":"length","message":{"content":"<svg><g>"}}]}`, "outputLimit"},
		{`{"choices":[{"finish_reason":"length","message":{"reasoning_content":"hidden"}}]}`, "outputLimitEmpty"},
	} {
		s, art := readCheckSample(strings.NewReader(tc.body), ModelCheckTarget{Kind: svgKind}, blindCheck{})
		require.Equal(t, tc.reason, s.Reason)
		require.Equal(t, tc.reason == "", s.Valid)
		require.Equal(t, s.Valid, art != "")
	}
}

func TestModelCheckMissingNativeEvidence(t *testing.T) {
	target := ModelCheckTarget{2, "gpt-test", fingerprintKind}
	r := ModelCheckReport{ModelCheckTarget: target, Valid: 3}
	for i := range 3 {
		calc := `"2"`
		if i == 2 {
			calc = "2"
		}
		answer := fmt.Sprintf(`{"tag":"a","calc":%s,"reverse":"b","phrase":"c"}`, calc)
		s, _ := readCheckSample(strings.NewReader(fmt.Sprintf(`{"model":"gpt-test","output_text":%q}`, answer)), target, blindCheck{tag: "a", number: "2", order: "b", phrase: "c"})
		require.True(t, s.Valid)
		r.Samples = append(r.Samples, s)
	}
	r.summarize(nil, true)
	require.Equal(t, &CheckIdentity{ShapeAgreement: 2, Reason: "missingFingerprint"}, r.Identity)
	require.Empty(t, r.Reference)
	require.Empty(t, r.Candidates)
	require.Equal(t, "unknown", r.Evidence[0].Verdict)
	require.Equal(t, "pass", r.Evidence[3].Verdict)
	r.Samples[0].signature = "private"
	r2 := ModelCheckReport{ModelCheckTarget: target, Valid: 3, Samples: r.Samples}
	r2.summarize(nil, true)
	require.Equal(t, "partialFingerprint", r2.Identity.Reason)
	b, err := json.Marshal(r2)
	require.NoError(t, err)
	require.NotContains(t, string(b), "private")
	require.NotContains(t, string(b), "tag=")
}
