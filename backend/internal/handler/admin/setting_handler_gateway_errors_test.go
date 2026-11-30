//go:build unit

package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type gatewayErrorSettingHandlerRepo struct{ settingHandlerRepoStub }

func (r *gatewayErrorSettingHandlerRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func TestGatewayErrorMessageAdminUpdateReachesAPIClients(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &gatewayErrorSettingHandlerRepo{settingHandlerRepoStub{
		values: map[string]string{service.SettingKeySiteName: "Example Gateway"},
	}}
	h := &SettingHandler{settingService: service.NewSettingService(repo, nil)}
	engine := gin.New()
	const path = "/api/v1/admin/settings/gateway-error-messages"
	engine.GET(path, h.GetGatewayErrorMessages)
	engine.PUT(path+"/:reason", h.UpdateGatewayErrorMessage)
	engine.GET("/v1/models", middleware.PublicErrorPrivacyWithMessages(h.settingService.GatewayErrorMessage), func(c *gin.Context) {
		middleware.AbortWithError(c, http.StatusForbidden, "INSUFFICIENT_BALANCE", "Insufficient account balance")
	})
	send := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		return rec
	}

	view := send(http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, view.Code)
	require.Contains(t, view.Body.String(), `"reason":"INSUFFICIENT_BALANCE"`)
	require.Contains(t, view.Body.String(), `"default_message":`)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, path+"/unknown", `{"message":"some text"}`).Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, path+"/INSUFFICIENT_BALANCE", `{}`).Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, path+"/INSUFFICIENT_BALANCE", `{"message":"https://internal.example/failure"}`).Code)
	require.Equal(t, http.StatusOK, send(http.MethodPut, path+"/INSUFFICIENT_BALANCE", `{"message":"余额已用完，请充值后再试。"}`).Code)

	client := send(http.MethodGet, "/v1/models", "")
	require.Equal(t, http.StatusForbidden, client.Code)
	require.Equal(t, "INSUFFICIENT_BALANCE", gjson.Get(client.Body.String(), "error.code").String())
	require.Contains(t, client.Body.String(), "余额已用完，请充值后再试。")
	require.Equal(t, http.StatusOK, send(http.MethodPut, path+"/INSUFFICIENT_BALANCE", `{"message":""}`).Code)
	require.Contains(t, send(http.MethodGet, "/v1/models", "").Body.String(), "账户余额不足。")
	require.Equal(t, "Example Gateway", repo.values[service.SettingKeySiteName])
}
