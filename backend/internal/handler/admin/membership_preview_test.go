package admin

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMembershipAdminOnly(t *testing.T) {
	h := new(SettingHandler)
	for _, action := range []gin.HandlerFunc{h.GetMembershipPreview, h.SaveMembershipPreview, h.PublishMembership, h.EstimateMembership} {
		for _, user := range [][2]string{{"", ""}, {service.RoleUser, "jwt"}, {service.RoleAdmin, "admin_api_key"}} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set(string(middleware.ContextKeyUserRole), user[0])
			c.Set("auth_method", user[1])
			action(c)
			require.Equal(t, 403, w.Code)
			require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		}
	}
	for _, body := range []string{`{"enabled":true}`, `{}{}`, `{"version": 1,"rules":{}}`} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
		c.Set("auth_method", "jwt")
		c.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		h.SaveMembershipPreview(c)
		require.Equal(t, 400, w.Code)
	}
}
