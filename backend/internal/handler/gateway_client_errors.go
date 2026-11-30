package handler

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func markGatewayParseFailure(c *gin.Context, body []byte, err error) {
	reason := errorprivacy.InvalidRequest
	switch {
	case errors.Is(err, service.ErrInvalidGatewayModelField):
		reason = errorprivacy.ModelRequired
	case errors.Is(err, service.ErrInvalidGatewayStreamField):
		reason = errorprivacy.InvalidStream
	case !gjson.ValidBytes(body):
		reason = errorprivacy.InvalidJSON
	}
	errorprivacy.MarkRequestReason(c.Request, reason)
}

// Keep the original billing error type and status for admission, routing and
// Ops. The reason is written only by the public response projector.
func gatewayBillingErrorDetails(c *gin.Context, err error) (status int, code, message string, retryAfter int) {
	status, code, message, retryAfter = billingErrorDetails(err)
	reason := errorprivacy.ClientReason(code)
	switch {
	case errors.Is(err, errInflightPricingUnavailable), errors.Is(err, service.ErrModelPricingUnavailable):
		reason = errorprivacy.ModelPricingUnavailable
	case errors.Is(err, service.ErrInsufficientBalance):
		reason = errorprivacy.InsufficientBalance
	case errors.Is(err, service.ErrSubscriptionExpired), errors.Is(err, service.ErrSubscriptionNotFound):
		reason = errorprivacy.SubscriptionNotFound
	case errors.Is(err, service.ErrAPIKeyRateLimit5hExceeded), errors.Is(err, service.ErrAPIKeyRateLimit1dExceeded), errors.Is(err, service.ErrAPIKeyRateLimit7dExceeded):
		reason = errorprivacy.KeyWindowLimit
	case errors.Is(err, service.ErrDailyLimitExceeded), errors.Is(err, service.ErrWeeklyLimitExceeded), errors.Is(err, service.ErrMonthlyLimitExceeded),
		errors.Is(err, service.ErrUserPlatformDailyQuotaExhausted), errors.Is(err, service.ErrUserPlatformWeeklyQuotaExhausted), errors.Is(err, service.ErrUserPlatformMonthlyQuotaExhausted):
		reason = errorprivacy.UsageLimitExceeded
	}
	errorprivacy.MarkRequestReason(c.Request, reason)
	return
}

func exhaustedUpstreamReason(status int, failure *service.UpstreamFailoverError) errorprivacy.ClientReason {
	if failure != nil {
		switch {
		case failure.ClientReason != "":
			return failure.ClientReason
		case failure.IsCredentialFailure():
			return errorprivacy.ServiceAccessFailed
		case failure.IsOpenAICapacityShed():
			return errorprivacy.ServiceBusy
		}
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusPaymentRequired:
		return errorprivacy.ServiceAccessFailed
	case http.StatusTooManyRequests:
		return errorprivacy.RateLimited
	case 529:
		return errorprivacy.ServiceBusy
	default:
		return errorprivacy.ModelServiceUnavailable
	}
}
