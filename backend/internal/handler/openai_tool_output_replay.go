package handler

import "github.com/tidwall/gjson"

// Only compare surplus results against the last completed pair for this call_id.
// A new call always consumes its own result, even if a previous execution had
// exactly the same output. Never search older pairs for a convenient match.
type toolOutputReplay struct {
	callName string
	fields   map[string]gjson.Result
	metadata map[string]gjson.Result
}

// Return only fixed diagnostic labels. No output, field names supplied by the
// client, call IDs or metadata values are suitable for logging.
func (r *toolOutputReplay) difference(call, first, extra *historyToolItem) string {
	if first.kind != extra.kind {
		return "tool_type"
	}
	if first.raw == extra.raw {
		return ""
	}
	if first.kind != "function_call" && first.kind != "custom_tool_call" {
		if sameToolItem(first.raw, extra.raw) {
			return ""
		}
		return "structured_result"
	}

	// Cache the first envelope for this pair. A long result can be followed
	// by many small replays. Keep output as a raw view, not a decoded tree.
	if r.fields == nil {
		*r = replayOutputFields(first.raw, gjson.Get(call.raw, "name").Str)
	}
	other := replayOutputFields(extra.raw, r.callName)
	if r.fields == nil || other.fields == nil {
		if sameToolItem(first.raw, extra.raw) {
			return ""
		}
		return "comparison_limit"
	}
	if !sameToolItem(r.fields["name"].Raw, other.fields["name"].Raw) {
		return "tool_name"
	}
	if !sameToolItem(r.fields["status"].Raw, other.fields["status"].Raw) {
		return "status"
	}
	left, right := r.fields["output"], other.fields["output"]
	if left.Raw != right.Raw {
		x, xok := replayOutputText(left)
		y, yok := replayOutputText(right)
		switch {
		case xok && yok:
			if x != y {
				return "content"
			}
		case len(left.Raw)+len(right.Raw) > toolItemComparisonLimit:
			return "comparison_limit"
		case !sameToolItem(left.Raw, right.Raw):
			return "content"
		}
	}
	if !sameReplayFields(r.fields, other.fields, true) || !sameReplayFields(r.metadata, other.metadata, false) {
		return "metadata"
	}
	return ""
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
func replayOutputFields(raw, callName string) toolOutputReplay {
	fields := replayFields(gjson.Parse(raw))
	if fields["id"].Type == gjson.String && fields["id"].Str != "" {
		delete(fields, "id")
	}
	if name := fields["name"]; name.Type == gjson.String && name.Str == callName {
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
	return toolOutputReplay{callName: callName, fields: fields, metadata: metadata}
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

// A single plain input_text block and the same exact string carry the same
// result. Never flatten multiple blocks, attachments, annotations or JSON text.
func replayOutputText(output gjson.Result) (string, bool) {
	if output.Type == gjson.String {
		return output.Str, true
	}
	if !output.IsArray() {
		return "", false
	}
	var text string
	var found bool
	output.ForEach(func(_, part gjson.Result) bool {
		if found || !part.IsObject() {
			found = false
			return false
		}
		block := replayFields(part)
		found = len(block) == 2 && block["type"].Str == "input_text" && block["text"].Type == gjson.String
		text = block["text"].Str
		return found
	})
	return text, found
}
