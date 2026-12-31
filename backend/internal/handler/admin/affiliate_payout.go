package admin

import (
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AffiliateHandler) PayoutCounts(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator not authenticated")
		return
	}
	counts, err := h.affiliateService.AdminPayoutCounts(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, counts)
}

func (h *AffiliateHandler) ListPayouts(c *gin.Context) {
	page, size := response.ParsePagination(c)
	items, total, err := h.affiliateService.AdminPayouts(c.Request.Context(), c.Query("status"), page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, size)
}

func payoutAdminIDs(c *gin.Context, param string) (int64, int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator not authenticated")
		return 0, 0, false
	}
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		response.ErrorFrom(c, service.ErrPayoutInvalid)
		return 0, 0, false
	}
	return subject.UserID, id, true
}

func (h *AffiliateHandler) PayoutCode(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	actor, id, ok := payoutAdminIDs(c, "id")
	if !ok {
		return
	}
	code, err := h.affiliateService.AdminPayoutCode(c.Request.Context(), id, actor)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	mime := http.DetectContentType(code)
	if mime != "image/jpeg" && mime != "image/png" {
		response.ErrorFrom(c, service.ErrPayoutCode)
		return
	}
	c.Data(http.StatusOK, mime, code)
}

func (h *AffiliateHandler) ReviewPayout(c *gin.Context) {
	actor, id, ok := payoutAdminIDs(c, "id")
	if !ok {
		return
	}
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if c.ShouldBindJSON(&req) != nil {
		response.ErrorFrom(c, service.ErrPayoutInvalid)
		return
	}
	if err := h.affiliateService.AdminReviewPayout(c.Request.Context(), id, actor, req.Decision, req.Note); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": id})
}

func (h *AffiliateHandler) AdjustQuota(c *gin.Context) {
	actor, id, ok := payoutAdminIDs(c, "user_id")
	if !ok {
		return
	}
	var req struct {
		Delta  string `json:"delta"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil {
		response.ErrorFrom(c, service.ErrPayoutInvalid)
		return
	}
	entry, err := h.affiliateService.AdminAdjustQuota(c.Request.Context(), id, actor, req.Delta, req.Reason, c.GetHeader("Idempotency-Key"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": entry})
}
