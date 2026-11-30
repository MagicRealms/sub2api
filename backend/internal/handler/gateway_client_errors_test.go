package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayPublicRequestValidationReasons(t *testing.T) {
	engine := gin.New()
	engine.Use(middleware.PublicErrorPrivacy(), middleware.ClientRequestID())
	engine.POST("/v1/responses", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{User: &service.User{ID: 13}})
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 13})
		(&GatewayHandler{}).Responses(c)
	})
	for _, tc := range []struct {
		request string
		reason  string
		param   string
	}{
		{"", "request_body_empty", ""},
		{`{"model":`, "invalid_json", ""},
		{`{"input":"hello"}`, "model_required", "model"},
		{`{"model":"example","stream":"true"}`, "invalid_stream", "stream"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tc.request)))
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.Equal(t, tc.reason, gjson.GetBytes(rec.Body.Bytes(), "error.reason").String())
			require.Equal(t, tc.param, gjson.GetBytes(rec.Body.Bytes(), "error.param").String())
			require.NotEmpty(t, rec.Header().Get("X-Client-Request-ID"))
		})
	}
}

func TestGatewayPublicServiceFailureReasons(t *testing.T) {
	for _, tc := range []struct {
		name        string
		failure     *service.UpstreamFailoverError
		billing     error
		status      int
		reason      errorprivacy.ClientReason
		retryHeader string
	}{
		{"connection failed", &service.UpstreamFailoverError{StatusCode: 502, ClientReason: errorprivacy.ServiceConnectionFailed}, nil, 502, errorprivacy.ServiceConnectionFailed, ""},
		{"first response timeout", &service.UpstreamFailoverError{StatusCode: 504, ClientReason: errorprivacy.FirstOutputTimeout}, nil, 502, errorprivacy.FirstOutputTimeout, ""},
		{"service access failed", &service.UpstreamFailoverError{StatusCode: 403}, nil, 502, errorprivacy.ServiceAccessFailed, ""},
		{"overloaded", &service.UpstreamFailoverError{StatusCode: 529, ResponseHeaders: http.Header{"Retry-After": []string{"17"}}}, nil, 503, errorprivacy.ServiceBusy, "17"},
		{"no routes", nil, nil, 503, errorprivacy.NoAvailableRoute, ""},
		{"missing model pricing", nil, service.ErrModelPricingUnavailable, 503, errorprivacy.ModelPricingUnavailable, ""},
		{"unpriced reservation", nil, errInflightPricingUnavailable, 403, errorprivacy.ModelPricingUnavailable, ""},
		{"actual balance", nil, service.ErrInsufficientBalance, 403, errorprivacy.InsufficientBalance, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(middleware.PublicErrorPrivacy())
			engine.POST("/v1/responses", func(c *gin.Context) {
				h := &OpenAIGatewayHandler{}
				switch {
				case tc.failure != nil:
					h.handleFailoverExhausted(c, tc.failure, false)
				case tc.billing != nil:
					status, typ, message, _ := gatewayBillingErrorDetails(c, tc.billing)
					h.handleStreamingAwareError(c, status, typ, message, false)
				default:
					err := classifyNoAccountErrorFromGin(c, nil, nil, "example", "example", service.PlatformOpenAI)
					err.markClientReason(c)
					h.handleStreamingAwareError(c, err.Status, err.ErrType, err.Message, false)
				}
			})
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
			require.Equal(t, tc.status, rec.Code)
			require.Equal(t, string(tc.reason), gjson.GetBytes(rec.Body.Bytes(), "error.reason").String())
			require.Equal(t, tc.retryHeader, rec.Header().Get("Retry-After"))
			require.Equal(t, tc.reason == errorprivacy.InsufficientBalance, strings.Contains(rec.Body.String(), "充值"))
		})
	}
}
