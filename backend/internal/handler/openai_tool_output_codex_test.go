//go:build unit

package handler

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func withReplayFields(item, fields string) string {
	return "{" + fields + "," + item[1:]
}

const (
	codexTurnStamp = `"internal_chat_message_metadata_passthrough":{"turn_id":"private-turn","create_time":123.125}`
	codexCallStamp = `"namespace":"testing","id":"fc_example",` + codexTurnStamp
	codexSynthetic = `"id":"fco_65ec4215-c9c8-530e-805b-9e9c429d7384"`
)

func TestToolOutputReplayCodexHistoryStamps(t *testing.T) {
	call := withReplayFields(historyCall, codexCallStamp)
	stamped := withReplayFields(historyOutput, `"namespace":"testing",`+codexTurnStamp)
	newer := strings.Replace(stamped, "123.125", "404.5", 1)
	for _, other := range []string{historyOutput, newer, withReplayFields(historyOutput, codexTurnStamp), withReplayFields(historyOutput, `"internal_chat_message_metadata_passthrough":{"create_time":0}`)} {
		body := historyRequest(call, stamped, other, historyTurn)
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Equal(t, historyRequest(call, stamped, historyTurn), got)
		ws, err := normalizeWSToolHistory(body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, got, ws)
	}
	a := withReplayFields(replayResult(replayPreview), codexTurnStamp)
	b := withReplayFields(replayResult(replayFull), strings.Replace(codexTurnStamp, "123.125", "404.5", 1))
	exec := withReplayFields(replayExec, codexCallStamp)
	got, err := normalizeWSToolHistory(historyRequest(exec, a, b), zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, historyRequest(exec, b), got)
}

func TestToolOutputReplayCodexRecoveredPlaceholder(t *testing.T) {
	// UUID fixtures were generated independently from the Codex namespace
	// and each output kind + the source item ID, never from the call_id.
	call := withReplayFields(historyCall, codexCallStamp)
	placeholder := withReplayFields(replayResult("aborted"), codexSynthetic)
	result := withReplayFields(historyOutput, `"id":"result_id",`+codexTurnStamp)
	for _, tc := range [][3]string{
		{call, placeholder, result},
		{withReplayFields(`{"type":"custom_tool_call","name":"patch","call_id":"call_x","input":"x"}`, codexCallStamp), withReplayFields(`{"type":"custom_tool_call_output","call_id":"call_x","output":"aborted"}`, `"id":"ctco_f9bbb7e7-9f43-5e5e-8d30-c619ec1ed682"`), strings.Replace(result, "function_call", "custom_tool_call", 1)},
	} {
		body := historyRequest(tc[0], tc[1], tc[2], historyTurn)
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Equal(t, historyRequest(tc[0], tc[2], historyTurn), got)
		ws, err := normalizeWSToolHistory(body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, got, ws)
	}
	got, err := normalizeWSToolHistory(historyRequest(call, placeholder, result, historyNext), zap.NewNop())
	require.NoError(t, err)
	assertTextReportsPreserved(t, historyRequest(call, result, historyNext), got)
	for _, input := range [][]byte{
		historyRequest(call, replayResult("aborted"), result),
		historyRequest(call, strings.Replace(placeholder, "530e", "530f", 1), result),
		historyRequest(call, strings.Replace(placeholder, "aborted", "aborted before dispatch", 1), result),
		historyRequest(call, placeholder, historyTurn, result),
		historyRequest(call, result, placeholder),
		historyRequest(call, withReplayFields(placeholder, `"status":"failed"`), result),
		historyRequest(call, placeholder, withReplayFields(result, `"is_error":true`)),
		historyRequest(call, placeholder, strings.Replace(result, "private-turn", "elsewhere", 1)),
		historyRequest(call, placeholder, withReplayFields(replayResult(""), `"id":"result_id"`)),
		historyRequest(call, placeholder, result, `{"type":"item_reference",`+codexSynthetic+`}`),
	} {
		before := string(input)
		got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
		require.NoError(t, err)
		if n == 0 {
			require.Equal(t, before, string(got))
		} else {
			// An unverified placeholder cannot replace or erase a report.
			assertTextReportsPreserved(t, input, got)
		}
	}
}

