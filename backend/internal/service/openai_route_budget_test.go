//go:build unit

package service

import (
	"bytes"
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

func TestLargeOpenAIHeaderTimeoutReplay(t *testing.T) {
	s := &OpenAIGatewayService{}
	account := func(id int64, host string) *Account {
		return &Account{ID: id, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"base_url": "https://" + host}}
	}
	first, sibling, other := account(1, "a.example"), account(2, "A.example:443"), account(3, "b.example")
	model := "gpt-5"
	actual := canonicalOpenAIAccountSchedulingModel(first, model)
	large := func() context.Context {
		ctx := WithOpenAIRouteBudget(t.Context(), time.Now(), openAILargeRequestBytes)
		openAIRouteBudgetFrom(ctx).replaySafe = true
		return ctx
	}
	ctx := large()
	timeout := errors.New("http2: timeout awaiting response headers")
	require.True(t, beginOpenAIUpload(ctx, first))
	var failure *UpstreamFailoverError
	require.ErrorAs(t, s.handleOpenAIUpstreamTransportError(ctx, nil, first, timeout, false), &failure)
	require.True(t, failure.ShouldRetryNextAccount())
	require.False(t, failure.RetryableOnSameAccount)
	s.ObserveOpenAIRouteResult(ctx, first, actual, failure)
	req := OpenAIAccountScheduleRequest{RequestedModel: model}
	pool := []*Account{first, sibling, other}
	require.Equal(t, []*Account{other}, s.preferredHeaderTimeoutAccounts(ctx, req, pool))
	require.Equal(t, []*Account{sibling, other}, s.preferredHeaderTimeoutAccounts(large(), req, pool))
	require.Nil(t, s.preferredHeaderTimeoutAccounts(WithOpenAIRouteBudget(t.Context(), time.Now(), 6<<20), req, pool))
	req.PreserveStickyBinding = true
	require.Nil(t, s.preferredHeaderTimeoutAccounts(ctx, req, pool))
	require.False(t, beginOpenAIUpload(ctx, sibling))
	require.False(t, OpenAIRouteBudgetExhausted(ctx))
	require.True(t, beginOpenAIUpload(ctx, other))
	require.True(t, OpenAIRouteBudgetExhausted(ctx))
	require.False(t, beginOpenAIUpload(ctx, account(4, "c.example")))
	require.ErrorAs(t, s.handleOpenAIUpstreamTransportError(ctx, nil, other, timeout, false), &failure)
	require.False(t, failure.ShouldRetryNextAccount())

	for _, unsafe := range []string{"state", "short", "cancel"} {
		ctx, cancel := context.WithCancel(large())
		defer cancel()
		b := openAIRouteBudgetFrom(ctx)
		switch unsafe {
		case "state":
			b.replaySafe = false
		case "short":
			b.deadline = time.Now().Add(5 * time.Second)
		case "cancel":
			cancel()
		}
		s.ObserveOpenAIRouteResult(ctx, first, actual, failure)
		require.False(t, beginOpenAIUpload(ctx, other))
		if unsafe != "cancel" {
			require.True(t, OpenAIRouteBudgetExhausted(ctx))
			require.ErrorAs(t, s.handleOpenAIUpstreamTransportError(ctx, nil, first, timeout, false), &failure)
			require.False(t, failure.ShouldRetryNextAccount())
		}
	}
}

func TestOpenAILargeRequestReplayClassification(t *testing.T) {
	body := bytes.Repeat([]byte(" "), openAILargeRequestBytes)
	for payload, safe := range map[string]bool{
		`{"tools":[{"type":"function"}],"store":false}`: true,
		`{"previous_response_id":"resp_1"}`:             false,
		`{"conversation":"c"}`:                          false,
		`{"background":true}`:                           false,
		`{"store":true}`:                                false,
		`{"tools":[{"type":"computer_use_preview"}]}`:   false,
	} {
		copy(body, payload)
		ctx := WithOpenAIRequestBudget(t.Context(), time.Now(), body)
		require.Equal(t, safe, openAIRouteBudgetFrom(ctx).replaySafe)
		require.Same(t, openAIRouteBudgetFrom(ctx), openAIRouteBudgetFrom(WithOpenAIRequestBudget(ctx, time.Now(), []byte("{}"))))
		copy(body, strings.Repeat(" ", len(payload)))
	}
}
