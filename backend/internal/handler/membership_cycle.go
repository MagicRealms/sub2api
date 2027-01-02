package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *APIKeyHandler) ChooseMembershipCycle(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleUser {
		response.Forbidden(c, "Only customers can select a membership period")
		return
	}
	var req struct {
		Cycle    string `json:"cycle"`
		Revision int64  `json:"revision"`
		Version  *int64 `json:"choice_version"`
	}
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Version == nil {
		response.BadRequest(c, "Invalid membership selection")
		return
	}
	err := h.apiKeyService.ChooseMembershipCycle(c.Request.Context(), subject.UserID, role, req.Cycle, req.Revision, *req.Version)
	switch {
	case err == nil:
		response.Success(c, true)
	case errors.Is(err, service.ErrMembershipInvalid):
		response.BadRequest(c, "Invalid membership selection")
	case errors.Is(err, service.ErrMembershipLocked), errors.Is(err, service.ErrMembershipConflict):
		response.Error(c, http.StatusConflict, "Membership selection unavailable or changed")
	default:
		response.InternalError(c, "Membership unavailable")
	}
}