func TestToolOutputReplayCodexStampMismatch(t *testing.T) {
	call := withReplayFields(historyCall, codexCallStamp)
	first := withReplayFields(historyOutput, codexTurnStamp)
	for _, fields := range []string{
		`"namespace":"other"`,
		`"internal_chat_message_metadata_passthrough":{"turn_id":"unrelated","create_time":1}`,
		`"internal_chat_message_metadata_passthrough":{"create_time":{"exit":1}}`,
		`"internal_chat_message_metadata_passthrough":{"cell_id":"unrelated"}`,
		`"internal_chat_message_metadata_passthrough":{"executed_tool_calls":[]}`,
		`"internal_chat_message_metadata_passthrough":{"content_item_kinds":["private"]}`,
		`"internal_chat_message_metadata_passthrough":{"tool_calls_complete":false}`,
		`"internal_chat_message_metadata_passthrough":{"private":"private"}`,
		`"metadata":{"create_time":1}`,
	} {
		core, logs := observer.New(zap.InfoLevel)
		body := historyRequest(call, first, withReplayFields(historyNext, fields))
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.New(core))
		require.NoError(t, err)
		require.Zero(t, n)
		require.Equal(t, body, got)
		require.Len(t, logs.All(), 1)
		detail := logs.All()[0].ContextMap()
		require.Equal(t, "metadata", detail["output_difference"])
		require.Equal(t, "different", detail["text_relation"])
		require.Equal(t, int64(8), detail["output_bytes_delta"])
		require.Contains(t, []string{"codex_scope", "codex_turn", "codex_metadata", "result_metadata"}, detail["metadata_difference"])
		require.NotContains(t, logs.All()[0].Message, "private")
		for _, output := range []string{historyNext, historyOutput} {
			input := historyRequest(call, first, withReplayFields(output, fields))
			ws, err := normalizeWSToolHistory(input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, input, ws)
		}
	}
}

func TestToolOutputReplayCodexOrderedReports(t *testing.T) {
	call := withReplayFields(historyCall, codexCallStamp)
	a := withReplayFields(replayResult("one\n\"💬"), `"id":"result_1",`+strings.Replace(codexTurnStamp, "123.125", "123.25", 1))
	b := withReplayFields(replayResult("two\nEND"), `"id":"result_2",`+strings.Replace(codexTurnStamp, "123.125", "123.375", 1))
	want := strings.Replace(a, `"output":"one\n\"💬"`, `"output":[{"type":"input_text","text":"one\n\"💬"},{"type":"input_text","text":"two\nEND"}]`, 1)
	require.NotEqual(t, want, a)
	input := historyRequest(historyTurn, call, a, b, historyTurn)
	before := string(input)
	got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, before, string(input))
	require.Equal(t, historyRequest(historyTurn, call, want, historyTurn), got)
	ws, err := normalizeWSToolHistory(input, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, got, ws)
	again, n, err := normalizeResponsesToolHistory(t.Context(), got, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, got, again)
	require.Zero(t, n)
	for _, input := range [][]byte{
		historyRequest(historyCall, a, b),
		historyRequest(call, b, a),
		historyRequest(call, a, strings.Replace(b, "result_2", "result_1", 1)),
		historyRequest(call, a, strings.Replace(b, "123.375", "123.25", 1)),
		historyRequest(call, a, strings.Replace(b, "two", "Chunk ID: 000000", 1)),
		historyRequest(call, a, strings.Replace(b, "two", "Exit code: 1", 1)),
		historyRequest(call, a, strings.Replace(b, "two", "aborted", 1)),
		historyRequest(call, a, b, historyNext),
	} {
		got, err := normalizeWSToolHistory(input, zap.NewNop())
		require.NoError(t, err)
		assertTextReportsPreserved(t, input, got)
	}
	for _, bad := range [][]byte{
		historyRequest(call, a, historyTurn, b),
		historyRequest(call, a, strings.Replace(b, "private-turn", "unrelated", 1)),
		historyRequest(call, a, withReplayFields(b, `"status":"failed"`)),
		historyRequest(call, a, withReplayFields(b, `"exit_code":0`)),
		historyRequest(call, a, b, `{"type":"item_reference","id":"result_2"}`),
		historyRequest(historyPair, call, a, b),
		historyRequest(call, a, b, strings.ReplaceAll(historyPair+","+historyTurn+","+historyNext, "call_x", "call_b")),
	} {
		before := string(bad)
		got, n, err := normalizeResponsesToolHistory(t.Context(), bad, zap.NewNop())
		require.NoError(t, err)
		require.Zero(t, n)
		require.Equal(t, before, string(got))
	}
}
