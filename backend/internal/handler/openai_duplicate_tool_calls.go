package handler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/coder/websocket"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

var (
	errAmbiguousToolHistoryJSON = errors.New("invalid JSON: duplicate or invalid object members in Responses request")
	errToolHistoryOffset        = errors.New("invalid tool history edit offset")
)

// A tool call and its output normally share an ID. Only repeated occurrences
// of the same side of a pair need inspection.
type historyToolItem struct {
	index  int
	kind   string
	output bool
	raw    string
}

func historyToolKind(typ string) (kind string, output bool) {
	switch typ {
	case "function_call", "custom_tool_call", "tool_search_call", "mcp_tool_call", "local_shell_call", "shell_call", "apply_patch_call", "tool_call":
		return typ, false
	case "function_call_output", "custom_tool_call_output", "mcp_tool_call_output", "local_shell_call_output", "shell_call_output", "apply_patch_call_output", "tool_call_output":
		return strings.TrimSuffix(typ, "_output"), true
	case "tool_search_output":
		return "tool_search_call", true
	}
	return "", false
}

const toolItemComparisonLimit = 1 << 20

// Match decoded JSON values, preserving number spelling, array order, and the
// exact contents of strings (including command text and serialized arguments).
// Duplicate object members are rejected before comparison. Bound the slow path
// so a pair of large image outputs is never decoded into two object trees.
func sameToolItem(a, b string) bool {
	if a == b {
		return true
	}
	if len(a)+len(b) > toolItemComparisonLimit {
		return false
	}
	decode := func(raw string, v *any) error {
		d := json.NewDecoder(strings.NewReader(raw))
		d.UseNumber()
		return d.Decode(v)
	}
	var left, right any
	return decode(a, &left) == nil && decode(b, &right) == nil && reflect.DeepEqual(left, right)
}

// Codex may change the call_ prefix to fc_, ctc_ or tsc_ during forwarding.
// Reserve aliases too, including those of an unrelated reference or later item.
func historyIDKey(id string) string {
	id = strings.TrimSpace(id)
	for _, prefix := range []string{"call_", "fc_", "ctc_", "tsc_"} {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			return rest
		}
	}
	return id
}

type toolHistoryPlan struct {
	// Edits refer to input indices, never to a text match in a prompt or output.
	// The empty string means remove a retransmitted item.
	edits                               map[int]string
	reports                             map[int][]string
	reportParts                         int
	reserved                            map[string]bool
	references                          map[string]bool
	keptItemIDs                         map[string]bool
	removed, renamed                    int
	separatedOutputs, equivalentOutputs int
	completedOutputs                    int
	outputConflict                      []zap.Field
}

func (p *toolHistoryPlan) remove(item historyToolItem) {
	p.edits[item.index] = ""
	p.removed++
}

// Use per-ID occurrence numbers rather than array offsets, random IDs or
// connection state. Replaying a prefix or appending an unrelated turn keeps
// the same IDs, including across retries and HTTP/WebSocket transport changes.
func (p *toolHistoryPlan) nextID(original string, occurrence int) string {
	for salt := 0; ; salt++ {
		sum := sha256.Sum256([]byte(fmt.Sprintf("responses-history/v1/%d/%d/%s", occurrence, salt, original)))
		id := fmt.Sprintf("call_mr_%x", sum[:12])
		key := historyIDKey(id)
		if !p.reserved[key] {
			p.reserved[key] = true
			return id
		}
	}
}

