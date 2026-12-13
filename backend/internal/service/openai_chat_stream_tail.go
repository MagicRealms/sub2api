package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/tidwall/gjson"
)

// Only a [DONE] frame may use these proofs. Normal Responses terminals, EOF,
// timeouts and errors retain the regular bridge's handling. Keep a digest,
// not a second copy of streamed text. Ambiguous output disables inference.
type chatStreamTail struct {
	enabled, blocked      bool
	recent                [5]string
	status, finish, proof string
	responseID            string
	usage                 *apicompat.ResponsesUsage
	text                  hash.Hash
	textIndex             int
	textID                string
	textClosed            bool
	tools                 map[int]*chatTailTool
}

type chatTailTool struct {
	id, name, callID, kind string
	argsDone, itemDone     bool
}

func (t *chatStreamTail) push(label string) {
	copy(t.recent[:], t.recent[1:])
	t.recent[len(t.recent)-1] = label
}

func (t *chatStreamTail) diagnostic() string {
	return fmt.Sprintf(" tail=%s status=%s finish=%s proof=%s blocked=%t",
		strings.TrimLeft(strings.Join(t.recent[:], ","), ","), t.status, t.finish, t.proof, t.blocked)
}

// Log only protocol constants. Even the type, status and finish_reason fields
// can contain arbitrary upstream data.
func chatTailLabel(name string) string {
	switch name {
	case "response.output_item.added", "response.output_item.done", "response.content_part.added", "response.content_part.done",
		"response.output_text.delta", "response.output_text.done", "response.output_text.annotation.added",
		"response.function_call_arguments.delta", "response.function_call_arguments.done",
		"response.custom_tool_call_input.delta", "response.custom_tool_call_input.done",
		"response.reasoning_text.delta", "response.reasoning_text.done", "response.reasoning_summary_text.delta", "response.reasoning_summary_text.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done", "response.refusal.delta", "response.refusal.done",
		"response.usage", "response.usage.updated", "ping", "heartbeat", "message", "response":
		return name
	}
	if openAIStreamEventIsMetadata(name) || isOpenAICompatResponsesTerminalEvent(name) {
		return name
	}
	return "other"
}

