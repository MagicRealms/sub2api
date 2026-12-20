package errorprivacy

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClientMessageValidation(t *testing.T) {
	for _, message := range []string{
		" DNS: https://provider.example/failure",
		"proxy 192.0.2.1:443",
		"proxy.codex.magicrealms.top",
		"codex.magicrealms.top.provider.example",
		"Bearer private-secret",
		"sk-synthetic-secret",
		"sharellm",
		"strings\u0000",
		strings.Repeat("字", MaxClientMessageRunes+1),
	} {
		_, err := NormalizeClientMessage(ServiceBusy, message)
		require.ErrorIs(t, err, ErrInvalidClientMessage, "%q", message)
	}
	got, err := NormalizeClientMessage(InsufficientBalance, " 请到 https://codex.magicrealms.top/purchase 充值。\r\n再试一次。 ")
	require.NoError(t, err)
	require.Equal(t, "请到 https://codex.magicrealms.top/purchase 充值。\n再试一次。", got)
	_, err = NormalizeClientMessage("arbitrary_upstream_value", "消息")
	require.ErrorIs(t, err, ErrUnknownClientReason)
}

func TestConfiguredPublicMessagesPreserveProtocolAndProvenance(t *testing.T) {
	lookup := MessageLookup(func(reason ClientReason) string {
		return map[ClientReason]string{
			InsufficientBalance:         "请补充余额。",
			GenericFailure:              "本站暂时无法处理，请稍后再试。",
			PreviousResponseUnavailable: "请开一个新会话。",
		}[reason]
	})
	raw := []byte(`{"error":{"code":"INSUFFICIENT_BALANCE","type":"billing_error","message":"original diagnostic","reason":"INSUFFICIENT_BALANCE","message_customized":true},"request_id":"site-trace"}`)
	projected, _ := JSONWithMessages(raw, true, ClientFailure{reason: InsufficientBalance}, lookup)
	require.Contains(t, string(projected), "请补充余额。")
	require.Equal(t, "billing_error", gjson.GetBytes(projected, "error.type").String())
	require.Equal(t, "INSUFFICIENT_BALANCE", gjson.GetBytes(projected, "error.code").String())
	require.Equal(t, "site-trace", gjson.GetBytes(projected, "request_id").String())
	require.True(t, gjson.GetBytes(projected, "error.message_customized").Bool())
	require.NotContains(t, string(projected), "original diagnostic")

	projected, _ = JSONWithMessages(raw, true, ClientFailure{}, lookup)
	require.NotContains(t, string(projected), "请补充余额。")
	require.Equal(t, string(GenericFailure), gjson.GetBytes(projected, "error.reason").String())
	require.Contains(t, string(projected), "本站暂时无法处理")

	event := "event: response.failed\ndata: " +
		`{"type":"response.failed","sequence_number":4,"response":{"id":"resp_test","status":"failed","error":{"code":"previous_response_not_found","message":"https://provider.example previous_response_id not found"}}}` + "\n\n"
	stream := string(SSEWithMessages([]byte(event), true, nil, ClientFailure{}, lookup))
	require.Contains(t, stream, "event: response.failed")
	require.Contains(t, stream, `"output":[]`)
	require.Contains(t, stream, `"sequence_number":4`)
	require.Contains(t, stream, "请开一个新会话。")
	require.Contains(t, stream, "previous_response_id not found")
	require.NotContains(t, stream, "provider.example")

	var projector Projector
	frame, _ := projector.JSONWithMessages([]byte(`{"type":"error","code":"previous_response_not_found","message":"previous_response_id not found"}`), true, lookup)
	require.Contains(t, string(frame), "请开一个新会话。")
	require.Equal(t, "previous_response_not_found", gjson.GetBytes(frame, "code").String())
}

func TestConfiguredCloseMessageFitsAndKeepsRecoveryPhrase(t *testing.T) {
	ctx := WithMessageLookup(context.Background(), func(_ context.Context, _ ClientReason) string {
		return strings.Repeat("中文", MaxClientMessageRunes/2)
	})
	got := ConfiguredCloseReason(ctx, ContextTooLong, "old")
	require.True(t, utf8.ValidString(got))
	require.LessOrEqual(t, len(got), 120)
	require.Contains(t, got, "context_length_exceeded: prompt is too long")
}

func TestDuplicateToolCallCloseReason(t *testing.T) {
	const internal = "conflicting duplicate tool call_id"
	message := ConfiguredCloseReason(t.Context(), DuplicateToolCall, internal)
	require.Equal(t, Site+"："+publicErrors[DuplicateToolCall].message, message)
	require.LessOrEqual(t, len(message), 120)
	require.Contains(t, message, "保留对话")
	custom := WithMessageLookup(t.Context(), func(context.Context, ClientReason) string { return "核对结果" })
	require.Equal(t, "核对结果", ConfiguredCloseReason(custom, DuplicateToolCall, internal))
}
