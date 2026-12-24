//go:build unit

package handler

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const (
	historyCall   = `{"type":"function_call","name":"exec","call_id":"call_x","arguments":"{\"cmd\":\"sensitive call_x\"}"}`
	historyOutput = `{"type":"function_call_output","call_id":"call_x","output":"first"}`
	historyPair   = historyCall + "," + historyOutput
	historyNext   = `{"type":"function_call_output","call_id":"call_x","output":"second call_x"}`
	historyTurn   = `{"role":"user","content":"repeat call_x","metadata":{"count":9007199254740993}}`
)

func historyRequest(items ...string) []byte {
	return []byte(`{"type":"response.create","store":false,"input":[` + strings.Join(items, ",") + `],"extra":9007199254740993}`)
}

func TestDuplicateToolHistoryPreservesSerialExecutions(t *testing.T) {
	for _, tc := range []struct{ name, call, output, between string }{
		{"new output", historyCall, historyNext, ""},
		{"different command", strings.Replace(historyCall, "exec", "inspect", 1), historyOutput, ""},
		{"identical after user turn", historyCall, historyOutput, historyTurn + ","},
		{"other reference", historyCall, historyNext, `{"type":"item_reference","id":"fc_unrelated"},{"type":"hosted","call_id":"other"},`},
		{"escaped key", strings.Replace(historyCall, `"call_id":"call_x"`, `"call_\u0069d":"call_\u0078"`, 1), historyNext, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := historyRequest(historyPair, tc.between+tc.call, tc.output)
			original := string(input)
			core, logs := observer.New(zap.InfoLevel)
			got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.New(core))
			require.NoError(t, err)
			require.Equal(t, 2, n)
			require.Equal(t, original, string(input))
			entries := logs.All()
			require.Len(t, entries, 1)
			require.Equal(t, "openai.duplicate_tool_calls_remapped", entries[0].Message)
			require.Equal(t, map[string]any{"pairs": int64(1), "duplicate_ids": int64(1)}, entries[0].ContextMap())
			items := gjson.GetBytes(got, "input").Array()
			id := items[len(items)-1].Get("call_id").String()
			require.Regexp(t, "^call_mr_[a-f0-9]{24}$", id)
			expectedCall := strings.Replace(strings.Replace(tc.call, `"call_x"`, `"`+id+`"`, 1), `"call_\u0078"`, `"`+id+`"`, 1)
			expectedOutput := strings.Replace(tc.output, `"call_x"`, `"`+id+`"`, 1)
			require.Equal(t, string(historyRequest(historyPair, tc.between+expectedCall, expectedOutput)), string(got))
			replay, n, err := normalizeResponsesToolHistory(t.Context(), got, zap.NewNop())
			require.NoError(t, err)
			require.Zero(t, n)
			require.Equal(t, got, replay)
			ws, err := normalizeWSToolHistory(input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, got, ws)
			appended, err := normalizeWSToolHistory(historyRequest(historyPair, tc.between+tc.call, tc.output, historyTurn, historyCall, historyNext), zap.NewNop())
			require.NoError(t, err)
			newItems := gjson.GetBytes(appended, "input").Array()
			require.Equal(t, id, newItems[len(items)-1].Get("call_id").String())
			require.NotEqual(t, id, newItems[len(newItems)-1].Get("call_id").String())
		})
	}
}

func TestDuplicateToolHistoryAvoidsAliasCollision(t *testing.T) {
	input := historyRequest(historyPair, historyCall, historyNext)
	base, err := normalizeWSToolHistory(input, zap.NewNop())
	require.NoError(t, err)
	firstID := gjson.GetBytes(base, "input.2.call_id").String()
	for _, prefix := range []string{"call_", "fc_", "ctc_", "tsc_"} {
		ref := fmt.Sprintf(`{"type":"item_reference","id":"%s"}`, prefix+strings.TrimPrefix(firstID, "call_"))
		got, err := normalizeWSToolHistory(historyRequest(historyPair, historyCall, historyNext, ref), zap.NewNop())
		require.NoError(t, err)
		id := gjson.GetBytes(got, "input.2.call_id").String()
		require.NotEqual(t, firstID, id)
		require.Equal(t, id, gjson.GetBytes(got, "input.3.call_id").String())
		require.Equal(t, ref, gjson.GetBytes(got, "input.4").Raw)
	}
}