func (t *chatStreamTail) observe(e *apicompat.ResponsesStreamEvent, payload string) {
	if !t.enabled {
		return
	}
	usage := e.Usage
	if e.Response != nil && e.Response.Usage != nil {
		usage = e.Response.Usage
	}
	if usage != nil && (t.usage == nil || usage.InputTokens > 0 || usage.OutputTokens > 0) {
		t.usage = usage
	}
	label := chatTailLabel(e.Type)
	root := gjson.Parse(payload)
	if label == "other" {
		// A short fingerprint distinguishes recurring unknown event names
		// without placing any free-form upstream strings in diagnostics.
		switch {
		case e.Type != "":
			sum := sha256.Sum256([]byte(e.Type))
			label = fmt.Sprintf("other_%x", sum[:4])
		case root.Get("data").IsObject():
			label = "wrapped_data"
		case root.Get("finish_reason").Exists():
			label = "untyped_finish"
		}
	}
	if e.Type == "" || e.Type == "message" {
		switch {
		case root.Get("error").Type != gjson.Null:
			label = "untyped_error"
		case root.Get("choices").Exists():
			label = "chat.chunk"
		case e.Response != nil || root.Get("object").String() == "response":
			label = "response"
		case e.Usage != nil && chatPreludeFields(root, " type usage "):
			label = "usage"
		}
	}
	t.push(label)
	if isOpenAICompatResponsesTerminalEvent(e.Type) {
		return
	}
	if e.Response != nil && e.Response.ID != "" {
		if t.responseID != "" && t.responseID != e.Response.ID {
			t.blocked = true
		}
		t.responseID = e.Response.ID
	}
	if !root.IsObject() || root.Get("error").Type != gjson.Null || root.Get("incomplete_details").Type != gjson.Null ||
		(label != "chat.chunk" && root.Get("choices").Type != gjson.Null) ||
		(root.Get("finish_reason").Type != gjson.Null) ||
		(e.Response != nil && (e.Response.Error != nil || e.Response.IncompleteDetails != nil)) ||
		e.OutputIndex < 0 || e.ContentIndex < 0 || hasDuplicateJSONObjectKeys(root) ||
		(e.Response != nil && hasDuplicateJSONObjectKeys(root.Get("response"))) ||
		(e.Item != nil && hasDuplicateJSONObjectKeys(root.Get("item"))) {
		t.blocked = true
	}
	status := root.Get("status").String()
	if e.Response != nil && e.Response.Status != "" {
		if status != "" && status != e.Response.Status {
			t.blocked = true
		}
		status = e.Response.Status
	}
	switch status {
	case "":
	case "queued", "in_progress":
		t.status = status
		if t.proof != "" {
			t.blocked = true
		}
	case "completed":
		t.status = status
	case "failed", "incomplete", "cancelled", "canceled":
		t.status = status
		t.blocked = true
	default:
		t.status = "other"
		t.blocked = true
	}
	if label == "chat.chunk" {
		t.observeChat(root)
		return
	}
	if t.blocked {
		return
	}
	switch label {
	case "response.output_text.delta", "response.output_text.done", "response.content_part.added", "response.content_part.done":
		if !t.message(e.OutputIndex, e.ItemID) || e.ContentIndex != 0 {
			t.blocked = true
			return
		}
		switch e.Type {
		case "response.output_text.delta":
			if t.textClosed || t.finish != "" || t.status == "completed" {
				t.blocked = true
				return
			}
			t.text.Write([]byte(e.Delta))
		case "response.output_text.done":
			t.closeText(e.Text, "text_done")
		case "response.content_part.added":
			if e.Part == nil || e.Part.Type != "output_text" || e.Part.Text != "" || t.textClosed {
				t.blocked = true
			}
		case "response.content_part.done":
			if e.Part == nil || e.Part.Type != "output_text" {
				t.blocked = true
				return
			}
			t.closeText(e.Part.Text, "part_done")
		}
	case "response.output_item.added", "response.output_item.done":
		t.observeItem(e)
	case "response.function_call_arguments.delta", "response.function_call_arguments.done", "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done":
		tool := t.tools[e.OutputIndex]
		if tool == nil || tool.argsDone || tool.itemDone || t.finish != "" || t.status == "completed" ||
			(e.ItemID != "" && tool.id != "" && e.ItemID != tool.id) ||
			(e.CallID != "" && tool.callID != e.CallID) || (tool.kind == "function_call") != strings.HasPrefix(e.Type, "response.function_call_arguments.") {
			t.blocked = true
		}
	case "response", "response.metadata", "codex.response.metadata":
		if e.Delta != "" || e.Item != nil || e.Part != nil || e.Text != "" || e.Arguments != "" || e.Input != "" {
			t.blocked = true
			return
		}
		if label == "response" && status != "completed" {
			t.blocked = true
			return
		}
		if status == "completed" {
			r := e.Response
			if r == nil {
				r = &apicompat.ResponsesResponse{}
				if root.Get("object").String() != "response" || json.Unmarshal([]byte(payload), r) != nil {
					t.blocked = true
					return
				}
			}
			if (r.ID != "" && t.responseID != "" && r.ID != t.responseID) || !t.matchesOutput(r.Output) {
				t.blocked = true
				return
			}
			t.proof = "response_status"
		}
	case "ping", "heartbeat", "keepalive", "codex.rate_limits", "response.usage", "response.usage.updated", "usage", "response.output_text.annotation.added":
		if e.Delta != "" || e.Item != nil || e.Part != nil || e.Text != "" || e.Arguments != "" || e.Input != "" {
			t.blocked = true
		}
	case "response.created", "response.queued", "response.in_progress", "response.reasoning_text.delta", "response.reasoning_text.done",
		"response.reasoning_summary_text.delta", "response.reasoning_summary_text.done", "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		if t.proof != "" {
			t.blocked = true
		}
	default:
		t.blocked = true
	}
}

func (t *chatStreamTail) message(index int, id string) bool {
	if t.tools[index] != nil {
		return false
	}
	if t.text == nil {
		t.text = sha256.New()
		t.textIndex = index
	}
	if t.textID == "" {
		t.textID = id
	}
	return index == t.textIndex && (id == "" || t.textID == id)
}

func (t *chatStreamTail) closeText(text, proof string) {
	digest := sha256.Sum256([]byte(text))
	if text == "" || t.text == nil || !bytes.Equal(t.text.Sum(nil), digest[:]) {
		t.blocked = true
		return
	}
	t.textClosed = true
	t.proof = proof
}

func (t *chatStreamTail) matchesOutput(items []apicompat.ResponsesOutput) bool {
	sawMessage := false
	for _, item := range items {
		if item.Type == "reasoning" {
			continue
		}
		if sawMessage || item.Type != "message" || (item.Status != "" && item.Status != "completed") || (item.Role != "" && item.Role != "assistant") ||
			(t.textID != "" && item.ID != "" && t.textID != item.ID) || len(item.Content) != 1 || item.Content[0].Type != "output_text" {
			return false
		}
		sawMessage = true
		t.closeText(item.Content[0].Text, "message_done")
	}
	return !t.blocked
}

