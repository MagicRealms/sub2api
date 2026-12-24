package handler

import (
	"strings"

	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Only compare surplus results against the last completed pair for this call_id.
// A new call always consumes its own result, even if a previous execution had
// exactly the same output. Never search older pairs for a convenient match.
type toolOutputReplay struct {
	call     replayCallContext
	fields   map[string]gjson.Result
	metadata map[string]gjson.Result
	text     replayText
	codex    map[string]gjson.Result
	conflict []zap.Field
}

// Return only fixed diagnostic labels. No output, field names supplied by the
// client, call IDs or metadata values are suitable for logging.
func (r *toolOutputReplay) compare(call, first, extra *historyToolItem) (string, replayCompletion) {
	if first.kind != extra.kind {
		return "tool_type", noCompletion
	}
	if first.raw == extra.raw {
		return "", noCompletion
	}
	if first.kind != "function_call" && first.kind != "custom_tool_call" {
		if sameToolItem(first.raw, extra.raw) {
			return "", noCompletion
		}
		return "structured_result", noCompletion
	}

	// Cache the first envelope for this pair. A long result can be followed
	// by many small replays. Keep output as a raw view, not a decoded tree.
	if r.fields == nil {
		*r = replayOutputFields(first.raw, replayCallFields(call.raw))
	}
	other := replayOutputFields(extra.raw, r.call)
	if r.fields == nil || other.fields == nil {
		if sameToolItem(first.raw, extra.raw) {
			return "", noCompletion
		}
		return "comparison_limit", noCompletion
	}
	if !sameToolItem(r.fields["name"].Raw, other.fields["name"].Raw) {
		return "tool_name", noCompletion
	}
	if !sameToolItem(r.fields["status"].Raw, other.fields["status"].Raw) {
		return "status", noCompletion
	}
	detail := r.metadataDifference(&other)
	left, right := r.fields["output"], other.fields["output"]
	if detail == "" && left.Raw == right.Raw {
		return "", noCompletion
	}
	if r.text.shape == "" {
		r.text = replayOutputText(left)
	}
	y := replayOutputText(right)
	if detail != "" {
		r.conflict = append(replayConflictFields(r.text, y), zap.String("metadata_difference", detail))
		return "metadata", noCompletion
	}
	if r.text.plain && y.plain {
		if r.text.value == y.value {
			return "", noCompletion
		}
		if completion := r.completion(call, first, extra, r.text.value, y.value); completion != noCompletion {
			return "", completion
		}
		r.conflict = replayConflictFields(r.text, y)
		return "content", noCompletion
	}
	if len(left.Raw)+len(right.Raw) > toolItemComparisonLimit {
		return "comparison_limit", noCompletion
	}
	if !sameToolItem(left.Raw, right.Raw) {
		r.conflict = replayConflictFields(r.text, y)
		return "content", noCompletion
	}
	return "", noCompletion
}

func sameReplayFields(a, b map[string]gjson.Result, envelope bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if envelope && (key == "output" || key == "name" || key == "status") {
			continue
		}
		if other, ok := b[key]; !ok || !sameToolItem(value.Raw, other.Raw) {
			return false
		}
	}
	return true
}

// Limit allocations for unusually wide objects. Fall back to strict item
// comparison if either envelope exceeds this limit.
func replayFields(object gjson.Result) map[string]gjson.Result {
	fields := make(map[string]gjson.Result)
	object.ForEach(func(k, v gjson.Result) bool {
		if len(fields) >= 128 {
			fields = nil
			return false
		}
		fields[k.Str] = v
		return true
	})
	return fields
}

// Preserve the original item in the request. Ignore only unreferenced item IDs
// (references are checked separately), redundant name/completion markers and
// transport telemetry. Unknown fields, error flags and nested output data matter.
func replayOutputFields(raw string, call replayCallContext) toolOutputReplay {
	fields := replayFields(gjson.Parse(raw))
	if fields["id"].Type == gjson.String && fields["id"].Str != "" {
		delete(fields, "id")
	}
	if name := fields["name"]; name.Type == gjson.String && name.Str == call.name {
		delete(fields, "name")
	}
	if fields["status"].Str == "completed" {
		delete(fields, "status")
	}
	var metadata map[string]gjson.Result
	if fields["metadata"].IsObject() {
		metadata = replayFields(fields["metadata"])
		if metadata == nil {
			return toolOutputReplay{}
		}
		delete(fields, "metadata")
	}
	stripReplayTelemetry(fields)
	stripReplayTelemetry(metadata)
	codex, ok := replayCodexFields(fields, call)
	if !ok {
		return toolOutputReplay{}
	}
	return toolOutputReplay{call: call, fields: fields, metadata: metadata, codex: codex}
}

