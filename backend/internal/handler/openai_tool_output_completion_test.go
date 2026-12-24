//go:build unit

package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const (
	replayExec    = `{"type":"function_call","name":"exec_command","call_id":"call_x","arguments":"{}"}`
	replayHeader  = "Chunk ID: a2bf19\nWall time: 0.1234 seconds\nProcess exited with code 0\nOriginal token count: 12\nOutput:\n"
	replayBody    = "12345678" + "sensitive hidden data 0123456789" + "ABCDEFGH"
	replayWarning = "Warning: truncated output (original token count: 12)\nTotal output lines: 1\n\n"
	replayPreview = replayHeader + replayWarning + "12345678…8 tokens truncated…ABCDEFGH"
	replayFull    = replayHeader + replayBody
)

func replayResult(text string) string {
	output, _ := json.Marshal(text)
	return strings.Replace(historyOutput, `"first"`, string(output), 1)
}

func TestToolOutputReplaySplitText(t *testing.T) {
	const split = `[{"type":"input_text","text":"fi"},{"type":"input_text","text":""},{"text":"r\u0073t","type":"input_text"}]`
	const empty = `[{"type":"input_text","text":""},{"type":"input_text","text":""}]`
	for _, tc := range []struct{ text, blocks string }{
		{"first", split},
		{"", empty},
		{"X\n 世界 🐾", `[{"type":"input_text","text":"X\n "},{"type":"input_text","text":"世界 🐾"}]`},
	} {
		a, b := replayResult(tc.text), strings.Replace(historyOutput, `"first"`, tc.blocks, 1)
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			input := historyRequest(historyCall, pair[0], pair[1], historyTurn, pair[1])
			got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, 2, n)
			require.Equal(t, historyRequest(historyCall, pair[0], historyTurn), got)
			ws, err := normalizeWSToolHistory(input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, got, ws)
		}
	}
}

func TestToolOutputReplayVerifiedCompletion(t *testing.T) {
	require.Len(t, replayBody, 48)
	for _, preview := range []string{replayPreview, strings.Replace(replayPreview, "8 tokens", "32 chars", 1)} {
		a, b := replayResult(preview), replayResult(replayFull)
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			input := historyRequest(replayExec, pair[0], pair[1], b, historyTurn)
			before := string(input)
			got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, 2, n)
			require.Equal(t, before, string(input))
			require.Equal(t, historyRequest(replayExec, b, historyTurn), got)
			ws, err := normalizeWSToolHistory(input, zap.NewNop())
			require.NoError(t, err)
			require.Equal(t, got, ws)
		}
	}
	input := historyRequest(historyPair, historyTurn, replayExec, replayResult(replayPreview), replayResult(replayFull))
	got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
	require.NoError(t, err)
	require.Equal(t, 3, n)
	require.Equal(t, replayFull, gjson.GetBytes(got, "input.4.output").Str)
	require.Equal(t, gjson.GetBytes(got, "input.3.call_id").Str, gjson.GetBytes(got, "input.4.call_id").Str)
	require.NotEqual(t, "call_x", gjson.GetBytes(got, "input.4.call_id").Str)
	again, n, err := normalizeResponsesToolHistory(t.Context(), got, zap.NewNop())
	require.NoError(t, err)
	require.Zero(t, n)
	require.Equal(t, got, again)
}

