package handler

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type HomeMetricsHandler struct {
	service *service.HomeMetricsService
}

func NewHomeMetricsHandler(metrics *service.HomeMetricsService) *HomeMetricsHandler {
	return &HomeMetricsHandler{service: metrics}
}

func (handler *HomeMetricsHandler) Get(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	metrics, err := handler.service.Get(ctx.Request.Context())
	if err != nil {
		if ctx.Request.Context().Err() == nil {
			response.Error(ctx, http.StatusServiceUnavailable, "Home metrics are temporarily unavailable")
		}
		return
	}
	response.Success(ctx, metrics)
}
