package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Some Responses relays wrap a deterministic item rejection in invalid_request.
// Never infer the target from an ID in a prompt, from status alone, or from a
// generic signature error. The ID must also name one historical agent_message.
var agentHistoryFailure = regexp.MustCompile(`(?i)\bthe encrypted content for item (amsg_[a-z0-9_-]{1,128}) could not be verified\.\s*reason:\s*encrypted content hydration failed:\s*encrypted content could not be decrypted or parsed\.?\s*$`)

func rejectedAgentHistoryID(status int, response []byte) string {
	if status != http.StatusBadRequest || !bytes.Contains(response, []byte("amsg_")) || !gjson.ValidBytes(response) {
		return ""
	}
	root := gjson.Parse(openAIWSPayloadStringView(response))
	failure := root.Get("error")
	if !failure.IsObject() || root.Get("usage").Exists() || root.Get("output").Exists() ||
		root.Get("response").Exists() || failure.Get("usage").Exists() || failure.Get("output").Exists() ||
		hasDuplicateJSONObjectKeys(root) || hasDuplicateJSONObjectKeys(failure) {
		return ""
	}
	for _, key := range []string{"type", "code"} {
		switch failure.Get(key).String() {
		case "", "invalid_request", "invalid_request_error", "invalid_encrypted_content", "thinking_signature_invalid":
		default:
			return ""
		}
	}
	msg := failure.Get("message").Str
	match := agentHistoryFailure.FindStringSubmatch(msg)
	lower := strings.ToLower(msg)
	if match == nil || strings.Count(lower, "amsg_") != 1 || strings.Contains(lower, "content_policy") ||
		strings.Contains(lower, "content policy") ||
		strings.Contains(lower, "safety policy") || strings.Contains(lower, "cyber_policy") {
		return ""
	}
	return match[1]
}

// A different route can still use the visible history, but cannot supply the
// missing agent text. Only omit opaque parts of the explicitly rejected item.
// Never substitute a user/assistant message, fabricate tool results or edit
// the caller's buffer. A pending handoff must not disappear from the request.
func agentHistoryParts(item gjson.Result) ([]string, bool) {
	if item.Get("type").Str != "agent_message" || item.Get("call_id").Exists() ||
		item.Get("encrypted_content").Exists() || hasDuplicateJSONObjectKeys(item) {
		return nil, false
	}
	if role := item.Get("role"); role.Exists() && role.Str != "assistant" {
		return nil, false
	}
	if status := item.Get("status").String(); status != "" && status != "completed" {
		return nil, false
	}
	content := gjson.Get(item.Raw, "content")
	if !content.IsArray() || content.Index <= 0 || content.Index+len(content.Raw) > len(item.Raw) {
		return nil, false
	}
	var text []string
	opaque, valid := false, true
	content.ForEach(func(_, part gjson.Result) bool {
		if !part.IsObject() || hasDuplicateJSONObjectKeys(part) || len(text) >= 256 {
			valid = false
			return false
		}
		switch part.Get("type").Str {
		case "input_text":
			valid = part.Get("text").Type == gjson.String && !part.Get("encrypted_content").Exists()
			text = append(text, part.Raw)
		case "encrypted_content":
			valid = part.Get("encrypted_content").Str != "" && len(part.Map()) == 2
			opaque = true
		default:
			valid = false
		}
		return valid
	})
	return text, opaque && valid
}

type agentHistoryEdit struct {
	index  int
	parts  []string
	digest string
}

