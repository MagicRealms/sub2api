package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func RegisterHomeMetricsRoutes(
	v1 *gin.RouterGroup,
	metrics *handler.HomeMetricsHandler,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	v1.GET("/home/metrics", middleware.PublicIdentity(), panelRateLimiter.PublicIP(),
		middleware.BackendModeUserGuard(settingService), metrics.Get)
}
