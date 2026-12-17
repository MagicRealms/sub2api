package handler

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *UserHandler) ListAffiliatePayouts(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	page, size := response.ParsePagination(c)
	items, total, err := h.affiliateService.UserPayouts(c.Request.Context(), subject.UserID, page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, size)
}

func (h *UserHandler) SubmitAffiliatePayout(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPayoutCodeBytes+(64<<10))
	if err := c.Request.ParseMultipartForm(service.MaxPayoutCodeBytes); err != nil {
		response.ErrorFrom(c, service.ErrPayoutCode)
		return
	}
	form := c.Request.MultipartForm
	defer form.RemoveAll()
	if len(form.File) != 1 || len(form.File["code"]) != 1 || len(form.Value["method"]) != 1 || len(form.Value["amount"]) != 1 {
		response.ErrorFrom(c, service.ErrPayoutInvalid)
		return
	}
	file, err := form.File["code"][0].Open()
	if err != nil {
		response.ErrorFrom(c, service.ErrPayoutCode)
		return
	}
	defer file.Close()
	id, err := h.affiliateService.SubmitPayout(c.Request.Context(), subject.UserID, form.Value["amount"][0], form.Value["method"][0], c.GetHeader("Idempotency-Key"), file)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": id})
}
