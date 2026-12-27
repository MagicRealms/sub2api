package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
)

// GetUserUsageDetails handles GET /api/v1/admin/users/:id/usage-details.
func (h *UserHandler) GetUserUsageDetails(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || userID <= 0 {
		response.BadRequest(c, "Invalid user ID")
		return
	}
	location := usagestats.DashboardLocation()
	offsetDays := 0
	if raw := c.Query("offset_days"); raw != "" {
		offsetDays, err = strconv.Atoi(raw)
		if err != nil || offsetDays < 0 || offsetDays > 3650 {
			response.BadRequest(c, "Invalid usage page")
			return
		}
	}
	user, details, err := h.usageService.GetAdminUserUsageDetailsPage(c.Request.Context(), userID, location, offsetDays)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, struct {
		User *dto.AdminUser `json:"user"`
		*usagestats.UserUsageDetails
	}{User: dto.UserFromServiceAdmin(user), UserUsageDetails: details})
}