// A missing payload or partial stream event does not establish that the
// command finished. Empty output strings and explicit failures are valid.
func (item historyToolItem) complete() bool {
	v := gjson.Parse(item.raw)
	switch v.Get("status").String() {
	case "", "completed", "failed":
	default:
		return false
	}
	if item.output {
		switch item.kind {
		case "tool_search_call":
			return v.Get("tools").IsArray()
		case "apply_patch_call":
			return v.Get("status").String() != "" || v.Get("output").Type != gjson.Null
		default:
			return v.Get("output").Type != gjson.Null
		}
	}
	switch item.kind {
	case "function_call":
		return v.Get("name").Str != "" && v.Get("arguments").Type == gjson.String
	case "custom_tool_call":
		return v.Get("name").Str != "" && v.Get("input").Type == gjson.String
	default:
		return v.Get("action").Type != gjson.Null || v.Get("arguments").Type != gjson.Null ||
			v.Get("operation").Type != gjson.Null || v.Get("input").Type != gjson.Null
	}
}

func (p *toolHistoryPlan) planID(id string, items []historyToolItem) string {
	if strings.TrimSpace(id) != id || historyIDKey(id) == "" {
		return "invalid_id"
	}
	if p.references[historyIDKey(id)] {
		return "linked_reference"
	}
	var pending, lastCall, lastOutput *historyToolItem
	var replay toolOutputReplay
	var pairs int
	for i := range items {
		item := &items[i]
		if !item.complete() {
			return "incomplete_item"
		}
		itemID := gjson.Get(item.raw, "id")
		if itemID.String() != "" && p.references[historyIDKey(itemID.String())] {
			return "linked_reference"
		}
		if !item.output {
			if pending != nil {
				// An overlapping call has no unique owner for its eventual
				// result. Only an immediate, identical retransmission is safe.
				if item.index != items[i-1].index+1 || !sameToolItem(pending.raw, item.raw) {
					return "overlapping_calls"
				}
				p.remove(*item)
				continue
			}
			pending = item
			continue
		}
		if pending == nil {
			if lastOutput == nil {
				return "orphan_output"
			}
			if itemID.Str != "" && p.keptItemIDs[itemID.Str] && itemID.Str != gjson.Get(lastOutput.raw, "id").Str {
				return "repeated_item_id"
			}
			separated := item.index != items[i-1].index+1
			detail, completion := replay.compare(lastCall, lastOutput, item)
			if detail == "content" && lastCall == &items[0] && items[1].output &&
				items[len(items)-1].index-items[1].index == len(items)-2 &&
				p.groupTextReports(lastCall, lastOutput, items[i:], &replay) {
				return ""
			}
			if detail != "" {
				p.outputConflict = []zap.Field{zap.String("output_difference", detail), zap.Bool("separated", separated)}
				p.outputConflict = append(p.outputConflict, replay.conflict...)
				return "conflicting_outputs"
			}
			if completion != noCompletion {
				// A collapsed, repeated call/result pair no longer owns a
				// result slot. Never upgrade a different execution in its place.
				replacement, edited := p.edits[lastOutput.index]
				if edited && replacement == "" {
					return "ambiguous_completion"
				}
				if completion == useFullResult {
					if edited {
						p.edits[item.index] = replacement
					}
					p.remove(*lastOutput)
					lastOutput = item
					replay = toolOutputReplay{}
				} else {
					p.remove(*item)
				}
				p.completedOutputs++
				continue
			}
			if separated {
				p.separatedOutputs++
			}
			if lastOutput.raw != item.raw {
				p.equivalentOutputs++
			}
			p.remove(*item)
			continue
		}
		if pending.kind != item.kind {
			return "type_mismatch"
		}
		if name := gjson.Get(item.raw, "name").String(); name != "" && name != gjson.Get(pending.raw, "name").String() {
			return "name_mismatch"
		}
		// A repeated contiguous two-item block is the existing retransmission
		// case. A turn boundary, another item or a changed output is significant.
		if lastOutput != nil && lastCall.index+1 == lastOutput.index && lastOutput.index+1 == pending.index &&
			pending.index+1 == item.index && sameToolItem(lastCall.raw, pending.raw) && sameToolItem(lastOutput.raw, item.raw) {
			p.remove(*pending)
			p.remove(*item)
		} else {
			// Item IDs can be independently referenced. Never silently reuse
			// or rewrite an existing item ID to disambiguate two commands.
			for _, part := range []*historyToolItem{pending, item} {
				if itemID := gjson.Get(part.raw, "id").Str; itemID != "" {
					if p.keptItemIDs[itemID] {
						return "repeated_item_id"
					}
					p.keptItemIDs[itemID] = true
				}
			}
			pairs++
			if pairs > 1 {
				replacement := p.nextID(id, pairs)
				p.edits[pending.index] = replacement
				p.edits[item.index] = replacement
				p.renamed++
			}
		}
		lastCall, lastOutput, pending = pending, item, nil
		replay = toolOutputReplay{}
	}
	if pending != nil {
		return "missing_output"
	}
	return ""
}

