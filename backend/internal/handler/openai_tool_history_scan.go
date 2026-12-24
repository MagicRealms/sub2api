package handler

import (
	"bytes"
	"context"
	"unsafe"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Keep the normal path to a single read-only scan. Never alter a request
// solely because the same tool, arguments or output occurs multiple times.
func normalizeResponsesToolHistory(ctx context.Context, body []byte, log *zap.Logger) ([]byte, int, error) {
	if !bytes.Contains(body, []byte("call_id")) && !service.JSONMayEscapePlainASCII(body) {
		return body, 0, nil
	}
	// All borrowed strings stay within this synchronous scan.
	root := gjson.Parse(unsafe.String(unsafe.SliceData(body), len(body)))
	input := root.Get("input")
	if !input.IsArray() {
		return body, 0, nil
	}
	seen := make(map[string]uint8)
	duplicates := make(map[string][]historyToolItem)
	var order []string
	input.ForEach(func(_, item gjson.Result) bool {
		id := item.Get("call_id")
		if id.Type != gjson.String || id.Str == "" {
			return true
		}
		kind, output := historyToolKind(item.Get("type").String())
		if kind == "" {
			return true
		}
		side := uint8(1)
		if output {
			side = 2
		}
		if seen[id.Str]&side != 0 {
			if _, exists := duplicates[id.Str]; !exists {
				duplicates[id.Str] = nil
				order = append(order, id.Str)
			}
		}
		seen[id.Str] |= side
		return true
	})
	if len(order) == 0 {
		return body, 0, nil
	}
	// A duplicate ID is not a protocol violation on its own. If we cannot
	// assign every result safely, discard the entire edit plan. The upstream
	// may know more (in particular for persisted responses). Keep the normal
	// ownership, moderation, tool-context and billing checks on this request.
	passthrough := func(reason string, details ...zap.Field) ([]byte, int, error) {
		details = append(details, zap.String("reason", reason), zap.Int("duplicate_ids", len(order)))
		log.Info("openai.duplicate_tool_history_passthrough", details...)
		return body, 0, nil
	}
	// Duplicate JSON keys can give different parsers different views of the
	// same request. They are unrelated to reuse of a call_id across items.
	if !hasUniqueJSONMembers(body) {
		return body, 0, errAmbiguousToolHistoryJSON
	}
	if root.Get("previous_response_id").String() != "" || root.Get("conversation").Type != gjson.Null ||
		root.Get("store").Bool() || root.Get("background").Bool() {
		return passthrough("external_history")
	}

	plan := toolHistoryPlan{
		edits: make(map[int]string), reserved: make(map[string]bool),
		references: make(map[string]bool), keptItemIDs: make(map[string]bool),
	}
	index := 0
	badReference := false
	input.ForEach(func(_, item gjson.Result) bool {
		pos := index
		index++
		typ := item.Get("type").String()
		itemID := item.Get("id")
		if itemID.Type == gjson.String {
			plan.reserved[historyIDKey(itemID.Str)] = true
		}
		if typ == "item_reference" {
			if itemID.Type != gjson.String || itemID.Str == "" {
				badReference = true
				return false
			}
			plan.references[historyIDKey(itemID.Str)] = true
		}
		for _, key := range []string{"tool_call_id", "item_id"} {
			if ref := item.Get(key); ref.Type == gjson.String && ref.Str != "" {
				plan.references[historyIDKey(ref.Str)] = true
				plan.reserved[historyIDKey(ref.Str)] = true
			}
		}
		id := item.Get("call_id")
		if id.Type != gjson.String || id.Str == "" {
			return true
		}
		key := historyIDKey(id.Str)
		plan.reserved[key] = true
		kind, output := historyToolKind(typ)
		if kind == "" {
			// An unrelated hosted tool need not veto repair of a local pair.
			plan.references[key] = true
			return true
		}
		if _, ok := duplicates[id.Str]; ok {
			duplicates[id.Str] = append(duplicates[id.Str], historyToolItem{index: pos, kind: kind, output: output, raw: item.Raw})
		}
		return true
	})
	if badReference {
		return passthrough("invalid_reference")
	}
	for _, id := range order {
		if reason := plan.planID(id, duplicates[id]); reason != "" {
			return passthrough(reason, plan.outputConflict...)
		}
	}
	out, err := plan.apply(ctx, body, input)
	if err != nil {
		if err == errToolHistoryOffset {
			return passthrough("invalid_offset")
		}
		return body, 0, err
	}
	if plan.removed > 0 {
		details := []zap.Field{zap.Int("items", plan.removed),
			zap.Int("separated_outputs", plan.separatedOutputs), zap.Int("equivalent_outputs", plan.equivalentOutputs)}
		if len(plan.reports) > 0 {
			details = append(details, zap.Int("paired_reports", len(plan.reports)), zap.Int("report_parts", plan.reportParts))
		}
		if plan.completedOutputs > 0 {
			details = append(details, zap.Int("completed_outputs", plan.completedOutputs))
		}
		log.Info("openai.duplicate_tool_calls_removed", details...)
	}
	if plan.renamed > 0 {
		log.Info("openai.duplicate_tool_calls_remapped", zap.Int("pairs", plan.renamed), zap.Int("duplicate_ids", len(order)))
	}
	return out, len(plan.edits), nil
}
