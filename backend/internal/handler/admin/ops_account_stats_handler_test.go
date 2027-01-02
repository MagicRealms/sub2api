package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestParseOpsAccountStatsFilter(t *testing.T) {
	var c *gin.Context
	query := func(raw string) {
		c, _ = gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/ops/dashboard/account-stats?"+raw, nil)
	}
	query("")
	f, err := parseOpsAccountStatsFilter(c)
	require.NoError(t, err)
	require.Equal(t, time.Hour, f.EndTime.Sub(f.StartTime))
	query("platform=openai&group_id=12&start_time=2026-01-05T00:03:00Z&end_time=2026-01-05T00:10:00Z")
	f, err = parseOpsAccountStatsFilter(c)
	require.NoError(t, err)
	require.Equal(t, 7*time.Minute, f.EndTime.Sub(f.StartTime))
	require.EqualValues(t, 12, *f.GroupID)
	require.Equal(t, "openai", f.Platform)
	for _, raw := range []string{"group_id=0", "group_id=x", "time_range=31d", "start_time=2026-01-01T01:00:00Z", "start_time=2026-01-01T01:00:00Z&end_time=2026-03-01T00:00:00Z", "time_range=1h&start_time=2026-01-01T00:00:00Z&end_time=2026-01-01T02:00:00Z"} {
		query(raw)
		_, err = parseOpsAccountStatsFilter(c)
		require.Error(t, err, raw)
	}
}

func TestOpsGroupStatsRejectsInvalidScope(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/ops/dashboard/group-stats?group_id=-3", nil)
	h := &OpsHandler{opsService: &service.OpsService{}}
	h.GetDashboardGroupStats(c)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
}
