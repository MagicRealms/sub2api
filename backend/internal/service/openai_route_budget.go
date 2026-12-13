package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Leave headroom under the proxy's 300s idle timeout. A deadline on the
// whole request would also cancel healthy SSE streams and usage drains.
const openAIHeaderWaitLimit = 240 * time.Second
const OpenAIWaitBudgetReason GatewayFailureReason = "upstream_wait_timeout"
const openAIHeaderTimeoutReason GatewayFailureReason = "upstream_header_timeout"

var errOpenAIWaitBudget = errors.New("upstream response header wait budget exhausted")

type openAIRouteBudgetKey struct{}
type openAIRouteBudget struct {
	deadline  time.Time
	sizeClass int
	mu        sync.Mutex
	timedOut  map[string]bool
}

// WithOpenAIRouteBudget preserves the original deadline and endpoint history
// across ordered group re-entry, including the final reserve.
func WithOpenAIRouteBudget(ctx context.Context, started time.Time, bodyBytes int) context.Context {
	if openAIRouteBudgetFrom(ctx) != nil {
		return ctx
	}
	b := &openAIRouteBudget{deadline: started.Add(openAIHeaderWaitLimit)}
	if bodyBytes >= 5<<20 {
		b.sizeClass = 1
	}
	return context.WithValue(ctx, openAIRouteBudgetKey{}, b)
}

func openAIRouteBudgetFrom(ctx context.Context) *openAIRouteBudget {
	if ctx == nil {
		return nil
	}
	b, _ := ctx.Value(openAIRouteBudgetKey{}).(*openAIRouteBudget)
	return b
}

func OpenAIRouteBudgetExhausted(ctx context.Context) bool {
	b := openAIRouteBudgetFrom(ctx)
	return b != nil && !time.Now().Before(b.deadline)
}

func doOpenAIWithHeaderBudget(req *http.Request, send func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	b := openAIRouteBudgetFrom(req.Context())
	if b == nil {
		return send(req)
	}
	if !time.Now().Before(b.deadline) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errOpenAIWaitBudget
	}
	ctx, guard := newOpenAIFirstOutputHeaderGuard(req.Context(), func() {}, b.deadline)
	resp, err := send(req.WithContext(ctx))
	expired := guard.stopHeaderWait()
	if expired || err != nil || resp == nil || resp.Body == nil {
		guard.close()
		if expired && req.Context().Err() == nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			return nil, errOpenAIWaitBudget
		}
		return resp, err
	}
	resp.Body = &openAIRequestContextReadCloser{ReadCloser: resp.Body, cleanup: guard.close}
	return resp, nil
}

func openAIRouteHost(a *Account) string {
	if a == nil || !a.IsOpenAI() {
		return ""
	}
	if a.IsOpenAIOAuthLike() {
		return "chatgpt.com"
	}
	base, err := url.Parse(openAIResponsesAPIKeyBaseURL(a))
	if err != nil || base.Hostname() == "" {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(base.Hostname()), ".")
	if p := base.Port(); p != "" && !(p == "443" && base.Scheme == "https") && !(p == "80" && base.Scheme == "http") {
		host += ":" + p
	}
	return host
}

// ObserveOpenAIRouteResult is a scheduling hint only. Do not persist an
// account ban or infer a provider failure from a client/route deadline.
func (s *OpenAIGatewayService) ObserveOpenAIRouteResult(ctx context.Context, account *Account, model string, err error) {
	b := openAIRouteBudgetFrom(ctx)
	if b == nil || s == nil || account == nil || !account.IsOpenAI() || ctx.Err() != nil {
		return
	}
	state := &s.openaiRouteFailures[b.sizeClass]
	if err == nil {
		state.recordSuccess(account.ID, model)
		return
	}
	var failure *UpstreamFailoverError
	if errors.As(err, &failure) && failure.Reason == openAIHeaderTimeoutReason {
		if hints := s.zcodeTimeoutState(ctx); hints != nil && account.IsOpenAIApiKey() {
			hints.recordCapacityHint(account.ID, model, time.Now(), zcodeHeaderBackoff)
		}
		if host := openAIRouteHost(account); host != "" {
			b.mu.Lock()
			if b.timedOut == nil {
				b.timedOut = make(map[string]bool)
			}
			b.timedOut[host] = true
			b.mu.Unlock()
		}
	} else if _, _, ok := OpenAIUpstreamStreamReadErrorDetails(err); !ok && !errors.Is(err, ErrOpenAIUpstreamStreamTruncated) {
		return
	}
	state.recordFailure(account.ID, model, time.Now())
}

