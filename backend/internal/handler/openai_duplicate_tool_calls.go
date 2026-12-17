package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"unsafe"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/coder/websocket"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

var errConflictingToolCall = errors.New("conflicting duplicate tool call_id")

// Only an identical retransmission of a complete, local history pair is safe
// to collapse. Never invent a call, rename an ID, or replay a tool.
func normalizeResponsesToolHistory(body []byte) ([]byte, int, error) {
	if !bytes.Contains(body, []byte("call_id")) && !service.JSONMayEscapePlainASCII(body) {
		return body, 0, nil
	}
	// The results only live during this synchronous scan, as in parseOpenAIResponsesIngressFields.
	root := gjson.Parse(unsafe.String(unsafe.SliceData(body), len(body)))
	input := root.Get("input")
	if !input.IsArray() {
		return body, 0, nil
	}

	type pair struct {
		kind, call, output   string
		duplicate, ambiguous bool
	}
	pairs := make(map[string]*pair)
	var skip map[int]bool
	var index int
	var external bool
	input.ForEach(func(_, item gjson.Result) bool {
		index++
		kind := item.Get("type").String()
		if kind == "item_reference" {
			external = true
			return true
		}
		id := item.Get("call_id")
		if id.Type != gjson.String || id.Str == "" {
			return true
		}
		output := false
		switch kind {
		case "function_call_output", "custom_tool_call_output":
			kind = kind[:len(kind)-len("_output")]
			output = true
		case "function_call", "custom_tool_call":
		default:
			external = true
			return true
		}
		p := pairs[id.Str]
		if p == nil {
			p = &pair{kind: kind}
			pairs[id.Str] = p
		}
		if p.kind != kind {
			p.ambiguous = true
		}
		slot := &p.call
		if output {
			slot = &p.output
		}
		if *slot == "" {
			if !output && p.output != "" {
				p.ambiguous = true
			}
			*slot = item.Raw
			return true
		}
		p.duplicate = true
		if !sameToolItem(*slot, item.Raw) {
			p.ambiguous = true
		}
		if skip == nil {
			skip = make(map[int]bool)
		}
		skip[index] = true
		return true
	})
	if len(skip) == 0 {
		return body, 0, nil
	}
	if external || root.Get("previous_response_id").String() != "" || root.Get("conversation").Exists() || !hasUniqueJSONMembers(body) {
		return body, 0, errConflictingToolCall
	}
	for _, p := range pairs {
		if p.duplicate && (p.ambiguous || p.call == "" || p.output == "") {
			return body, 0, errConflictingToolCall
		}
	}
	// Preserve untouched JSON bytes (including large integers) and the original ordering.
	if input.Index <= 0 || input.Index+len(input.Raw) > len(body) {
		return body, 0, errConflictingToolCall
	}
	out := make([]byte, 0, len(body))
	out = append(out, body[:input.Index+1]...)
	index = 0
	input.ForEach(func(_, item gjson.Result) bool {
		index++
		if !skip[index] {
			if index > 1 {
				out = append(out, ',')
			}
			out = append(out, item.Raw...)
		}
		return true
	})
	out = append(out, body[input.Index+len(input.Raw)-1:]...)
	return out, len(skip), nil
}

func sameToolItem(a, b string) bool {
	if a == b {
		return true
	}
	var left, right bytes.Buffer
	return json.Compact(&left, []byte(a)) == nil && json.Compact(&right, []byte(b)) == nil && bytes.Equal(left.Bytes(), right.Bytes())
}

func normalizeWSToolHistory(payload []byte, log *zap.Logger) ([]byte, error) {
	body, n, err := normalizeResponsesToolHistory(payload)
	if err != nil {
		log.Warn("openai.duplicate_tool_call_conflict")
		return nil, service.NewOpenAIWSClientCloseError(websocket.StatusPolicyViolation, err.Error(), err)
	}
	if n > 0 {
		log.Info("openai.duplicate_tool_calls_removed", zap.Int("items", n))
	}
	return body, nil
}
