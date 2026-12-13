package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const chatContentPolicyCode = "content_policy_violation"

// This verdict belongs to the request. It must never be retried or counted
// against the health of the account that returned it.
var ErrChatContentPolicy = errors.New("chat request rejected by content policy")

func isChatContentPolicy(payload []byte, message string) bool {
	for _, path := range []string{"response.error.code", "error.code", "code", "response.error.type", "error.type"} {
		if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(payload, path).String()), chatContentPolicyCode) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(message), "violating our usage policy")
}

func isZCodeChatClient(r *http.Request) bool {
	if r == nil {
		return false
	}
	ua := strings.ToLower(strings.TrimSpace(r.UserAgent()))
	return ua == "zcode" || strings.HasPrefix(ua, "zcode/")
}

// A top-level SSE error is reduced to a string by the OpenAI-compatible
// adapter used by ZCode. Its empty-result handler recognizes content_filter.
// Keep diagnostic fields on the choice, outside the generated content.
func writeChatContentPolicy(c *gin.Context, message, model string, allowFilter bool, state *apicompat.ResponsesEventToChatState) error {
	MarkResponseCommitted(c)
	MarkAPIKeyGroupRouteAuditRejected(c.Request.Context())
	errorprivacy.MarkRequestReason(c.Request, errorprivacy.ContentPolicy)
	diagnostic := sanitizeUpstreamErrorMessage(message)
	if diagnostic == "" {
		diagnostic = chatContentPolicyCode
	}
	clientMessage := errorprivacy.ContentPolicyMessage(c.Request.Context())
	public := gin.H{"type": "invalid_request_error", "code": chatContentPolicyCode, "message": clientMessage}
	filtered := allowFilter && isZCodeChatClient(c.Request)
	if !filtered && !c.Writer.Written() {
		MarkOpsRequestScopedError(c, "invalid_request_error")
		c.JSON(http.StatusBadRequest, gin.H{"error": public})
		return ErrChatContentPolicy
	}
	MarkOpsStreamErrorValue(c, OpsStreamError{
		ErrType: "invalid_request_error", Code: chatContentPolicyCode, Message: diagnostic,
		IntendedStatus: http.StatusBadRequest, RequestScoped: true,
	})
	if filtered {
		if !c.Writer.Written() {
			c.Header("Content-Type", "text/event-stream")
			c.Header("Cache-Control", "no-cache")
			c.Header("X-Accel-Buffering", "no")
		}
		if state == nil {
			// An HTTP refusal can arrive before the converter has been started.
			state = apicompat.NewResponsesEventToChatState()
		}
		data, _ := json.Marshal(gin.H{
			"id": state.ID, "object": "chat.completion.chunk", "created": state.Created, "model": model,
			"choices": []gin.H{{"index": 0, "delta": gin.H{}, "finish_reason": "content_filter", "error": public}},
		})
		_, _ = fmt.Fprintf(c.Writer, "data: %s\n\ndata: [DONE]\n\n", data)
	} else {
		_, _ = fmt.Fprint(c.Writer, buildChatStreamErrorSSE(chatContentPolicyCode, clientMessage))
	}
	c.Writer.Flush()
	return ErrChatContentPolicy
}
