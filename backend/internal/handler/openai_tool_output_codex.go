package handler

import (
	"strings"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const codexHistoryMetadata = "internal_chat_message_metadata_passthrough"

type replayCallContext struct {
	name      string
	namespace string
	turn      string
}

func replayCallFields(raw string) replayCallContext {
	return replayCallContext{
		name:      gjson.Get(raw, "name").Str,
		namespace: gjson.Get(raw, "namespace").Str,
		turn:      gjson.Get(raw, codexHistoryMetadata+".turn_id").Str,
	}
}

// Codex stamps conversation items when it records them. Strip only a numeric
// creation time and exact repetitions of the source call's scope and turn in
// the comparison view. Keep the actual wire representation untouched. Never
// ignore provenance, cell IDs, embedded calls, unknown fields or mis-typed data.
func replayCodexFields(fields map[string]gjson.Result, call replayCallContext) (map[string]gjson.Result, bool) {
	if call.namespace != "" && fields["namespace"].Str == call.namespace {
		delete(fields, "namespace")
	}
	stamp := fields[codexHistoryMetadata]
	if !stamp.IsObject() {
		return nil, true
	}
	meta := replayFields(stamp)
	if meta == nil {
		return nil, false
	}
	delete(fields, codexHistoryMetadata)
	if meta["create_time"].Type == gjson.Number {
		delete(meta, "create_time")
	}
	if call.turn != "" && meta["turn_id"].Str == call.turn {
		delete(meta, "turn_id")
	}
	return meta, true
}

func (r *toolOutputReplay) metadataDifference(other *toolOutputReplay) string {
	if !sameToolItem(r.fields["namespace"].Raw, other.fields["namespace"].Raw) {
		return "codex_scope"
	}
	if !sameToolItem(r.codex["turn_id"].Raw, other.codex["turn_id"].Raw) {
		return "codex_turn"
	}
	if !sameReplayFields(r.codex, other.codex, false) {
		return "codex_metadata"
	}
	if !sameReplayFields(r.metadata, other.metadata, false) {
		return "result_metadata"
	}
	if !sameReplayFields(r.fields, other.fields, true) {
		return "result_fields"
	}
	return ""
}

// Codex v0.178.0-alpha.5, core/src/context_manager/normalize.rs:
// synthetic_output_id derives the recovery item's UUIDv5 from the *item* ID.
// A literal "aborted" or a matching call_id is never enough to drop a result.
var codexSyntheticNamespace = uuid.MustParse("90d38d3e-6a5b-4d52-bfe2-2f1e634bfac4")

func codexRecoveryPair(call, first, extra *historyToolItem, x, y string) bool {
	if x != "aborted" || y == "" || call.index+1 != first.index ||
		gjson.Get(first.raw, "output").Type != gjson.String {
		return false
	}
	source := gjson.Get(call.raw, "id").Str
	if source == "" || len(source) > 256 {
		return false
	}
	prefix := "fco"
	if call.kind == "custom_tool_call" {
		prefix = "ctco"
	}
	synthetic := prefix + "_" + uuid.NewSHA1(codexSyntheticNamespace, []byte(prefix+":"+source)).String()
	actual := gjson.Get(extra.raw, "id").Str
	return gjson.Get(first.raw, "id").Str == synthetic && actual != "" && actual != synthetic
}

// Two separately stamped observations can share a result slot only when
// the complete history identifies exactly one call and one turn. Neither
// observation wins. Keep both original strings in separate content blocks.
// This path never rewrites linked items, commands, partial results or media.
func (r *toolOutputReplay) orderedReports(call, first, extra *historyToolItem) (string, bool) {
	if r.call.turn == "" || len(r.call.turn) > 256 || call.index+1 != first.index || first.index+1 != extra.index ||
		len(r.fields) != 3 || len(r.metadata) != 0 || len(r.codex) != 0 ||
		gjson.Get(call.raw, "status").Str == "failed" {
		return "", false
	}
	const meta = codexHistoryMetadata + "."
	// Do not use an absent or inferred stamp as evidence. Distinct item
	// IDs and increasing creation times distinguish records from edits.
	ids := [3]string{}
	last := 0.0
	for i, item := range []*historyToolItem{call, first, extra} {
		if gjson.Get(item.raw, meta+"turn_id").Str != r.call.turn {
			return "", false
		}
		at := gjson.Get(item.raw, meta+"create_time")
		if at.Type != gjson.Number || !(at.Num > last) {
			return "", false
		}
		last = at.Num
		ids[i] = gjson.Get(item.raw, "id").Str
		if ids[i] == "" || len(ids[i]) > 256 {
			return "", false
		}
	}
	if ids[0] == ids[1] || ids[0] == ids[2] || ids[1] == ids[2] {
		return "", false
	}
	x, y := r.fields["output"], gjson.Get(extra.raw, "output")
	if x.Type != gjson.String || y.Type != gjson.String || len(x.Raw)+len(y.Raw) > toolItemComparisonLimit ||
		strings.HasPrefix(x.Str, y.Str) || strings.HasPrefix(y.Str, x.Str) {
		return "", false
	}
	// A pair of process reports may disagree about exit state, execution
	// identity or cancellation. Only the verified completion path handles it.
	for _, s := range []string{x.Str, y.Str} {
		if strings.TrimSpace(s) == "" || strings.HasPrefix(s, "Chunk ID:") || strings.HasPrefix(s, "Exit code:") ||
			strings.HasPrefix(s, "Wall time:") || strings.HasPrefix(s, "Warning: truncated output") ||
			strings.HasPrefix(s, "aborted") {
			return "", false
		}
	}
	return y.Raw, true
}
