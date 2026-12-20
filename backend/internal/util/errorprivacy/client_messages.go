package errorprivacy

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	GenericFailure        ClientReason = "gateway_error"
	MaxClientMessageRunes              = 240
	defaultGatewayMessage              = "请求暂时无法完成，请稍后重试。"
)

var (
	ErrUnknownClientReason  = errors.New("unknown gateway error reason")
	ErrInvalidClientMessage = errors.New("use up to 240 characters of plain text without external addresses or credentials")
	publicSiteLink          = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_.:/@-])(?:https?://)?codex\.magicrealms\.top(?:/[a-z0-9_/-]*)?(?:$|[\s！？。，；、）】)\]>,!?;])`)
)

// ClientMessageTemplate describes the editable portion of a public error.
type ClientMessageTemplate struct {
	Reason         ClientReason `json:"reason"`
	DefaultMessage string       `json:"default_message"`
	RecoveryHint   string       `json:"recovery_hint,omitempty"`
}

var messageTemplates = func() []ClientMessageTemplate {
	templates := []ClientMessageTemplate{{Reason: GenericFailure, DefaultMessage: defaultGatewayMessage}}
	for reason, details := range publicErrors {
		suffix := recoverySuffix(reason)
		message := strings.TrimSuffix(details.message, suffix)
		templates = append(templates, ClientMessageTemplate{
			Reason: reason, DefaultMessage: message, RecoveryHint: strings.TrimSpace(suffix),
		})
	}
	sort.Slice(templates, func(i, j int) bool { return templates[i].Reason < templates[j].Reason })
	return templates
}()

func ClientMessageTemplates() []ClientMessageTemplate {
	return append([]ClientMessageTemplate(nil), messageTemplates...)
}

func NormalizeClientMessage(reason ClientReason, message string) (string, error) {
	if _, known := publicErrors[reason]; !known && reason != GenericFailure {
		return "", ErrUnknownClientReason
	}
	message = strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n"))
	if len(message) > MaxClientMessageRunes*utf8.UTFMax || !utf8.ValidString(message) ||
		utf8.RuneCountInString(message) > MaxClientMessageRunes {
		return "", ErrInvalidClientMessage
	}
	checked := publicSiteLink.ReplaceAllString(message, " ")
	if Text(checked) != checked {
		return "", ErrInvalidClientMessage
	}
	for _, char := range message {
		if (unicode.IsControl(char) && char != '\n' && char != '\t') || unicode.Is(unicode.Bidi_Control, char) {
			return "", ErrInvalidClientMessage
		}
	}
	return message, nil
}

func reasonOrGeneric(reason ClientReason) ClientReason {
	if reason == "" {
		return GenericFailure
	}
	return reason
}

func recoverySuffix(reason ClientReason) string {
	switch reason {
	case ContextTooLong:
		return " (context_length_exceeded: prompt is too long)"
	case PreviousResponseUnavailable:
		return " (previous_response_id not found)"
	case ContentPolicy:
		return " (request rejected by content policy)"
	}
	return ""
}

// MessageLookup supplies the editable text for a reason. An empty string uses
// the built-in message. The projector invokes it only for errors.
type MessageLookup func(ClientReason) string
type messageLookupKey struct{}

func WithMessageLookup(ctx context.Context, source func(context.Context, ClientReason) string) context.Context {
	if source == nil || MessageLookupFromContext(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, messageLookupKey{}, MessageLookup(func(reason ClientReason) string {
		return source(ctx, reason)
	}))
}

func MessageLookupFromContext(ctx context.Context) MessageLookup {
	if ctx == nil {
		return nil
	}
	lookup, _ := ctx.Value(messageLookupKey{}).(MessageLookup)
	return lookup
}

func (lookup MessageLookup) message(reason ClientReason) string {
	if lookup == nil {
		return ""
	}
	message := lookup(reason)
	if message != "" {
		suffix := recoverySuffix(reason)
		if suffix != "" && !strings.Contains(message, strings.TrimSpace(suffix)) {
			message += suffix
		}
	}
	return message
}

// ConfiguredCloseReason preserves the gateway's close code and reserves space
// for the protocol's recovery text within the bounded WS close reason.
func ConfiguredCloseReason(ctx context.Context, reason ClientReason, fallback string) string {
	lookup := MessageLookupFromContext(ctx)
	var message string
	if lookup != nil && reason != "" {
		message = lookup(reason)
	}
	if message == "" {
		// The internal duplicate-ID error is also a routing sentinel. Use
		// the same recovery advice on the wire as in the HTTP envelope.
		if reason == DuplicateToolCall {
			return truncateCloseReason(Site+"："+publicErrors[reason].message, 120)
		}
		return CloseReason(fallback)
	}
	message = strings.Join(strings.Fields(message), " ")
	suffix := recoverySuffix(reason)
	message = strings.TrimSpace(strings.TrimSuffix(message, suffix))
	return truncateCloseReason(message, 120-len(suffix)) + suffix
}

// ContentPolicyMessage renders the same public notice for nested Chat
// finish metadata as for ordinary error envelopes. No upstream prose enters it.
func ContentPolicyMessage(ctx context.Context) string {
	message := MessageLookupFromContext(ctx).message(ContentPolicy)
	if message == "" {
		message = publicErrors[ContentPolicy].message
	}
	return Site + "：" + message
}
