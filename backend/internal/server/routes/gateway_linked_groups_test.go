//go:build unit

package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type linkedRouteRepo struct {
	orderedRouteGroupRepo
	links []service.GroupLink
}

func (r *linkedRouteRepo) GroupLinks(context.Context, []int64, int64) ([]service.GroupLink, error) {
	return r.links, nil
}
func (r *linkedRouteRepo) SetGroupLink(context.Context, service.GroupLink) error { return nil }
func (r *linkedRouteRepo) SetKeyLinkPreference(context.Context, int64, int64, service.KeyLinkPreference) error {
	return nil
}
func (r *linkedRouteRepo) KeyLinkPreferences(context.Context, int64) (map[int64]service.KeyLinkPreference, error) {
	return nil, nil
}

func TestLinkedGroupRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	main := &service.Group{ID: 1, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: .2}
	image := &service.Group{ID: 2, Platform: service.PlatformOpenAI, Status: service.StatusActive, AllowImageGeneration: true, ImageRateIndependent: true, ImageRateMultiplier: 1}
	luna := &service.Group{ID: 3, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: .6}
	repo := &linkedRouteRepo{orderedRouteGroupRepo{groups: map[int64]*service.Group{1: main, 2: image, 3: luna}}, []service.GroupLink{{GroupID: 1, ImageID: 2, LunaID: 3, Catalog: []string{"gpt-6.3-astra", "gpt-6.2-sol"}}}}
	key := &service.APIKey{ID: 10, UserID: 9, GroupID: &main.ID, Group: main, Status: service.StatusActive, User: &service.User{ID: 9, Status: service.StatusActive, Balance: 100}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keys := service.NewAPIKeyService(orderedRouteKeyRepo{key: key}, nil, repo, nil, nil, nil, cfg)
	engine := gin.New()
	engine.Use(orderedKeyGroupRoutingWithSupport(engine, keys, func(_ context.Context, g *service.Group, m, path string) (bool, error) {
		return g.ModelAllowlist.Allows(m), nil
	}))
	var selected *service.APIKey
	for _, path := range []string{"/v1/responses", "/v1/images/generations", "/v1/images/edits", "/v1/chat/completions"} {
		engine.POST(path, gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, nil, cfg)), func(c *gin.Context) {
			selected, _ = middleware.GetAPIKeyFromContext(c)
			c.JSON(200, gin.H{"ok": true})
		})
	}
	check := func(path, body string, want *service.Group) {
		t.Helper()
		selected = nil
		req := httptest.NewRequest(http.MethodPost, "/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer sk-local-linked-test")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if want == nil {
			require.GreaterOrEqual(t, w.Code, 400)
			require.Nil(t, selected)
			return
		}
		require.Equal(t, 200, w.Code, w.Body.String())
		require.NotNil(t, selected)
		require.Equal(t, want.ID, *selected.GroupID)
		require.Equal(t, want.RateMultiplier, selected.Group.RateMultiplier)
		if want != main || selected.RoutingBillingFloor != nil {
			require.Equal(t, want.ID, selected.RoutingBillingFloor.ID)
		}
		require.Equal(t, main.ID, *key.GroupID)
	}
	const text = `{"model":"gpt-6.3-astra","tools":[{"type":"namespace","name":"image_gen"}]}`
	const picture = `{"model":"gpt-image-2"}`
	const driver = `{"model":"gpt-5.6-luna","tools":[{"type":"image_generation"}]}`
	const chat = `{"model":"gpt-6-luna"}`
	check("responses", text, main)
	check("images/generations", picture, image)
	check("images/edits", picture, image)
	check("responses", driver, image)
	check("chat/completions", chat, main)
	repo.links[0].LunaReady = true
	check("responses", chat, luna)
	check("responses", driver, image)
	check("responses", `{"model":"gpt-6.1-terra"}`, main)
	check("chat/completions", `{"model":"gpt-6-luna-max"}`, luna)
	ctx := context.Background()
	plan, err := keys.GroupRoutePlan(ctx, key, repo.links)
	require.NoError(t, err)
	require.Len(t, plan.Groups, 3)
	require.True(t, service.LinkedCatalogVisible(plan.Context(ctx), 1, "gpt-6.3-astra"))
	require.False(t, service.LinkedCatalogVisible(plan.Context(ctx), 1, "gpt-6.1-terra"))
	require.False(t, service.LinkedCatalogVisible(plan.Context(ctx), 2, "gpt-5.6-luna"))
	require.True(t, service.LinkedCatalogVisible(plan.Context(ctx), 2, "gpt-image-2"))
	require.False(t, service.LinkedCatalogVisible(plan.Context(ctx), 3, "gpt-6.3-astra"))
	for _, tc := range []struct {
		model, body string
		id          int64
	}{{"gpt-5.6-luna", driver, 2}, {"gpt-6-luna", chat, 3}, {"gpt-6.3-astra", text, 1}} {
		resolved, err := keys.ResolveLinkedWebSocket(ctx, key, tc.model, []byte(tc.body))
		require.NoError(t, err)
		require.Equal(t, tc.id, *resolved.GroupID)
	}
	_, err = keys.ResolveAPIKeyGroupRoute(service.WithAPIKeyGroupRoute(ctx, key.ID, image, image), key)
	require.Error(t, err)
	luna.IsExclusive = true
	check("responses", chat, nil)
	luna.IsExclusive = false
	luna.Status = "inactive"
	check("responses", chat, nil)
	luna.Status = service.StatusActive
	repo.links[0].Disabled = service.KeyLinkPreference{Image: true, Luna: true}
	check("images/generations", picture, nil)
	check("responses", chat, nil)
	key.GroupIDs = []int64{1, 3, 2}
	check("images/generations", picture, image)
	check("responses", chat, luna)
	require.Equal(t, []int64{1, 3, 2}, key.GroupIDs)
	repo.links = nil
	check("responses", chat, main)
}
