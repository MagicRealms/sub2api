package handler

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ChannelMonitorV2Handler) GetCheckSettings(c *gin.Context) {
	cfg, err := h.service.CheckSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, gin.H{"settings": cfg, "defaults": service.DefaultModelCheckSettings(), "profiles": cfg.BehaviorProfiles()})
}

func (h *ChannelMonitorV2Handler) SaveCheckSettings(c *gin.Context) {
	var cfg service.ModelCheckSettings
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if c.ShouldBindJSON(&cfg) != nil {
		response.BadRequest(c, "Invalid check settings")
		return
	}
	if err := h.service.SaveCheckSettings(c.Request.Context(), cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *ChannelMonitorV2Handler) DeleteCheck(c *gin.Context)  { h.checkAction(c, "delete") }
func (h *ChannelMonitorV2Handler) CheckHistory(c *gin.Context) { h.checkAction(c, "read") }
func (h *ChannelMonitorV2Handler) CheckQuote(c *gin.Context)   { h.checkAction(c, "quote") }
func (h *ChannelMonitorV2Handler) RunCheck(c *gin.Context)     { h.checkAction(c, "run") }

func (h *ChannelMonitorV2Handler) checkAction(c *gin.Context, action string) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Login required")
		return
	}
	var in service.ModelCheckInput
	if action == "read" || action == "delete" {
		in.GroupID, _ = strconv.ParseInt(c.Query("group_id"), 10, 64)
		in.Model = c.Query("model")
		in.Kind = c.Query("kind")
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if c.ShouldBindJSON(&in) != nil {
			response.BadRequest(c, "Invalid model check")
			return
		}
	}
	var scope service.ChannelMonitorV2Filter
	if !h.scopeFilter(c, &scope, false) {
		return
	}
	if !slices.Contains(scope.AllowedGroupIDs, in.GroupID) {
		response.Error(c, 403, "此分组不可用于检测。")
		return
	}
	ctx := c.Request.Context()
	var data any
	var err error
	switch action {
	case "read":
		if job := c.Query("job_id"); job != "" {
			data, err = h.service.CheckJob(ctx, subject.UserID, in.ModelCheckTarget, job)
		} else {
			data, err = h.service.CheckHistory(ctx, subject.UserID, in.ModelCheckTarget)
		}
	case "delete":
		err = h.service.DeleteCheck(ctx, subject.UserID, channelMonitorV2IsAdmin(c), in.ModelCheckTarget, c.Query("scope"), c.Param("id"))
		data = gin.H{"removed": true}
	case "quote":
		data, err = h.service.CheckQuote(ctx, subject.UserID, in)
	case "run":
		data, err = h.service.RunModelCheck(ctx, subject.UserID, ip.GetSecurityClientIP(c, false), in)
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

func (h *ChannelMonitorV2Handler) EnrollBehavior(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Login required")
		return
	}
	var in service.BehaviorProfileInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&in) != nil {
		response.BadRequest(c, "Invalid reference")
		return
	}
	var scope service.ChannelMonitorV2Filter
	if !h.scopeFilter(c, &scope, false) {
		return
	}
	if !slices.Contains(scope.AllowedGroupIDs, in.GroupID) {
		response.Error(c, 403, "此分组不可用于检测。")
		return
	}
	if err := h.service.EnrollBehavior(c.Request.Context(), subject.UserID, in); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"saved": true})
}

func (h *ChannelMonitorV2Handler) RemoveBehavior(c *gin.Context) {
	if err := h.service.RemoveBehavior(c.Request.Context(), c.Param("id")); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"removed": true})
}