func stripReplayTelemetry(fields map[string]gjson.Result) {
	for key, value := range fields {
		switch key {
		case "created_at", "completed_at", "timestamp", "duration_ms", "latency_ms", "trace_id", "request_id":
			if value.Type == gjson.Number || value.Type == gjson.String {
				delete(fields, key)
			}
		}
	}
}

type replayText struct {
	value string
	shape string
	plain bool
}

// Compare exact text, without normalizing whitespace, parsing embedded JSON or
// inserting separators. Keep the first representation on the wire. A single
// large block borrows its string. Bound new allocations for multi-part results.
func replayOutputText(output gjson.Result) replayText {
	if output.Type == gjson.String {
		return replayText{output.Str, "string", true}
	}
	if !output.IsArray() {
		return replayText{output.Raw, "structured", false}
	}
	var first string
	var joined strings.Builder
	count := 0
	shape := "other_blocks"
	output.ForEach(func(_, part gjson.Result) bool {
		if count >= 256 || (count > 0 && len(output.Raw) > toolItemComparisonLimit) {
			count = 0
			shape = "block_limit"
			return false
		}
		if !part.IsObject() {
			count = 0
			return false
		}
		block := replayFields(part)
		if len(block) != 2 || block["type"].Str != "input_text" || block["text"].Type != gjson.String {
			switch block["type"].Str {
			case "input_image", "input_file", "input_audio":
				shape = "media_blocks"
			case "input_text":
				shape = "decorated_text"
			}
			count = 0
			return false
		}
		count++
		if count == 1 {
			first = block["text"].Str
		} else {
			if count == 2 {
				_, _ = joined.WriteString(first)
			}
			_, _ = joined.WriteString(block["text"].Str)
		}
		return true
	})
	switch count {
	case 0:
		return replayText{output.Raw, shape, false}
	case 1:
		return replayText{first, "text_block", true}
	default:
		return replayText{joined.String(), "text_blocks", true}
	}
}

// Log only bounded classifications and a size difference. Unknown block
// types, IDs, commands, metadata and the outputs themselves stay private.
func replayConflictFields(x, y replayText) []zap.Field {
	relation := "non_text"
	if x.plain && y.plain {
		switch {
		case x.value == y.value:
			relation = "equal"
		case x.value == "":
			relation = "first_empty"
		case y.value == "":
			relation = "extra_empty"
		case strings.HasPrefix(y.value, x.value):
			relation = "first_prefix"
		case strings.HasPrefix(x.value, y.value):
			relation = "extra_prefix"
		default:
			relation = "different"
		}
	}
	return []zap.Field{zap.String("first_shape", x.shape), zap.String("extra_shape", y.shape),
		zap.Int("output_bytes_delta", len(y.value)-len(x.value)), zap.String("text_relation", relation)}
}

// A single local call can have several consecutive reports, even without
// item IDs, timestamps or Codex-specific stamps. Keep the text in wire order
// under that call. Never infer success, choose the longest output, or create
// another invocation. Any other call for this ID vetoes grouping.
func (p *toolHistoryPlan) groupTextReports(call, first *historyToolItem, rest []historyToolItem, replay *toolOutputReplay) bool {
	if !replay.text.plain || len(rest) >= 256 ||
		gjson.Get(call.raw, "status").Str == "failed" || replay.fields["status"].Exists() ||
		(replay.call.namespace != "" && replay.fields["namespace"].Exists()) ||
		(replay.call.turn != "" && replay.codex["turn_id"].Exists()) {
		return false
	}
	if _, edited := p.edits[first.index]; edited {
		return false
	}
	parts := []string{replay.fields["output"].Raw}
	for j := range rest {
		item := &rest[j]
		if !item.output || item.kind != call.kind || !item.complete() {
			return false
		}
		if id := gjson.Get(item.raw, "id").Str; id != "" && (p.references[historyIDKey(id)] ||
			(p.keptItemIDs[id] && id != gjson.Get(first.raw, "id").Str)) {
			return false
		}
		other := replayOutputFields(item.raw, replay.call)
		if other.fields == nil || other.fields["name"].Exists() || other.fields["status"].Exists() ||
			replay.metadataDifference(&other) != "" {
			return false
		}
		output := other.fields["output"]
		if !replayOutputText(output).plain {
			return false
		}
		// Identical adjacent retransmissions do not add another report.
		if output.Raw != parts[len(parts)-1] {
			parts = append(parts, output.Raw)
		}
	}
	if p.reports == nil {
		p.reports = make(map[int][]string)
	}
	p.reports[first.index] = parts
	p.reportParts += len(parts)
	for _, item := range rest {
		p.remove(item)
	}
	return true
}