func TestDuplicateToolHistoryInterleavedAndReordered(t *testing.T) {
	b := strings.ReplaceAll(historyCall, "call_x", "call_b")
	result := strings.ReplaceAll(historyOutput, "call_x", "call_b")
	input := historyRequest(historyCall, b, historyOutput, result, historyCall, b, result, historyNext, `{"output":"second call_x","type":"function_call_output","call_id":"call_x"}`)
	got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, 5, n)
	items := gjson.GetBytes(got, "input").Array()
	require.Len(t, items, 8)
	id := func(i int) string { return items[i].Get("call_id").String() }
	require.Equal(t, id(4), id(7))
	require.Equal(t, id(5), id(6))
	require.NotEqual(t, id(4), id(5))
	require.NotEqual(t, id(4), id(0))
	require.NotEqual(t, id(5), id(1))
}

func TestDuplicateToolHistoryUnsafeIsAtomic(t *testing.T) {
	withItemID := strings.Replace(historyCall, `"name"`, `"id":"fc_sensitive","name"`, 1)
	otherID := strings.ReplaceAll(historyPair+","+historyCall+","+historyNext, "call_x", "call_b")
	for _, tc := range []struct{ reason, items string }{
		{"overlapping_calls", historyCall + "," + strings.Replace(historyCall, "exec", "write", 1) + "," + historyOutput + "," + historyNext},
		{"overlapping_calls", historyCall + "," + historyTurn + "," + historyPair},
		{"conflicting_outputs", historyPair + "," + historyTurn + "," + historyNext},
		{"missing_output", historyPair + "," + historyCall},
		{"orphan_output", historyOutput + "," + historyPair},
		{"linked_reference", historyPair + "," + historyPair + `,{"type":"item_reference","id":"fc_x"}`},
		{"linked_reference", withItemID + "," + historyOutput + "," + historyPair + `,{"type":"item_reference","id":"fc_sensitive"}`},
		{"linked_reference", historyPair + "," + historyPair + `,{"type":"other_call","call_id":"call_x"}`},
		{"linked_reference", historyPair + "," + historyPair + `,{"type":"other_call","tool_call_id":"call_x"}`},
		{"invalid_reference", historyPair + "," + historyPair + `,{"type":"item_reference"}`},
		{"repeated_item_id", withItemID + "," + historyOutput + "," + withItemID + "," + historyNext},
		{"incomplete_item", historyPair + "," + historyCall + `,{"type":"function_call_output","call_id":"call_x"}`},
		{"incomplete_item", historyPair + "," + strings.Replace(historyCall, `"name"`, `"status":"in_progress","name"`, 1) + "," + historyNext},
		{"type_mismatch", historyPair + "," + historyCall + "," + strings.Replace(historyOutput, "function_call", "custom_tool_call", 1)},
		{"name_mismatch", historyPair + "," + historyCall + "," + strings.Replace(historyNext, `"output"`, `"name":"different","output"`, 1)},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			input := historyRequest(otherID, tc.items)
			before := string(input)
			core, logs := observer.New(zap.InfoLevel)
			got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.New(core))
			require.NoError(t, err)
			require.Zero(t, n)
			require.Equal(t, before, string(got))
			entries := logs.All()
			require.Len(t, entries, 1)
			require.Equal(t, "openai.duplicate_tool_history_passthrough", entries[0].Message)
			want := map[string]any{"reason": tc.reason, "duplicate_ids": int64(2)}
			if tc.reason == "conflicting_outputs" {
				want["output_difference"] = "content"
				want["separated"] = true
				want["first_shape"] = "string"
				want["extra_shape"] = "string"
				want["output_bytes_delta"] = int64(len("second call_x") - len("first"))
				want["text_relation"] = "different"
			}
			require.Equal(t, want, entries[0].ContextMap())
			ws, err := normalizeWSToolHistory(input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, before, string(ws))
		})
	}
	for _, field := range []string{`"conversation":"conv_1"`, `"previous_response_id":"resp_1"`, `"store":true`, `"background":true`} {
		input := strings.Replace(string(historyRequest(historyPair, historyCall, historyNext)), `"store":false`, field, 1)
		got, err := normalizeWSToolHistory([]byte(input), zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, input, string(got))
	}
}

func TestDuplicateToolHistoryOtherTools(t *testing.T) {
	for _, tc := range []struct{ kind, call, out string }{
		{"custom_tool_call", `"input":"ls","name":"exec"`, `"output":"files"`},
		{"tool_search_call", `"arguments":{}`, `"tools":[]`},
		{"shell_call", `"action":{"commands":["pwd"]}`, `"output":[]`},
		{"apply_patch_call", `"operation":{"type":"delete_file"}`, `"status":"completed"`},
	} {
		out := tc.kind + "_output"
		if tc.kind == "tool_search_call" {
			out = "tool_search_output"
		}
		pair := fmt.Sprintf(`{"type":%q,"call_id":"call_x",%s},{"type":%q,"call_id":"call_x",%s}`, tc.kind, tc.call, out, tc.out)
		got, n, err := normalizeResponsesToolHistory(t.Context(), historyRequest(pair, historyTurn, pair), zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, 2, n)
		require.NotEqual(t, "call_x", gjson.GetBytes(got, "input.3.call_id").String())
		require.Equal(t, gjson.GetBytes(got, "input.3.call_id").String(), gjson.GetBytes(got, "input.4.call_id").String())
	}
}

