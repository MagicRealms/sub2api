//go:build unit

package handler

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestToolOutputReplayKeepsFirstAndInterveningItems(t *testing.T) {
	const original = `{"type":"function_call_output","id":"original","call_id":"call_x","output":"first","created_at":1,"metadata":{"exit_code":0,"trace_id":"private"}}`
	const extra = `{"call_id":"call_x","type":"function_call_output","id":"another","status":"completed","name":"exec","output":[{"text":"fir\u0073t","type":"input_text"}],"metadata":{"duration_ms":123,"exit_code":0},"request_id":"private-2"}`
	other := strings.ReplaceAll(historyPair, "call_x", "call_b")
	input := historyRequest(historyCall, original, historyTurn, other, extra, extra, historyTurn, original)
	before := string(input)
	core, logs := observer.New(zap.InfoLevel)
	got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.New(core))
	require.NoError(t, err)
	require.Equal(t, 3, n)
	require.Equal(t, before, string(input))
	require.Equal(t, historyRequest(historyCall, original, historyTurn, other, historyTurn), got)
	entries := logs.All()
	require.Len(t, entries, 1)
	require.Equal(t, "openai.duplicate_tool_calls_removed", entries[0].Message)
	require.Equal(t, map[string]any{
		"items": int64(3), "separated_outputs": int64(2), "equivalent_outputs": int64(2),
	}, entries[0].ContextMap())
	ws, err := normalizeWSToolHistory(input, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, got, ws)
	again, n, err := normalizeResponsesToolHistory(t.Context(), got, zap.NewNop())
	require.NoError(t, err)
	require.Zero(t, n)
	require.Equal(t, got, again)
}

func TestToolOutputReplayEquivalentResults(t *testing.T) {
	const custom = `{"type":"custom_tool_call","name":"patch","call_id":"call_x","input":"a"}`
	const search = `{"type":"tool_search_call","call_id":"call_x","arguments":{}}`
	const tools = `{"type":"tool_search_output","call_id":"call_x","tools":[]}`
	large := strings.Replace(historyOutput, "first", strings.Repeat("x", toolItemComparisonLimit+1), 1)
	for _, tc := range []struct{ name, call, first, replay string }{
		{"exact separated", historyCall, historyOutput, historyOutput},
		{"custom empty", custom, `{"type":"custom_tool_call_output","call_id":"call_x","output":[{"type":"input_text","text":""}]}`,
			`{"type":"custom_tool_call_output","name":"patch","call_id":"call_x","output":"","status":"completed"}`},
		{"telemetry", historyCall, historyOutput, `{"type":"function_call_output","call_id":"call_x","output":"first","timestamp":5,"metadata":{"latency_ms":3,"completed_at":"now"}}`},
		{"structured", historyCall, `{"type":"function_call_output","call_id":"call_x","output":[{"a":1,"b":2}]}`,
			`{"call_id":"call_x","type":"function_call_output","output":[{"b":2,"a":1}]}`},
		{"search", search, tools, tools},
		{"large", historyCall, large, strings.Replace(large, `"output"`, `"timestamp":1,"output"`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeWSToolHistory(historyRequest(tc.call, tc.first, historyTurn, tc.replay), zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, historyRequest(tc.call, tc.first, historyTurn), got)
		})
	}
}

func TestToolOutputReplayOnlyMatchesLatestExecution(t *testing.T) {
	for _, result := range []string{historyNext, historyOutput} {
		base := historyRequest(historyPair, historyTurn, historyCall, result, historyTurn)
		want, err := normalizeWSToolHistory(base, zap.NewNop())
		require.NoError(t, err)
		replay := strings.Replace(result, `"output"`, `"status":"completed","output"`, 1)
		got, n, err := normalizeResponsesToolHistory(t.Context(), historyRequest(historyPair, historyTurn, historyOutput, historyTurn, historyCall, result, historyTurn, replay), zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, 4, n)
		items := gjson.GetBytes(got, "input").Array()
		require.Len(t, items, 7)
		require.Equal(t, gjson.GetBytes(want, "input.3").Raw, items[4].Raw)
		require.Equal(t, gjson.GetBytes(want, "input.4").Raw, items[5].Raw)
		require.NotEqual(t, "call_x", items[4].Get("call_id").Str)
	}
	// An old execution has the same ID and text, but the latest result is different.
	body := historyRequest(historyPair, historyCall, historyNext, historyTurn, historyOutput)
	got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
	require.ErrorIs(t, err, errConflictingToolCall)
	require.Zero(t, n)
	require.Equal(t, body, got)
}