func TestToolOutputReplayUnprovenCompletion(t *testing.T) {
	preview, full := replayResult(replayPreview), replayResult(replayFull)
	cases := []string{
		historyCall + "," + preview + "," + full,
		replayExec + "," + preview + "," + historyTurn + "," + full,
		replayExec + "," + preview + "," + strings.Replace(full, `"output"`, `"id":"new","output"`, 1),
		replayExec + "," + preview + "," + strings.Replace(full, `"output"`, `"is_error":true,"output"`, 1),
		replayExec + "," + preview + "," + strings.Replace(full, `"output"`, `"status":"failed","output"`, 1),
		replayExec + "," + preview + "," + full + "," + historyNext,
		replayExec + "," + replayResult("") + "," + full,
		replayExec + "," + replayResult(replayHeader+"12345678") + "," + full,
		replayExec + "," + preview + "," + replayResult(replayHeader+"12345678shortABCDEFGH"),
		replayExec + "," + preview + "," + full + `,{"type":"item_reference","id":"fc_x"}`,
		replayExec + "," + preview + "," + replayExec + "," + preview + "," + full,
	}
	for _, change := range [][2]string{{"a2bf19", "a2bf18"}, {"0.1234", "0.1235"}, {"code 0", "code 2"}, {"count: 12)", "count: 13)"}, {"lines: 1", "lines: 2"}, {"8 tokens", "9 tokens"}, {"12345678", "12345679"}, {"ABCDEFGH", "ABCDEFXH"}, {"tokens truncated", "tokens removed"}} {
		cases = append(cases, replayExec+","+strings.Replace(preview, change[0], change[1], 1)+","+full)
	}
	for i, items := range cases {
		input := historyRequest(items)
		before := string(input)
		got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
		require.NoError(t, err, "case %d", i)
		require.Equal(t, before, string(input))
		if n == 0 {
			require.Equal(t, before, string(got))
		} else {
			// If the preview cannot be verified, both reports must survive.
			// In the one verified preview + full + third report case the
			// proven preview alone may be discarded.
			results := gjson.GetBytes(input, "input.#(type==\"function_call_output\")#.output").Array()
			if len(results) == 3 {
				require.Equal(t, replayPreview, results[0].Str)
				require.Equal(t, replayFull, results[1].Str)
				results = results[1:]
			}
			require.Len(t, gjson.GetBytes(got, "input").Array(), 2)
			require.Equal(t, gjson.GetBytes(input, "input.0").Raw, gjson.GetBytes(got, "input.0").Raw)
			blocks := gjson.GetBytes(got, "input.1.output").Array()
			require.Len(t, blocks, len(results))
			for j, result := range results {
				require.Equal(t, result.Str, blocks[j].Get("text").Str)
			}
		}
		ws, err := normalizeWSToolHistory(input, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, got, ws)
	}
}

func TestToolOutputReplayPrivateDifference(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	input := historyRequest(historyPair, historyTurn, `{"type":"function_call_output","call_id":"call_x","output":[{"type":"input_text","text":"first"},{"type":"input_text","text":"秘密"}]}`)
	_, _, err := normalizeResponsesToolHistory(t.Context(), input, zap.New(core))
	require.NoError(t, err)
	require.Len(t, logs.All(), 1)
	require.Equal(t, map[string]any{
		"reason": "conflicting_outputs", "duplicate_ids": int64(1), "output_difference": "content", "separated": true,
		"first_shape": "string", "extra_shape": "text_blocks", "output_bytes_delta": int64(6), "text_relation": "first_prefix",
	}, logs.All()[0].ContextMap())
}

func TestToolOutputReplayUTF8Budget(t *testing.T) {
	// A 16-byte budget splits two multibyte characters. Both kept
	// slices have to shrink to the nearest valid UTF-8 boundaries.
	body := "1234567界" + strings.Repeat("x", 27) + "好ABCDEFG\n"
	require.Len(t, body, 48)
	for _, marker := range []string{"…8 tokens truncated…", "…29 chars truncated…"} {
		preview := replayHeader + replayWarning + "1234567" + marker + "ABCDEFG\n"
		require.True(t, codexPreviewOf(preview, replayHeader+body))
		require.False(t, codexPreviewOf(strings.Replace(preview, "1234567", "123456", 1), replayHeader+body))
	}
}

func TestToolOutputReplayLimits(t *testing.T) {
	block := `{"type":"input_text","text":"a"}`
	for _, length := range []int{256, 257} {
		output := "[" + strings.Repeat(block+",", length-1) + block + "]"
		input := historyRequest(historyCall, replayResult(strings.Repeat("a", length)), strings.Replace(historyOutput, `"first"`, output, 1))
		got, n, err := normalizeResponsesToolHistory(t.Context(), input, zap.NewNop())
		if length == 256 {
			require.NoError(t, err)
			require.Equal(t, 1, n)
			require.Equal(t, strings.Repeat("a", length), gjson.GetBytes(got, "input.1.output").Str)
		} else {
			require.NoError(t, err)
			require.Zero(t, n)
			require.Equal(t, input, got)
		}
	}
}