func TestDuplicateToolHistoryMemoryBudget(t *testing.T) {
	ctx, release := httputil.WithRequestBodyMemoryBudget(t.Context(), httputil.NewBodyMemoryBudget(1))
	defer release()
	input := historyRequest(historyPair, historyCall, historyNext)
	got, n, err := normalizeResponsesToolHistory(ctx, input, zap.NewNop())
	require.ErrorIs(t, err, httputil.ErrRequestBodyMemoryBudget)
	require.Zero(t, n)
	require.Equal(t, input, got)
	_, n, err = normalizeResponsesToolHistory(ctx, historyRequest(historyPair), zap.NewNop())
	require.NoError(t, err)
	require.Zero(t, n)
}

func assertTextReportsPreserved(t *testing.T, input, got []byte) {
	t.Helper()
	require.True(t, gjson.ValidBytes(got))
	src, dst := gjson.GetBytes(input, "input").Array(), gjson.GetBytes(got, "input").Array()
	require.Len(t, dst, 2)
	require.Equal(t, src[0].Raw, dst[0].Raw)
	require.Equal(t, src[0].Get("call_id").Str, dst[1].Get("call_id").Str)
	parts := dst[1].Get("output").Array()
	require.Len(t, parts, len(src)-1)
	for i, part := range parts {
		require.Equal(t, "input_text", part.Get("type").Str)
		require.Equal(t, src[i+1].Get("output").Raw, part.Get("text").Raw)
	}
}

func TestDuplicateToolHistoryContinuity(t *testing.T) {
	// Same shape as the reported incident. No real command or result data.
	first := "aborted"
	second := strings.Repeat("z", len(first)+12535)
	for _, kind := range []string{"function_call", "custom_tool_call"} {
		call := replayExec
		if kind == "custom_tool_call" {
			call = `{"type":"custom_tool_call","name":"patch","call_id":"call_x","input":"x"}`
		}
		report := func(s string) string { return strings.Replace(replayResult(s), "function_call", kind, 1) }
		input := historyRequest(call, report(first), report(second))
		core, logs := observer.New(zap.InfoLevel)
		original := string(input)
		got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.New(core))
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Equal(t, original, string(input))
		assertTextReportsPreserved(t, input, got)
		require.Len(t, logs.All(), 1)
		require.Equal(t, "openai.duplicate_tool_calls_removed", logs.All()[0].Message)
		require.Equal(t, int64(2), logs.All()[0].ContextMap()["report_parts"])
		require.NotContains(t, fmt.Sprint(logs.All()[0].ContextMap()), first)
		for _, body := range [][]byte{input, got} {
			ws, err := normalizeWSToolHistory(body, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, got, ws)
		}
		extended, err := normalizeWSToolHistory(historyRequest(call, report(first), report(second), historyTurn), zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, gjson.GetBytes(got, "input.1").Raw, gjson.GetBytes(extended, "input.1").Raw)
		require.Equal(t, historyTurn, gjson.GetBytes(extended, "input.2").Raw)
	}
}

func TestDuplicateToolHistoryConsecutiveBlocks(t *testing.T) {
	first := `{"type":"function_call_output","call_id":"call_x","output":[{"type":"input_text","text":"A"},{"type":"input_text","text":"B"}]}`
	other := strings.ReplaceAll(historyCall, "call_x", "call_b")
	result := strings.ReplaceAll(historyOutput, "call_x", "call_b")
	body := historyRequest(historyTurn, historyCall, other, first, replayResult("C\n\"💬"), replayResult("D"), result, historyTurn)
	got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, historyRequest(historyTurn, historyCall, other, strings.Replace(first, "]}", `,{"type":"input_text","text":"C\n\"💬"},{"type":"input_text","text":"D"}]}`, 1), result, historyTurn), got)
	ctx, release := httputil.WithRequestBodyMemoryBudget(t.Context(), httputil.NewBodyMemoryBudget(1))
	defer release()
	original, n, err := normalizeResponsesToolHistory(ctx, body, zap.NewNop())
	require.ErrorIs(t, err, httputil.ErrRequestBodyMemoryBudget)
	require.Zero(t, n)
	require.Equal(t, body, original)
}