// Called after the scheduler has chosen the eligible pool and top K. Keep
// strict tiers, sticky owners, quota/profit checks and fallback candidates.
// Stable partition avoids re-ranking when every route has the same problem.
func (s *OpenAIGatewayService) preferHealthyOpenAIRoutes(ctx context.Context, req OpenAIAccountScheduleRequest, order []openAIAccountCandidateScore) {
	b := openAIRouteBudgetFrom(ctx)
	if b == nil || len(order) < 2 || s == nil || req.RequireCompact || req.RequiredImageCapability != "" || req.PreviousResponseID != "" || req.GuardianParentAccountID > 0 || req.DisableStickyEscape || IsAccountFinalFallbackAttempt(ctx) {
		return
	}
	state := &s.openaiRouteFailures[b.sizeClass]
	b.mu.Lock()
	defer b.mu.Unlock()
	hints := s.zcodeTimeoutState(ctx)
	history := state.size() > 0 || hints.size() > 0
	if len(b.timedOut) == 0 && !history {
		return
	}
	now := time.Now()
	var deferred []openAIAccountCandidateScore
	n := 0
	for _, item := range order {
		a := item.account
		deferRoute := false
		if a != nil && a.IsOpenAI() {
			deferRoute = len(b.timedOut) > 0 && b.timedOut[openAIRouteHost(a)]
			if history && !deferRoute {
				canonical := canonicalOpenAIAccountSchedulingModel(a, req.RequestedModel)
				deferRoute = state.isBlocked(a.ID, canonical, now) || hints.isBlocked(a.ID, canonical, now)
			}
		}
		if deferRoute {
			deferred = append(deferred, item)
			continue
		}
		order[n] = item
		n++
	}
	copy(order[n:], deferred)
}

type zcodeChatRoutingKey struct{}

// WithZCodeChatRouting scopes the short timeout backoff to stateless
// ZCode streaming Chat requests. It never grants permission to replay.
func WithZCodeChatRouting(ctx context.Context, req *http.Request, body []byte) context.Context {
	if !isZCodeChatClient(req) || !chatBridgeReplaySafe(body) {
		return ctx
	}
	return context.WithValue(ctx, zcodeChatRoutingKey{}, true)
}

const zcodeHeaderBackoff = 30 * time.Second

func (s *OpenAIGatewayService) zcodeTimeoutState(ctx context.Context) *openAIAccountModelTransientState {
	if s == nil || ctx == nil || ctx.Value(zcodeChatRoutingKey{}) != true || IsAccountFinalFallbackAttempt(ctx) {
		return nil
	}
	if b := openAIRouteBudgetFrom(ctx); b != nil {
		return &s.zcodeHeaderTimeouts[b.sizeClass]
	}
	return nil
}

// Retain the original account as a last resort. A single full header
// timeout can cost 90s, so the next ZCode turn need not wait for a second
// consecutive timeout to discover the outage. Ordinary concurrent successes
// do not invalidate this brief hint. Preserve ordering within each pass.
func (s *OpenAIGatewayService) zcodePreferredAccounts(ctx context.Context, req OpenAIAccountScheduleRequest, accounts []*Account) []*Account {
	if len(accounts) < 2 || req.RequireCompact || req.RequiredImageCapability != "" || req.PreviousResponseID != "" || req.GuardianParentAccountID > 0 || req.DisableStickyEscape || req.PreserveStickyBinding {
		return nil
	}
	hints := s.zcodeTimeoutState(ctx)
	if hints == nil || hints.size() == 0 {
		return nil
	}
	now := time.Now()
	var available []*Account
	for i, a := range accounts {
		if a != nil && a.IsOpenAIApiKey() && hints.isBlocked(a.ID, canonicalOpenAIAccountSchedulingModel(a, req.RequestedModel), now) {
			if available == nil {
				available = make([]*Account, 0, len(accounts)-1)
				available = append(available, accounts[:i]...)
			}
			continue
		}
		if available != nil {
			available = append(available, a)
		}
	}
	return available
}
