//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIHeaderBudgetAcrossAttempts(t *testing.T) {
	ctx := WithOpenAIRouteBudget(context.Background(), time.Now(), 5<<20)
	budget := openAIRouteBudgetFrom(ctx)
	require.Equal(t, 1, budget.sizeClass)
	require.Same(t, budget, openAIRouteBudgetFrom(WithOpenAIRouteBudget(context.WithoutCancel(ctx), time.Now(), 1)))
	req := httptest.NewRequestWithContext(ctx, "POST", "/v1/responses", nil)
	budget.deadline = time.Now().Add(40 * time.Millisecond)
	_, err := doOpenAIWithHeaderBudget(req, func(r *http.Request) (*http.Response, error) {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(time.Second):
			t.Fatal("header wait was not stopped")
			return nil, nil
		}
	})
	require.ErrorIs(t, err, errOpenAIWaitBudget)
	require.True(t, OpenAIRouteBudgetExhausted(ctx))
	_, err = doOpenAIWithHeaderBudget(req, func(*http.Request) (*http.Response, error) { t.Fatal("sent another attempt"); return nil, nil })
	require.ErrorIs(t, err, errOpenAIWaitBudget)
	require.NoError(t, ctx.Err())
	s := &OpenAIGatewayService{}
	var failure *UpstreamFailoverError
	require.ErrorAs(t, s.handleOpenAIUpstreamTransportError(ctx, nil, &Account{ID: 1, Platform: PlatformOpenAI}, err, false), &failure)
	require.False(t, failure.ShouldRetryNextAccount())
	require.False(t, failure.ShouldReportAccountScheduleFailure())
	require.Equal(t, 504, failure.StatusCode)
}

func TestOpenAIHeaderBudgetNeverCancelsEstablishedStream(t *testing.T) {
	ctx := WithOpenAIRouteBudget(context.Background(), time.Now(), 100)
	req := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions", nil)
	openAIRouteBudgetFrom(ctx).deadline = time.Now().Add(80 * time.Millisecond)
	var stream context.Context
	resp, err := doOpenAIWithHeaderBudget(req, func(r *http.Request) (*http.Response, error) {
		stream = r.Context()
		return &http.Response{Body: io.NopCloser(strings.NewReader("data: [DONE]\n\n"))}, nil
	})
	require.NoError(t, err)
	time.Sleep(110 * time.Millisecond)
	require.NoError(t, stream.Err())
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "data: [DONE]\n\n", string(data))
	require.NoError(t, resp.Body.Close())
	require.ErrorIs(t, stream.Err(), context.Canceled)
}

func TestOpenAIRouteTimeoutAndPreference(t *testing.T) {
	s := &OpenAIGatewayService{}
	newAccount := func(id int64, url string) *Account {
		return &Account{ID: id, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"base_url": url}}
	}
	a := newAccount(1, "https://a.example:443/v1")
	sibling := newAccount(2, "https://A.example/other")
	other := newAccount(3, "https://b.example")
	model := "gpt-5"
	request := OpenAIAccountScheduleRequest{Platform: PlatformOpenAI, RequestedModel: model, StrictPriority: true}
	large := func() context.Context { return WithOpenAIRouteBudget(context.Background(), time.Now(), 6<<20) }
	ctx := large()
	var failure *UpstreamFailoverError
	for _, tc := range []struct {
		ctx   context.Context
		msg   string
		retry bool
	}{
		{context.Background(), "http2: timeout awaiting response headers", true},
		{ctx, "connection reset by peer", true},
		{ctx, "net/http: timeout awaiting response headers", false},
		{ctx, "http2: timeout awaiting response headers", false},
	} {
		require.ErrorAs(t, s.handleOpenAIUpstreamTransportError(tc.ctx, nil, a, errors.New(tc.msg), false), &failure)
		require.Equal(t, tc.retry, failure.RetryableOnSameAccount)
		require.True(t, failure.ShouldRetryNextAccount())
	}
	check := func(c context.Context, first, second, want *Account) {
		order := []openAIAccountCandidateScore{{account: first}, {account: second}}
		s.preferHealthyOpenAIRoutes(c, request, order)
		require.Same(t, want, order[0].account)
		require.ElementsMatch(t, []*Account{first, second}, []*Account{order[0].account, order[1].account})
	}
	actual := canonicalOpenAIAccountSchedulingModel(a, model)
	s.ObserveOpenAIRouteResult(ctx, a, actual, failure)
	check(ctx, sibling, other, other)
	check(ctx, sibling, a, sibling)
	check(large(), a, other, a)
	s.ObserveOpenAIRouteResult(large(), a, actual, failure)
	check(large(), a, other, other)
	check(large(), sibling, other, sibling)
	check(WithOpenAIRouteBudget(context.Background(), time.Now(), 100), a, other, a)
	check(WithAccountFinalFallbackAttempt(large(), NewAccountFinalFallbackState(), &Group{ID: 1}, true), a, other, a)
	request.PreviousResponseID = "resp_test"
	check(ctx, sibling, other, sibling)
	request.PreviousResponseID = ""
	request.RequestedModel = "different"
	check(large(), a, other, a)
	request.RequestedModel = model
	s.ObserveOpenAIRouteResult(large(), a, actual, nil)
	check(large(), a, other, a)
	for i := 0; i < 2; i++ {
		s.ObserveOpenAIRouteResult(large(), a, actual, newOpenAIUpstreamStreamReadError(ErrOpenAIUpstreamStreamTruncated))
	}
	check(large(), a, other, other)
}
