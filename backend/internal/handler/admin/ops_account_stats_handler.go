package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// GET /api/v1/admin/ops/dashboard/account-stats
func (h *OpsHandler) GetDashboardAccountStats(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	filter, err := parseOpsAccountStatsFilter(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	data, err := h.opsService.GetDashboardAccountStats(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

// GET /api/v1/admin/ops/dashboard/group-stats
func (h *OpsHandler) GetDashboardGroupStats(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	filter, err := parseOpsAccountStatsFilter(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	data, err := h.opsService.GetDashboardGroupStats(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

// GET /api/v1/admin/ops/dashboard/account-stats/:account_id/requests
func (h *OpsHandler) GetDashboardAccountRequests(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	accountID, err := strconv.ParseInt(c.Param("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "invalid account_id")
		return
	}
	filter, err := parseOpsAccountStatsFilter(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	data, err := h.opsService.GetDashboardAccountRequests(c.Request.Context(), filter, accountID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

func parseOpsAccountStatsFilter(c *gin.Context) (*service.OpsDashboardFilter, error) {
	tr := strings.TrimSpace(c.Query("time_range"))
	start, end := strings.TrimSpace(c.Query("start_time")), strings.TrimSpace(c.Query("end_time"))
	if (start == "") != (end == "") || (start != "" && tr != "") {
		return nil, fmt.Errorf("specify time_range or both start_time and end_time")
	}
	if _, ok := parseOpsDuration(tr); tr != "" && !ok {
		return nil, fmt.Errorf("invalid time_range")
	}
	from, to, err := parseOpsTimeRange(c, "1h")
	if err != nil {
		return nil, err
	}
	filter := &service.OpsDashboardFilter{StartTime: from.UTC(), EndTime: to.UTC(), Platform: strings.TrimSpace(c.Query("platform"))}
	if raw := strings.TrimSpace(c.Query("group_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid group_id")
		}
		filter.GroupID = &id
	}
	return filter, nil
}
