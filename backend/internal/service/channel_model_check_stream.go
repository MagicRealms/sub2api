package service

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// Count the decoded answer separately from the SSE framing. One token can be
// wrapped in hundreds of bytes of metadata. Never keep the full event stream.
const checkSVGReplyLimit = 2 << 20

type checkSVGStream struct {
	started, finished     bool
	limited               bool
	received              int
	line, data            []byte
	event                 string
	delta, done, doneItem strings.Builder
	final                 string
	sample                CheckSample
}

// A local write can contain half a UTF-8 character, one event, or many events.
// On error continue draining the gateway so that it can finalize usage once.
func (a *checkSVGStream) write(chunk []byte) {
	if a.sample.Reason != "" {
		return
	}
	a.received += len(chunk)
	if a.received > 32<<20 {
		a.sample.Reason = "tooLarge"
		return
	}
	for len(chunk) > 0 && a.sample.Reason == "" {
		line, rest, complete := bytes.Cut(chunk, []byte{'\n'})
		if len(a.line)+len(line) > checkSVGReplyLimit {
			a.sample.Reason = "tooLarge"
			return
		}
		a.line = append(a.line, line...)
		if !complete {
			return
		}
		a.readLine(bytes.TrimSuffix(a.line, []byte{'\r'}))
		a.line = a.line[:0]
		chunk = rest
	}
}

func (a *checkSVGStream) readLine(line []byte) {
	if len(line) == 0 {
		a.dispatch()
		return
	}
	field, payload, _ := bytes.Cut(line, []byte{':'})
	payload = bytes.TrimPrefix(payload, []byte{' '})
	switch string(field) {
	case "event":
		a.event = string(payload)
	case "data":
		// Also accept compatible servers that omit blank event separators.
		if len(a.data) > 0 && json.Valid(a.data) {
			a.dispatch()
		}
		if len(a.data)+len(payload)+1 > checkSVGReplyLimit {
			a.sample.Reason = "tooLarge"
			return
		}
		a.data = append(a.data, payload...)
		a.data = append(a.data, '\n')
	}
}

func (a *checkSVGStream) appendText(dst *strings.Builder, text string) {
	if dst.Len()+len(text) > checkSVGReplyLimit {
		a.sample.Reason = "tooLarge"
		return
	}
	_, _ = dst.WriteString(text)
}

func (a *checkSVGStream) dispatch() {
	raw, event := bytes.TrimSpace(a.data), a.event
	a.data, a.event = a.data[:0], ""
	if len(raw) == 0 || a.sample.Reason != "" {
		return
	}
	if bytes.Equal(raw, []byte("[DONE]")) {
		a.finished = true
		return
	}
	if !json.Valid(raw) {
		a.sample.Reason = "badResponse"
		return
	}
	v := gjson.ParseBytes(raw)
	if typ := v.Get("type").String(); typ != "" {
		event = typ
	}
	if err := v.Get("error"); err.Exists() && err.Type != gjson.Null {
		a.sample.Reason = "truncated"
		return
	}
	switch event {
	case "error", "response.failed", "response.cancelled", "response.canceled":
		a.sample.Reason = "truncated"
	case "response.refusal.delta", "response.refusal.done":
		a.sample.Reason = "refused"
	case "response.output_text.delta":
		a.sample.Protocol = "Responses"
		a.appendText(&a.delta, v.Get("delta").String())
	case "response.output_text.done":
		a.sample.Protocol = "Responses"
		a.appendText(&a.done, v.Get("text").String())
	case "response.output_item.done":
		item := v.Get("item")
		if item.Get("type").String() == "message" && item.Get("role").String() == "assistant" {
			a.sample.Protocol = "Responses"
			for _, part := range item.Get("content").Array() {
				if part.Get("type").String() == "refusal" {
					a.sample.Reason = "refused"
					return
				}
				if part.Get("type").String() == "output_text" {
					a.appendText(&a.doneItem, part.Get("text").String())
				}
			}
		}
	case "response.completed", "response.done", "response.incomplete":
		a.finished = true
		a.sample.Protocol = "Responses"
		// Full snapshots repeat prior deltas. An empty terminal snapshot is
		// common on relays and must not discard the already received text.
		resp := v.Get("response")
		if !resp.Exists() {
			resp = v
		}
		var envelope checkEnvelope
		if json.Unmarshal([]byte(resp.Raw), &envelope) != nil {
			a.sample.Reason = "badResponse"
			return
		}
		if len(envelope.Error) != 0 && string(envelope.Error) != "null" {
			a.sample.Reason = "truncated"
			return
		}
		if event == "response.incomplete" || envelope.Status == "incomplete" {
			if envelope.Status == "" {
				envelope.Status = "incomplete"
			}
			if envelope.Status != "incomplete" || !envelope.outputLimited() {
				a.sample.Reason = "truncated"
				return
			}
			a.limited = true
		} else if envelope.Status != "" && envelope.Status != "completed" {
			a.sample.Reason = "truncated"
			return
		}
		a.final = envelope.extract(&a.sample, a.limited)
	case "content_block_start":
		a.sample.Protocol = "Messages"
		if v.Get("content_block.type").String() == "text" {
			a.appendText(&a.delta, v.Get("content_block.text").String())
		}
	case "content_block_delta":
		a.sample.Protocol = "Messages"
		if v.Get("delta.type").String() == "text_delta" {
			a.appendText(&a.delta, v.Get("delta.text").String())
		}
	case "message_delta":
		switch v.Get("delta.stop_reason").String() {
		case "max_tokens":
			a.limited, a.finished = true, true
		case "refusal", "content_filter":
			a.sample.Reason = "refused"
		}
	case "message_stop":
		a.finished = true
	default:
		if choice := v.Get("choices.0"); choice.Exists() {
			if a.sample.Protocol != "" && a.sample.Protocol != "Chat" {
				a.sample.Reason = "truncated"
				return
			}
			a.sample.Protocol = "Chat"
			a.appendChat(&a.delta, choice.Get("delta.content"))
			if content := choice.Get("message.content"); content.Exists() {
				var snapshot strings.Builder
				a.appendChat(&snapshot, content)
				if strings.TrimSpace(snapshot.String()) != "" {
					a.final = snapshot.String()
				}
			}
			if choice.Get("message.refusal").String() != "" || choice.Get("delta.refusal").String() != "" {
				a.sample.Reason = "refused"
			}
			switch choice.Get("finish_reason").String() {
			case "length":
				a.limited, a.finished = true, true
			case "content_filter", "refusal":
				a.sample.Reason = "refused"
			case "stop":
				a.finished = true
			}
		}
	}
}