func (t *chatStreamTail) observeItem(e *apicompat.ResponsesStreamEvent) {
	item := e.Item
	added := e.Type == "response.output_item.added"
	expectedStatus := "completed"
	if added {
		expectedStatus = "in_progress"
	}
	if item == nil || (item.Status != "" && item.Status != expectedStatus) {
		t.blocked = true
		return
	}
	switch item.Type {
	case "reasoning":
		if t.proof != "" {
			t.blocked = true
		}
	case "message":
		if !t.message(e.OutputIndex, item.ID) || (item.Role != "" && item.Role != "assistant") {
			t.blocked = true
			return
		}
		if added {
			if len(item.Content) > 0 || t.textClosed || t.finish != "" {
				t.blocked = true
			}
		} else if !t.matchesOutput([]apicompat.ResponsesOutput{*item}) {
			t.blocked = true
		}
	case "function_call", "custom_tool_call":
		// Check final arguments against the converter after dispatch.
		if !added {
			return
		}
		if t.tools[e.OutputIndex] != nil || t.text != nil && t.textIndex == e.OutputIndex || t.finish != "" ||
			item.CallID == "" || item.Name == "" || item.Arguments != "" || item.Input != "" || len(t.tools) >= 128 {
			t.blocked = true
			return
		}
		if t.tools == nil {
			t.tools = make(map[int]*chatTailTool)
		}
		for _, tool := range t.tools {
			if tool.callID == item.CallID {
				t.blocked = true
				return
			}
		}
		t.tools[e.OutputIndex] = &chatTailTool{id: item.ID, name: item.Name, callID: item.CallID, kind: item.Type}
	default:
		t.blocked = true
	}
}

// The converter can append the missing suffix on arguments.done. Validate
// what was actually emitted, including that suffix, for each parallel call.
func (t *chatStreamTail) verifyTool(e *apicompat.ResponsesStreamEvent, state *apicompat.ResponsesEventToChatState) {
	if !t.enabled || t.blocked {
		return
	}
	tool := t.tools[e.OutputIndex]
	var final string
	switch e.Type {
	case "response.output_item.done":
		if e.Item == nil || (e.Item.Type != "function_call" && e.Item.Type != "custom_tool_call") {
			return
		}
		item := e.Item
		if tool == nil || tool.itemDone || item.Type != tool.kind || item.Name != tool.name || item.CallID != tool.callID ||
			(item.ID != "" && tool.id != "" && item.ID != tool.id) {
			t.blocked = true
			return
		}
		tool.itemDone = true
		final = item.Arguments
		if tool.kind == "custom_tool_call" {
			final = item.Input
		}
	case "response.function_call_arguments.done", "response.custom_tool_call_input.done":
		if tool == nil {
			t.blocked = true
			return
		}
		tool.argsDone = true
		final = e.Arguments
		if tool.kind == "custom_tool_call" {
			final = e.Input
		}
	default:
		return
	}
	if final == "" || final != state.OutputIndexToArguments[e.OutputIndex] ||
		(tool.kind == "function_call" && (!json.Valid([]byte(final)) || !gjson.Parse(final).IsObject())) {
		t.blocked = true
		return
	}
	t.proof = "tool_done"
}

// Some compatible servers switch from Responses events to a Chat stop
// chunk followed by an optional usage-only chunk. Never discard a delta.
func (t *chatStreamTail) observeChat(root gjson.Result) {
	choices := root.Get("choices")
	if !choices.IsArray() || !chatPreludeFields(root, " id type object created model system_fingerprint service_tier choices usage ") ||
		(root.Get("object").Exists() && root.Get("object").String() != "chat.completion.chunk") {
		t.blocked = true
		return
	}
	if chatEmptyArray(choices) && root.Get("usage").IsObject() {
		t.recent[len(t.recent)-1] = "chat.usage"
		return
	}
	if chatRolePrelude(root) && t.text == nil && len(t.tools) == 0 {
		return
	}
	c := choices.Get("0")
	delta := c.Get("delta")
	if choices.Get("#").Int() != 1 || !chatPreludeFields(c, " index delta finish_reason logprobs ") ||
		(c.Get("index").Exists() && c.Get("index").Raw != "0") || t.finish != "" ||
		(delta.Type != gjson.Null && (!chatPreludeFields(delta, " content ") || (delta.Get("content").Type != gjson.Null && !chatEmptyText(delta.Get("content"))))) {
		t.blocked = true
		return
	}
	switch reason := c.Get("finish_reason").String(); reason {
	case "stop", "tool_calls":
		t.finish = reason
		t.proof = "chat_finish"
	case "length", "content_filter":
		t.finish = reason
		t.blocked = true
	default:
		t.finish = "other"
		t.blocked = true
	}
}

func (t *chatStreamTail) complete(state *apicompat.ResponsesEventToChatState) bool {
	if !t.enabled || t.blocked || t.proof == "" || (!state.SawText && !state.SawToolCall) || state.Finalized {
		return false
	}
	if t.text != nil && (!state.SawText || (!t.textClosed && t.finish != "stop" && t.proof != "response_status")) {
		return false
	}
	if (t.finish == "stop" && state.SawToolCall) || (t.finish == "tool_calls" && !state.SawToolCall) ||
		len(t.tools) != state.NextToolCallIndex {
		return false
	}
	for _, tool := range t.tools {
		if !tool.itemDone && !(tool.argsDone && (t.finish == "tool_calls" || t.proof == "response_status")) {
			return false
		}
	}
	if t.usage != nil {
		state.Usage = apicompat.ChatUsageFromResponsesUsage(t.usage)
	}
	return true
}
