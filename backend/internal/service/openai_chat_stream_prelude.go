package service

import (
	"strings"

	"github.com/tidwall/gjson"
)

// Check both sides of the conversion. Chat decoding may discard extensions
// that indicate server-side state or tools with side effects.
func chatBridgeReplaySafe(body []byte) bool {
	// The read-only view stays local to this check, even for large payloads.
	root := gjson.Parse(openAIWSPayloadStringView(body))
	if !root.IsObject() {
		return false
	}
	for _, key := range []string{"previous_response_id", "conversation", "cachedContent", "cached_content"} {
		if root.Get(key).Type != gjson.Null {
			return false
		}
	}
	for _, key := range []string{"store", "background"} {
		if v := root.Get(key); v.Type != gjson.Null && v.Type != gjson.False {
			return false
		}
	}
	tools := root.Get("tools")
	if tools.Type != gjson.Null {
		if !tools.IsArray() {
			return false
		}
		safe := true
		tools.ForEach(func(_, tool gjson.Result) bool {
			safe = tool.Get("type").String() == "function"
			return safe
		})
		return safe
	}
	return true
}

func chatPreludeEvent(name string) bool {
	switch name {
	case "ping", "heartbeat", "response.output_item.added", "response.content_part.added", "response.output_text.delta":
		return true
	}
	return openAIStreamEventIsMetadata(name)
}

// Reject unexpected and duplicate fields, including fields the typed
// Responses decoder would silently discard. Only used before first output.
func chatPreludeFields(v gjson.Result, allowed string) bool {
	if !v.IsObject() {
		return false
	}
	seen := make(map[string]bool)
	valid := true
	v.ForEach(func(k, _ gjson.Result) bool {
		key := k.String()
		valid = key != "" && !strings.Contains(key, " ") && strings.Contains(allowed, " "+key+" ") && !seen[key]
		seen[key] = true
		return valid
	})
	return valid
}

func chatEmptyArray(v gjson.Result) bool {
	return v.IsArray() && v.Get("#").Int() == 0
}

func chatEmptyText(v gjson.Result) bool {
	return v.Type == gjson.String && v.Str == ""
}

func chatRolePrelude(v gjson.Result) bool {
	if !chatPreludeFields(v, " id object created model system_fingerprint service_tier choices usage ") ||
		v.Get("object").String() != "chat.completion.chunk" || v.Get("usage").Type != gjson.Null || !v.Get("choices").IsArray() {
		return false
	}
	for _, choice := range v.Get("choices").Array() {
		delta := choice.Get("delta")
		if !chatPreludeFields(choice, " index delta finish_reason logprobs ") ||
			choice.Get("finish_reason").Type != gjson.Null || choice.Get("logprobs").Type != gjson.Null ||
			!chatPreludeFields(delta, " role content ") {
			return false
		}
		if role := delta.Get("role"); role.Exists() && role.String() != "assistant" {
			return false
		}
		if content := delta.Get("content"); content.Type != gjson.Null && !chatEmptyText(content) {
			return false
		}
	}
	return true
}

// Return a bounded diagnostic label. Never put upstream field names or
// customer content in the interruption diagnostic.
func chatStreamPrelude(name, payload string) (string, bool) {
	v := gjson.Parse(payload)
	switch name {
	case "":
		if chatPreludeFields(v, " ") {
			return "empty", true
		}
		if chatRolePrelude(v) {
			return "chat_role", true
		}
	case "response.output_item.added":
		item := v.Get("item")
		return "message_start", chatPreludeFields(v, " type sequence_number output_index item ") &&
			chatPreludeFields(item, " type id role status content ") && item.Get("type").String() == "message" &&
			item.Get("role").String() == "assistant" && chatEmptyArray(item.Get("content")) &&
			(!item.Get("status").Exists() || item.Get("status").String() == "in_progress")
	case "response.content_part.added":
		part := v.Get("part")
		return "text_start", chatPreludeFields(v, " type sequence_number item_id output_index content_index part ") &&
			chatPreludeFields(part, " type text annotations logprobs ") && part.Get("type").String() == "output_text" &&
			chatEmptyText(part.Get("text")) && (!part.Get("annotations").Exists() || chatEmptyArray(part.Get("annotations"))) &&
			(!part.Get("logprobs").Exists() || chatEmptyArray(part.Get("logprobs")))
	case "response.output_text.delta":
		return "empty_delta", chatPreludeFields(v, " type sequence_number item_id output_index content_index delta logprobs ") &&
			chatEmptyText(v.Get("delta")) && (!v.Get("logprobs").Exists() || chatEmptyArray(v.Get("logprobs")))
	default:
		if !chatPreludeEvent(name) {
			break
		}
		if !chatPreludeFields(v, " type sequence_number response metadata rate_limits plan_type credits model id created_at timestamp error usage ") ||
			v.Get("error").Type != gjson.Null || v.Get("usage").Type != gjson.Null {
			break
		}
		if r := v.Get("response"); r.Exists() {
			if !chatPreludeFields(r, " id object created_at status background error incomplete_details instructions max_output_tokens max_tool_calls model output parallel_tool_calls previous_response_id prompt_cache_key prompt_cache_retention reasoning safety_identifier service_tier store temperature text tool_choice tools top_logprobs top_p truncation usage user metadata completed_at conversation prompt ") ||
				r.Get("error").Type != gjson.Null || r.Get("usage").Type != gjson.Null || r.Get("incomplete_details").Type != gjson.Null ||
				(r.Get("output").Exists() && !chatEmptyArray(r.Get("output"))) ||
				r.Get("previous_response_id").Type != gjson.Null || r.Get("conversation").Type != gjson.Null || r.Get("background").Bool() || r.Get("store").Bool() {
				break
			}
			switch r.Get("status").String() {
			case "", "queued", "in_progress":
			default:
				return "other", false
			}
		}
		return name, true
	}
	return "other", false
}
