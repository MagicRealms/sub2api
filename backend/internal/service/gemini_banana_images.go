package service

import (
	"crypto/sha256"
	"strings"

	"github.com/tidwall/gjson"
)

// The intermediate text protocol drops Gemini's size fields. Carry only
// supported tiers, never infer a billable size from a user's prompt.
func geminiCompatImageSize(body []byte) string {
	size := extractGeminiImageInputSize(body)
	if size == "" {
		size = gjson.GetBytes(body, "image_size").String()
	}
	if size == "" {
		size = gjson.GetBytes(body, "size").String()
	}
	switch strings.ToUpper(strings.TrimSpace(size)) {
	case ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K, ImageBillingSize8K:
		return strings.ToUpper(strings.TrimSpace(size))
	}
	return ""
}

// Gemini may repeat a complete image in several SSE events. Only the first
// candidate is delivered by the OpenAI adapter. Use the same visible image
// parts for the stream, the JSON response and the billing count.
type geminiBananaImages struct {
	seen map[[sha256.Size]byte]struct{}
}

func (images *geminiBananaImages) prepare(response map[string]any) {
	if images == nil {
		return
	}
	for _, part := range extractGeminiParts(response) {
		inline, ok := part["inlineData"].(map[string]any)
		if !ok {
			inline, ok = part["inline_data"].(map[string]any)
		}
		if !ok {
			continue
		}
		delete(part, "inlineData")
		delete(part, "inline_data")
		if isGeminiThoughtPart(part) {
			continue
		}
		mime, _ := inline["mimeType"].(string)
		if mime == "" {
			mime, _ = inline["mime_type"].(string)
		}
		data, _ := inline["data"].(string)
		if !isGeminiInlineImageMIMEType(mime) || !isValidBase64(data) {
			continue
		}
		digest := sha256.Sum256([]byte(data))
		if _, already := images.seen[digest]; already {
			continue
		}
		if images.seen == nil {
			images.seen = make(map[[sha256.Size]byte]struct{})
		}
		images.seen[digest] = struct{}{}
		text, _ := part["text"].(string)
		part["text"] = text + "![image](data:" + mime + ";base64," + data + ")"
	}
}

// Google defaults ordinary generation to 1K and UPSCALE to 2K. An exact
// per-image token count is stronger evidence than an omitted request size.
func bananaImageSize(result *ForwardResult) string {
	if result.ImageCount > 0 {
		for _, size := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K, ImageBillingSize8K} {
			if result.Usage.ImageOutputTokens == result.ImageCount*nanoBanana3ImageTokens(size) {
				return size
			}
		}
	}
	return ImageBillingSize1K
}

func geminiImageSizeForModel(body []byte, model string) string {
	size := extractGeminiImageInputSize(body)
	if size == "" && IsGeminiNanoBanana3Model(model) {
		for _, path := range []string{"image_config.task", "imageConfig.task", "generationConfig.imageConfig.task", "generation_config.image_config.task"} {
			if strings.EqualFold(gjson.GetBytes(body, path).String(), "upscale") {
				return ImageBillingSize2K
			}
		}
	}
	return size
}
