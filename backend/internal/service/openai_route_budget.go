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

const (
	openAISmallRequest = iota
	openAIMediumRequest
	openAILargeRequest
	openAIRouteSizeClasses
)

const openAILargeRequestBytes = 64 << 20
const openAILargeRetryMinWait = 30 * time.Second

type openAIRouteBudgetKey struct{}
type openAIRouteBudget struct {
	deadline   time.Time
	sizeClass  int
	mu         sync.Mutex
	timedOut   map[string]bool
	replaySafe bool
	replayUsed bool
}

// WithOpenAIRouteBudget preserves the original deadline and endpoint history
// across ordered group re-entry, including the final reserve.
func WithOpenAIRouteBudget(ctx context.Context, started time.Time, bodyBytes int) context.Context {
	if openAIRouteBudgetFrom(ctx) != nil {
		return ctx
	}
	b := &openAIRouteBudget{deadline: started.Add(openAIHeaderWaitLimit)}
	switch {
	case bodyBytes >= openAILargeRequestBytes:
		b.sizeClass = openAILargeRequest
	case bodyBytes >= 5<<20:
		b.sizeClass = openAIMediumRequest
	}
	return context.WithValue(ctx, openAIRouteBudgetKey{}, b)
}

// WithOpenAIRequestBudget classifies the decoded body once, before any
// provider conversion can strip stateful fields. A size alone never grants replay.
func WithOpenAIRequestBudget(ctx context.Context, started time.Time, body []byte) context.Context {
	if openAIRouteBudgetFrom(ctx) != nil {
		return ctx
	}
	ctx = WithOpenAIRouteBudget(ctx, started, len(body))
	if b := openAIRouteBudgetFrom(ctx); b.sizeClass == openAILargeRequest {
		b.replaySafe = chatBridgeReplaySafe(body)
	}
	return ctx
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
	if b == nil {
		return false
	}
	if !time.Now().Before(b.deadline) {
		return true
	}
	if b.sizeClass != openAILargeRequest {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.timedOut) != 0 && !b.largeRetryAllowed(ctx)
}

// Caller holds b.mu. One timeout can consume most of the 240s window.
// Do not start another upload with too little time left for a response.
func (b *openAIRouteBudget) largeRetryAllowed(ctx context.Context) bool {
	return b.replaySafe && !b.replayUsed && !b.timedOut[""] && ctx.Err() == nil &&
		!APIKeyGroupRouteBilled(ctx) && time.Until(b.deadline) >= openAILargeRetryMinWait
}

// The scheduler only ranks candidates. Enforce a single different endpoint
// at the send boundary, including ordered group re-entry and final fallback.
func beginOpenAIUpload(ctx context.Context, account *Account) bool {
	b := openAIRouteBudgetFrom(ctx)
	if b == nil || b.sizeClass != openAILargeRequest {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() != nil || !time.Now().Before(b.deadline) {
		return false
	}
	if len(b.timedOut) == 0 {
		return true
	}
	host := openAIRouteHost(account)
	if !b.largeRetryAllowed(ctx) || host == "" || b.timedOut[host] {
		return false
	}
	b.replayUsed = true
	return true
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
		if hints := s.routeTimeoutState(ctx); hints != nil && account.IsOpenAIApiKey() {
			hints.recordCapacityHint(account.ID, model, time.Now(), routeHeaderBackoff)
		}
		if host := openAIRouteHost(account); host != "" || b.sizeClass == openAILargeRequest {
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
	if b == nil || len(order) < 2 || s == nil || req.RequireCompact || req.RequiredImageCapability != "" || req.PreviousResponseID != "" || req.GuardianParentAccountID > 0 || req.DisableStickyEscape || (b.sizeClass == openAILargeRequest && req.PreserveStickyBinding) || IsAccountFinalFallbackAttempt(ctx) {
		return
	}
	state := &s.openaiRouteFailures[b.sizeClass]
	b.mu.Lock()
	defer b.mu.Unlock()
	hints := s.routeTimeoutState(ctx)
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
	if b := openAIRouteBudgetFrom(ctx); b != nil && b.sizeClass == openAILargeRequest {
		// All eligible large requests already have their own timeout hints.
		return ctx
	}
	if !isZCodeChatClient(req) || !chatBridgeReplaySafe(body) {
		return ctx
	}
	return context.WithValue(ctx, zcodeChatRoutingKey{}, true)
}

const routeHeaderBackoff = 30 * time.Second

func (s *OpenAIGatewayService) routeTimeoutState(ctx context.Context) *openAIAccountModelTransientState {
	if s == nil || ctx == nil || IsAccountFinalFallbackAttempt(ctx) {
		return nil
	}
	if b := openAIRouteBudgetFrom(ctx); b != nil && (ctx.Value(zcodeChatRoutingKey{}) == true ||
		(b.sizeClass == openAILargeRequest && b.replaySafe)) {
		return &s.routeHeaderTimeouts[b.sizeClass]
	}
	return nil
}

// A full header timeout temporarily deprioritizes that account for the
// same model and size class. Keep it as a last resort on a new request.
func (s *OpenAIGatewayService) preferredHeaderTimeoutAccounts(ctx context.Context, req OpenAIAccountScheduleRequest, accounts []*Account) []*Account {
	if len(accounts) < 2 || req.RequireCompact || req.RequiredImageCapability != "" || req.PreviousResponseID != "" || req.GuardianParentAccountID > 0 || req.DisableStickyEscape || req.PreserveStickyBinding {
		return nil
	}
	hints := s.routeTimeoutState(ctx)
	if hints == nil {
		return nil
	}
	b := openAIRouteBudgetFrom(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	if hints.size() == 0 && len(b.timedOut) == 0 {
		return nil
	}
	now := time.Now()
	var available []*Account
	for i, a := range accounts {
		if a != nil && ((b.sizeClass == openAILargeRequest && len(b.timedOut) > 0 && b.timedOut[openAIRouteHost(a)]) ||
			(a.IsOpenAIApiKey() && hints.isBlocked(a.ID, canonicalOpenAIAccountSchedulingModel(a, req.RequestedModel), now))) {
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
