//go:build unit

package handler

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestDuplicateToolHistory(t *testing.T) {
	const call = `{"type":"function_call","call_id":"call_x","name":"read","arguments":"{}"}`
	const result = `{"type":"function_call_output","call_id":"call_x","output":"a"}`
	const pair = call + "," + result
	const prefix = `{"large":9007199254740993,"input":[`
	for _, history := range []string{pair + "," + pair, call + "," + pair, pair + "," + result, pair + `,{ "type":"function_call_output","call_id":"call_x","output":"a"}`} {
		body := []byte(prefix + history + "]}")
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
		require.NoError(t, err)
		require.Positive(t, n)
		require.Equal(t, prefix+pair+"]}", string(got))
		again, n, err := normalizeResponsesToolHistory(t.Context(), got, zap.NewNop())
		require.NoError(t, err)
		require.Zero(t, n)
		require.Equal(t, got, again)
		ws, err := normalizeWSToolHistory(body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, got, ws)
	}
	for _, original := range []string{
		pair + `,{"type":"function_call","call_id":"call_x","arguments":"different"}]}`,
		pair + "," + pair + `],"previous_response_id":"resp_1"}`,
		pair + "," + call + `,{"type":"item_reference","id":"fc_z"}]}`,
		result + "," + result + "]}", result + "," + call + "," + result + "]}",
	} {
		body := []byte(prefix + original)
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, body, got)
		require.Zero(t, n)
		ws, err := normalizeWSToolHistory(body, zap.NewNop())
		require.NoError(t, err)
		require.Equal(t, body, ws)
	}
	for _, bad := range []string{
		pair + "," + pair + `],"input":[]}`,
		pair + "," + strings.Replace(result, `"output"`, `"output":"other","output"`, 1) + "]}",
	} {
		body := []byte(prefix + bad)
		got, n, err := normalizeResponsesToolHistory(t.Context(), body, zap.NewNop())
		require.ErrorIs(t, err, errAmbiguousToolHistoryJSON)
		require.Equal(t, body, got)
		require.Zero(t, n)
		_, err = normalizeWSToolHistory(body, zap.NewNop())
		require.ErrorIs(t, err, errAmbiguousToolHistoryJSON)
	}
	for _, good := range []string{prefix + pair + "]}", `{"input":"call_id call_id"}`, prefix + result + `],"previous_response_id":"resp_continuation"}`, prefix + pair + `,{"type":"message","content":"call_id"}]}`} {
		got, n, err := normalizeResponsesToolHistory(t.Context(), []byte(good), zap.NewNop())
		require.NoError(t, err)
		require.Zero(t, n)
		require.Equal(t, good, string(got))
	}
}