// Compatible Chat relays can split the answer into typed parts. Never
// concatenate reasoning or the JSON framing into the actual SVG.
func (a *checkSVGStream) appendChat(dst *strings.Builder, content gjson.Result) {
	if content.Type == gjson.String {
		a.appendText(dst, content.String())
	} else if content.IsArray() {
		content.ForEach(func(_, part gjson.Result) bool {
			switch part.Get("type").String() {
			case "", "text", "output_text":
				if text := part.Get("text"); text.Type == gjson.String {
					a.appendText(dst, text.String())
				}
			case "refusal":
				a.sample.Reason = "refused"
			}
			return a.sample.Reason == ""
		})
	}
}

func (a *checkSVGStream) result(deadlineExceeded bool) (CheckSample, string) {
	if len(a.line) > 0 {
		a.readLine(bytes.TrimSuffix(a.line, []byte{'\r'}))
	}
	a.dispatch()
	if deadlineExceeded && !a.finished && (a.sample.Reason == "" || a.sample.Reason == "badResponse") {
		a.sample.Reason = "animationDeadline"
	}
	if a.sample.Reason == "" && !a.finished {
		a.sample.Reason = "truncated"
	}
	if a.sample.Reason != "" {
		return a.sample, ""
	}
	return checkSVGOutputs(a.sample, a.limited, a.final, a.doneItem.String(), a.done.String(), a.delta.String())
}

func checkSVGOutputs(s CheckSample, limited bool, outputs ...string) (CheckSample, string) {
	// A terminal response can repeat only the beginning of the drawing
	// in its final snapshot. Use a complete copy from the same output when
	// it extends that exact prefix. Never join documents or override a
	// rejection, a refusal, a size limit or an incomplete stream.
	var prefix string
	for _, text := range outputs {
		text = strings.TrimSpace(text)
		if text == "" || !strings.HasPrefix(text, prefix) || text == prefix {
			continue
		}
		sample, art := checkSVGText(text, s)
		if limited && sample.Reason == "missingSVG" {
			sample.Reason = "outputLimit"
		}
		if sample.Reason != "truncated" {
			return sample, art
		}
		prefix = text
	}
	switch {
	case limited && prefix == "":
		s.Reason = "outputLimitEmpty"
	case limited:
		s.Reason = "outputLimit"
	case prefix != "":
		s.Reason = "truncated"
	default:
		s.Reason = "emptyOutput"
	}
	return s, ""
}
