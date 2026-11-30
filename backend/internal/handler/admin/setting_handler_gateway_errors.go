package admin

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetGatewayErrorMessages(c *gin.Context) {
	items, err := h.settingService.GetGatewayErrorMessages(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "max_length": errorprivacy.MaxClientMessageRunes})
}

func (h *SettingHandler) UpdateGatewayErrorMessage(c *gin.Context) {
	var req struct {
		Message *string `json:"message"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	if err := c.ShouldBindJSON(&req); err != nil || req.Message == nil {
		response.BadRequest(c, "message is required")
		return
	}
	reason := errorprivacy.ClientReason(c.Param("reason"))
	saved, err := h.settingService.SetGatewayErrorMessage(c.Request.Context(), reason, *req.Message)
	if err != nil {
		if errors.Is(err, errorprivacy.ErrUnknownClientReason) || errors.Is(err, errorprivacy.ErrInvalidClientMessage) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"reason": reason, "message": saved})
}