func TestToolOutputReplayConflictsStayAtomicAndPrivate(t *testing.T) {
	add := func(fields string) string { return strings.Replace(historyOutput, `"output"`, fields+`,"output"`, 1) }
	output := func(value string) string { return strings.Replace(historyOutput, `"first"`, value, 1) }
	fields := make([]string, 130)
	for i := range fields {
		fields[i] = fmt.Sprintf(`"k%d":0`, i)
	}
	for _, tc := range []struct{ name, first, replay, detail string }{
		{"changed", historyOutput, historyNext, "content"},
		{"whitespace", historyOutput, output(`"first "`), "content"},
		{"annotations", historyOutput, output(`[{"text":"first","type":"input_text","extra":0}]`), "content"},
		{"multiple different", historyOutput, output(`[{"text":"first","type":"input_text"},{"text":" ","type":"input_text"}]`), "content"},
		{"no inferred separator", output(`"fir\nst"`), output(`[{"text":"fir","type":"input_text"},{"text":"st","type":"input_text"}]`), "content"},
		{"smuggled annotation", historyOutput, output(`[{"text":"first","type":"input_text"},{"text":"","type":"input_text","annotations":[]}]`), "content"},
		{"empty array", output(`""`), output(`[]`), "content"},
		{"unrecognized type", historyOutput, output(`[{"text":"first","type":"sensitive"}]`), "content"},
		{"attachment", historyOutput, output(`[{"text":"first","type":"input_text"},{"type":"input_image","image_url":"private"}]`), "content"},
		{"nested", output(`{"timestamp":1}`), output(`{"timestamp":2}`), "content"},
		{"tool", historyOutput, add(`"name":"other"`), "tool_name"},
		{"failure", historyOutput, add(`"status":"failed"`), "status"},
		{"error", historyOutput, add(`"metadata":{"is_error":true}`), "metadata"},
		{"unknown", historyOutput, add(`"private":"private"`), "metadata"},
		{"non-scalar", historyOutput, add(`"metadata":{"timestamp":{"exit_code":1}}`), "metadata"},
		{"number", add(`"exit":9007199254740992`), add(`"exit":9007199254740993`), "metadata"},
		{"nested telemetry", add(`"metadata":{"trace_id":"a","data":{"latency_ms":1}}`), add(`"metadata":{"data":{"latency_ms":2}}`), "metadata"},
		{"different kind", historyOutput, strings.Replace(historyOutput, "function_call", "custom_tool_call", 1), "tool_type"},
		{"wide", historyOutput, add(`"metadata":{` + strings.Join(fields, ",") + `}`), "comparison_limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := historyRequest(historyCall, tc.first, tc.first, historyTurn, tc.replay)
			before := string(body)
			core, logs := observer.New(zap.InfoLevel)
			got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.New(core))
			require.ErrorIs(t, err, errConflictingToolCall)
			require.Zero(t, n)
			require.Equal(t, before, string(got))
			entries := logs.All()
			require.Len(t, entries, 1)
			require.Equal(t, "openai.duplicate_tool_call_conflict", entries[0].Message)
			fields := entries[0].ContextMap()
			if tc.detail == "metadata" {
				require.Contains(t, []string{"result_metadata", "result_fields"}, fields["metadata_difference"])
				require.Equal(t, "equal", fields["text_relation"])
				delete(fields, "metadata_difference")
			}
			if tc.detail == "content" || tc.detail == "metadata" {
				for _, key := range []string{"first_shape", "extra_shape"} {
					require.Contains(t, []string{"string", "text_block", "text_blocks", "structured", "other_blocks", "media_blocks", "decorated_text"}, fields[key])
					delete(fields, key)
				}
				require.Contains(t, []string{"equal", "first_prefix", "extra_prefix", "different", "non_text", "first_empty", "extra_empty"}, fields["text_relation"])
				require.IsType(t, int64(0), fields["output_bytes_delta"])
				delete(fields, "text_relation")
				delete(fields, "output_bytes_delta")
			}
			require.Equal(t, map[string]any{
				"reason": "conflicting_outputs", "duplicate_ids": int64(1), "output_difference": tc.detail, "separated": true,
			}, fields)
		})
	}
}

func TestToolOutputReplayPreservesLinkedAndIncompleteHistory(t *testing.T) {
	item := strings.Replace(historyOutput, `"output"`, `"id":"result_id","output"`, 1)
	for _, body := range [][]byte{
		historyRequest(historyPair, historyTurn, item, `{"type":"item_reference","id":"result_id"}`),
		historyRequest(historyPair, historyTurn, `{"type":"function_call_output","call_id":"call_x","status":"completed"}`),
		historyRequest(strings.Replace(historyCall, `"name"`, `"id":"result_id","name"`, 1), historyOutput, historyTurn, item),
		[]byte(strings.Replace(string(historyRequest(historyPair, historyTurn, historyOutput)), `"store"`, `"previous_response_id":"resp_x","store"`, 1)),
	} {
		before := string(body)
		got, err := normalizeWSToolHistory(body, zap.NewNop())
		require.ErrorIs(t, err, errConflictingToolCall)
		require.Nil(t, got)
		require.Equal(t, before, string(body))
	}
}