// A result of nil means no safe change. Keep all other items byte-for-byte,
// including tool call IDs, phase, reasoning, compaction and large integers.
func recoverAgentHistory(ctx context.Context, body []byte, target string, known map[string]struct{}) ([]byte, []string) {
	if ctx.Err() != nil || (target == "" && len(known) == 0) || !gjson.ValidBytes(body) {
		return nil, nil
	}
	root := gjson.Parse(openAIWSPayloadStringView(body))
	input := root.Get("input")
	if !input.IsArray() || input.Index <= 0 || input.Index+len(input.Raw) > len(body) ||
		root.Get("previous_response_id").String() != "" || root.Get("conversation").Type != gjson.Null ||
		root.Get("store").Bool() || root.Get("background").Bool() || hasDuplicateJSONObjectKeys(root) {
		return nil, nil
	}
	edits := make(map[string]agentHistoryEdit)
	seen := make(map[string]bool)
	refs := make(map[string]bool)
	lastInput, index := -1, 0
	valid := true
	input.ForEach(func(_, item gjson.Result) bool {
		id, typ := item.Get("id").Str, item.Get("type").Str
		if typ == "item_reference" && strings.HasPrefix(id, "amsg_") {
			refs[id] = true
		}
		if ref := item.Get("item_id").Str; strings.HasPrefix(ref, "amsg_") {
			refs[ref] = true
		}
		if len(seen)+len(refs) > 4096 || ctx.Err() != nil {
			valid = false
			return false
		}
		if strings.HasPrefix(id, "amsg_") {
			if seen[id] {
				refs[id] = true
			}
			seen[id] = true
			if typ == "agent_message" && (target == "" || target == id) {
				digest := openAIEncryptedContentDigest(item.Raw)
				if _, hit := known[digest]; hit || id == target {
					if parts, ok := agentHistoryParts(item); ok {
						edits[id] = agentHistoryEdit{index: index, parts: parts, digest: digest}
					}
				}
			}
		}
		if ((typ == "message" || typ == "") && item.Get("role").Str == "user" && hasAgentHistoryUserText(item.Get("content"))) ||
			((typ == "function_call_output" || typ == "custom_tool_call_output") && item.Get("call_id").Str != "" && item.Get("output").Type != gjson.Null) {
			if hasDuplicateJSONObjectKeys(item) {
				valid = false
				return false
			}
			lastInput = index
		}
		index++
		return true
	})
	if !valid || len(edits) == 0 {
		return nil, nil
	}
	byIndex := make(map[int][]string)
	var digests []string
	for id, edit := range edits {
		if !refs[id] && edit.index < lastInput {
			byIndex[edit.index] = edit.parts
			digests = append(digests, edit.digest)
		}
	}
	if len(digests) == 0 || httputil.ReserveRequestBodyMemory(ctx, int64(len(body))) != nil {
		return nil, nil
	}
	out := make([]byte, 0, len(body))
	out = append(out, body[:input.Index+1]...)
	index = 0
	written := false
	input.ForEach(func(_, item gjson.Result) bool {
		parts, changed := byIndex[index]
		index++
		if changed && len(parts) == 0 {
			return true
		}
		if written {
			out = append(out, ',')
		}
		written = true
		if !changed {
			out = append(out, item.Raw...)
			return true
		}
		content := gjson.Get(item.Raw, "content")
		out = append(out, item.Raw[:content.Index+1]...)
		for i, part := range parts {
			if i != 0 {
				out = append(out, ',')
			}
			out = append(out, part...)
		}
		out = append(out, item.Raw[content.Index+len(content.Raw)-1:]...)
		return true
	})
	return append(out, body[input.Index+len(input.Raw)-1:]...), digests
}

func hasAgentHistoryUserText(content gjson.Result) bool {
	if content.Type == gjson.String {
		return strings.TrimSpace(content.Str) != ""
	}
	found := false
	if content.IsArray() {
		content.ForEach(func(_, part gjson.Result) bool {
			found = part.Get("type").Str == "input_text" && strings.TrimSpace(part.Get("text").Str) != ""
			return !found
		})
	}
	return found
}

// Isolate this cache from reasoning lineage and other account/key pairs.
// Without explicit session identity, recovery is request-local only.
type openAIAgentHistory struct {
	service   *OpenAIGatewayService
	group     int64
	accountID int64
	scope     string
	tried     bool
	memory    context.Context
	release   func()
}

func (s *OpenAIGatewayService) prepareAgentHistory(ctx context.Context, c *gin.Context, a *Account, body []byte) (*openAIAgentHistory, []byte) {
	if c == nil || c.Request == nil || a == nil || a.Platform != PlatformOpenAI || !bytes.Contains(body, []byte("agent_message")) {
		return nil, body
	}
	memory, release := httputil.WithRequestBodyMemoryScope(ctx)
	state := &openAIAgentHistory{service: s, accountID: a.ID, group: getOpenAIGroupIDFromContext(c), memory: memory, release: release}
	if key := getAPIKeyIDFromContext(c); key > 0 && a.ID > 0 && state.group > 0 {
		if session := explicitOpenAISessionID(c, body); session != "" {
			state.scope = fmt.Sprintf("agent-history:%d:%d:%s", key, a.ID, openAIEncryptedContentDigest(session))
			known := s.invalidEncryptedContentDigestsForAccount(state.group, state.scope, 0, state.accountID)
			if next, matched := recoverAgentHistory(memory, body, "", known); next != nil {
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI] agent_history_reused items=%d", len(matched))
				return state, next
			}
		}
	}
	return state, body
}

func (h *openAIAgentHistory) close() {
	if h != nil {
		h.release()
	}
}

func (h *openAIAgentHistory) retry(c *gin.Context, body []byte, id string, guard *openAIResponsesRejectedFieldRetryState) []byte {
	if h == nil || id == "" || h.tried || h.memory.Err() != nil || c == nil || c.Request == nil ||
		c.Request.Context().Err() != nil || IsResponseCommitted(c) || OpenAICompactKeepaliveAdjustedWrittenSize(c) > 0 ||
		APIKeyGroupRouteBilled(h.memory) || APIKeyGroupRouteBilled(c.Request.Context()) ||
		APIKeyGroupRouteAuditRejected(h.memory) || APIKeyGroupRouteAuditRejected(c.Request.Context()) {
		return nil
	}
	next, digests := recoverAgentHistory(h.memory, body, id, nil)
	if next == nil || h.memory.Err() != nil || c.Request.Context().Err() != nil || OpenAIRouteBudgetExhausted(h.memory) || !guard.Allow(next) {
		return nil
	}
	h.tried = true
	if h.scope != "" {
		h.service.markOpenAIWSInvalidEncryptedContentLineageForAccount(h.group, h.scope, 0, h.accountID, digests, false)
	}
	logger.LegacyPrintf("service.openai_gateway", "[OpenAI] agent_history_recovery retry=1 retained_visible_history=true")
	return next
}
