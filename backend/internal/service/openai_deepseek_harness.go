package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// DeepSeek Harness uses this product token in its native and pi-ai adapters.
func isDeepSeekHarnessRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	agent := strings.TrimSpace(c.Request.UserAgent())
	name, version, hasVersion := strings.Cut(agent, "/")
	return hasVersion && version != "" && version[0] > ' ' && strings.EqualFold(name, "deepseek-harness")
}

func normalizeDeepSeekHarnessChatTools(request *apicompat.ChatCompletionsRequest) {
	// pi-ai explicitly emits the default strict:false on Responses function
	// definitions. Omit it on Chat fallback so providers without strict mode
	// can accept the same schema. Preserve explicit strict:true.
	for i := range request.Tools {
		function := request.Tools[i].Function
		if function != nil && function.Strict != nil && !*function.Strict {
			function.Strict = nil
		}
	}
}

// The generic pi-ai Chat preset uses OpenAI's request fields for custom URLs.
// DeepSeek Chat reads max_tokens and does not expose a store option.
func normalizeDeepSeekHarnessChatBody(body []byte) ([]byte, error) {
	if limit := gjson.GetBytes(body, "max_completion_tokens"); limit.Exists() {
		var err error
		// A null limit has no effect. Keep a supplied max_tokens in this case.
		if limit.Type != gjson.Null {
			body, err = sjson.SetRawBytes(body, "max_tokens", []byte(limit.Raw))
			if err != nil {
				return nil, err
			}
		}
		body, err = sjson.DeleteBytes(body, "max_completion_tokens")
		if err != nil {
			return nil, err
		}
	}
	if gjson.GetBytes(body, "store").Type == gjson.False {
		return sjson.DeleteBytes(body, "store")
	}
	return body, nil
}

// The pinned pi-ai reader ends a successful stream on response.completed.
// Only normalize a legacy alias that explicitly confirms completion.
func normalizeDeepSeekHarnessResponsesDone(data []byte) ([]byte, bool) {
	if !gjson.ValidBytes(data) || gjson.GetBytes(data, "response.status").String() != "completed" {
		return data, false
	}
	for _, field := range gjson.GetManyBytes(data, "error", "response.error", "response.incomplete_details") {
		if field.Type != gjson.Null {
			return data, false
		}
	}
	normalized, err := sjson.SetBytes(data, "type", "response.completed")
	if err != nil {
		return data, false
	}
	return normalized, true
}
