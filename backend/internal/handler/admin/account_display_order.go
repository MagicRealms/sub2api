package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func accountDisplayOwner(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

func (h *AccountHandler) GetDisplayOrder(c *gin.Context) {
	id, ok := accountDisplayOwner(c)
	if !ok {
		return
	}
	order, err := h.adminService.GetAccountDisplayOrder(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, order)
}

func (h *AccountHandler) SaveDisplayOrder(c *gin.Context) {
	id, ok := accountDisplayOwner(c)
	if !ok {
		return
	}
	var req struct {
		Version    *int64  `json:"version" binding:"required,gte=0"`
		AccountIDs []int64 `json:"account_ids" binding:"required,unique,dive,gt=0"`
		Reset      bool    `json:"reset"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Reset != (len(req.AccountIDs) == 0) {
		response.BadRequest(c, "Provide the complete account order or explicitly reset it")
		return
	}
	if err := h.adminService.SaveAccountDisplayOrder(c.Request.Context(), id, *req.Version, req.AccountIDs); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"version": *req.Version + 1})
}