// Write the complete plan only after all IDs have been validated. Copy
// unaffected items verbatim, including large integers and escaped strings.
func (p *toolHistoryPlan) apply(ctx context.Context, body []byte, input gjson.Result) ([]byte, error) {
	if input.Index <= 0 || input.Index+len(input.Raw) > len(body) {
		return body, errToolHistoryOffset
	}
	const block = `{"type":"input_text","text":`
	// All report payloads are already in body. Reserve at most one
	// input_text wrapper, its delimiter and array framing per part.
	size := len(body) + p.reportParts*(len(block)+4)
	for _, id := range p.edits {
		size += len(id)
	}
	if err := httputil.ReserveRequestBodyMemory(ctx, int64(size)); err != nil {
		return body, err
	}
	out := make([]byte, 0, size)
	out = append(out, body[:input.Index+1]...)
	index := 0
	written := false
	valid := true
	input.ForEach(func(_, item gjson.Result) bool {
		id, edit := p.edits[index]
		index++
		if edit && id == "" {
			return true
		}
		if written {
			out = append(out, ',')
		}
		written = true
		if reports := p.reports[index-1]; len(reports) != 0 {
			slot := gjson.Get(item.Raw, "output")
			if edit || slot.Index <= 0 || slot.Index+len(slot.Raw) > len(item.Raw) {
				valid = false
				return false
			}
			out = append(out, item.Raw[:slot.Index]...)
			out = append(out, '[')
			for i, raw := range reports {
				if i != 0 {
					out = append(out, ',')
				}
				if raw[0] == '[' {
					// Only nonempty arrays of plain input_text are admitted.
					out = append(out, raw[1:len(raw)-1]...)
				} else {
					out = append(out, block...)
					out = append(out, raw...)
					out = append(out, '}')
				}
			}
			out = append(out, ']')
			out = append(out, item.Raw[slot.Index+len(slot.Raw):]...)
			return true
		}
		if !edit {
			out = append(out, item.Raw...)
			return true
		}
		slot := gjson.Get(item.Raw, "call_id")
		if slot.Type != gjson.String || slot.Index <= 0 || slot.Index+len(slot.Raw) > len(item.Raw) {
			valid = false
			return false
		}
		out = append(out, item.Raw[:slot.Index]...)
		out = append(out, '"')
		out = append(out, id...)
		out = append(out, '"')
		out = append(out, item.Raw[slot.Index+len(slot.Raw):]...)
		return true
	})
	if !valid {
		httputil.ReleaseRequestBodyMemory(ctx, int64(size))
		return body, errToolHistoryOffset
	}
	return append(out, body[input.Index+len(input.Raw)-1:]...), nil
}

func normalizeWSToolHistory(payload []byte, log *zap.Logger) ([]byte, error) {
	// WebSocket frames have their own size and replay limits. Do not hold an
	// HTTP body reservation across the lifetime of the WebSocket connection.
	body, _, err := normalizeResponsesToolHistory(context.Background(), payload, log)
	if err != nil {
		return nil, service.NewOpenAIWSClientCloseError(websocket.StatusPolicyViolation, err.Error(), err)
	}
	return body, nil
}
