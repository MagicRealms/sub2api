package admin

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/clash"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClashPreviewSelection(t *testing.T) {
	p := clashPreviews{}
	k := p.store(5, []clash.Node{{Name: "A"}, {Name: "B"}})
	require.Equal(t, "B", p.selectNodes(5, k, []int{1})[0].Name)
	require.Empty(t, p.selectNodes(6, k, []int{1}))
	for _, ids := range [][]int{{2}, {0, 0}, {-1}, nil} {
		require.Empty(t, p.selectNodes(5, k, ids))
	}
	k2 := p.store(5, []clash.Node{{Name: "C"}})
	require.Empty(t, p.selectNodes(5, k, []int{0}))
	e := p.entries[k2]
	e.expires = time.Now().Add(-time.Second)
	p.entries[k2] = e
	require.Empty(t, p.selectNodes(5, k2, []int{0}))
}

func TestClashAccess(t *testing.T) {
	for _, method := range []string{"", "admin_api_key", "jwt"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Set("auth_method", method)
		if method == "jwt" {
			require.Equal(t, int64(1), clashAdmin(c))
		} else {
			require.Zero(t, clashAdmin(c))
			require.Equal(t, 403, w.Code)
		}
		c.Set(string(middleware.ContextKeyUserRole), "user")
		require.Zero(t, clashAdmin(c))
	}
}
