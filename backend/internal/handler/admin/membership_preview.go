package admin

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

var membershipReportSlot = make(chan struct{}, 1)

// Membership previews are private to signed-in administrators, including reads.
func membershipAdmin(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleAdmin || c.GetString("auth_method") != "jwt" {
		response.Forbidden(c, "Administrator session required")
		return false
	}
	return true
}

func readMembership(c *gin.Context, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "Invalid membership preview")
		return false
	}
	return true
}

func membershipResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		response.Success(c, data)
	case errors.Is(err, service.ErrMembershipConflict):
		response.Error(c, http.StatusConflict, "Membership draft changed")
	case errors.Is(err, service.ErrMembershipInvalid):
		response.BadRequest(c, "Invalid membership preview")
	default:
		_ = c.Error(err)
		response.InternalError(c, "Membership preview unavailable")
	}
}

func (h *SettingHandler) GetMembershipPreview(c *gin.Context) {
	if !membershipAdmin(c) {
		return
	}
	draft, err := h.settingService.MembershipPreview(c.Request.Context())
	membershipResponse(c, draft, err)
}

func (h *SettingHandler) SaveMembershipPreview(c *gin.Context) {
	var req struct {
		Version int64                    `json:"version"`
		Rules   *service.MembershipRules `json:"rules"`
	}
	if !membershipAdmin(c) || !readMembership(c, &req) {
		return
	}
	draft, err := h.settingService.SaveMembershipPreview(c.Request.Context(), service.MembershipDraft{Version: req.Version, Rules: req.Rules})
	membershipResponse(c, draft, err)
}

func (h *SettingHandler) PublishMembership(c *gin.Context) {
	var req struct {
		Version int64  `json:"version"`
		Target  string `json:"target"`
		Enabled *bool  `json:"enabled"`
	}
	if !membershipAdmin(c) || !readMembership(c, &req) {
		return
	}
	if req.Enabled == nil || req.Version < 1 {
		response.BadRequest(c, "Invalid membership publication")
		return
	}
	draft, err := h.settingService.PublishMembership(c.Request.Context(), req.Version, req.Target, *req.Enabled)
	membershipResponse(c, draft, err)
}

func (h *SettingHandler) EstimateMembership(c *gin.Context) {
	var req service.MembershipRules
	if !membershipAdmin(c) || !readMembership(c, &req) {
		return
	}
	select {
	case membershipReportSlot <- struct{}{}:
		defer func() { <-membershipReportSlot }()
	default:
		response.Error(c, http.StatusTooManyRequests, "Membership estimate in progress")
		return
	}
	report, err := h.settingService.EstimateMembership(c.Request.Context(), req)
	membershipResponse(c, report, err)
}
