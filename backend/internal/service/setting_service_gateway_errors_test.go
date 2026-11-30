package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/errorprivacy"
	"github.com/stretchr/testify/require"
)

type gatewayErrorMessageRepoStub struct {
	SettingRepository
	values  map[string]string
	reads   int
	readErr error
}

func (r *gatewayErrorMessageRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	r.reads++
	if r.readErr != nil {
		return nil, r.readErr
	}
	values := make(map[string]string)
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			values[key] = value
		}
	}
	return values, nil
}

func (r *gatewayErrorMessageRepoStub) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func TestGatewayErrorMessageSettingsSaveRefreshRestore(t *testing.T) {
	ctx := context.Background()
	repo := &gatewayErrorMessageRepoStub{values: make(map[string]string)}
	settings := NewSettingService(repo, nil)
	require.Empty(t, settings.GatewayErrorMessage(ctx, errorprivacy.InsufficientBalance))
	require.Empty(t, settings.GatewayErrorMessage(ctx, errorprivacy.ServiceBusy))
	require.Equal(t, 1, repo.reads)

	saved, err := settings.SetGatewayErrorMessage(ctx, errorprivacy.InsufficientBalance, "  余额已用完，请充值。 ")
	require.NoError(t, err)
	require.Equal(t, "余额已用完，请充值。", saved)
	_, err = settings.SetGatewayErrorMessage(ctx, errorprivacy.ServiceBusy, "请稍候再试。")
	require.NoError(t, err)
	_, err = settings.SetGatewayErrorMessage(ctx, errorprivacy.ServiceBusy, "https://private.example/debug")
	require.ErrorIs(t, err, errorprivacy.ErrInvalidClientMessage)
	require.Equal(t, "余额已用完，请充值。", settings.GatewayErrorMessage(ctx, errorprivacy.InsufficientBalance))
	require.Equal(t, "请稍候再试。", settings.GatewayErrorMessage(ctx, errorprivacy.ServiceBusy))
	require.Equal(t, 2, repo.reads)

	view, err := settings.GetGatewayErrorMessages(ctx)
	require.NoError(t, err)
	require.Contains(t, view, GatewayErrorMessageSetting{
		ClientMessageTemplate: errorprivacy.ClientMessageTemplate{
			Reason:         errorprivacy.InsufficientBalance,
			DefaultMessage: "账户余额不足。请充值后重新发送，或切换到有可用额度的分组。",
		},
		Message: saved,
	})
	_, err = settings.SetGatewayErrorMessage(ctx, errorprivacy.InsufficientBalance, "")
	require.NoError(t, err)
	require.Empty(t, settings.GatewayErrorMessage(ctx, errorprivacy.InsufficientBalance))
	require.Equal(t, "请稍候再试。", settings.GatewayErrorMessage(ctx, errorprivacy.ServiceBusy))
}

func TestGatewayErrorMessageRefreshRetainsLastValidSettingsOnReadFailure(t *testing.T) {
	ctx := context.Background()
	repo := &gatewayErrorMessageRepoStub{values: map[string]string{
		gatewayErrorMessagePrefix + string(errorprivacy.InvalidJSON): "请检查 JSON。",
	}}
	settings := NewSettingService(repo, nil)
	require.Equal(t, "请检查 JSON。", settings.GatewayErrorMessage(ctx, errorprivacy.InvalidJSON))
	cached := settings.gatewayErrorMessageCache.Load()
	settings.gatewayErrorMessageCache.Store(&cachedGatewayErrorMessages{cached.values, time.Now().Add(-time.Second)})
	repo.readErr = errors.New("temporary read failure")
	require.Equal(t, "请检查 JSON。", settings.GatewayErrorMessage(ctx, errorprivacy.InvalidJSON))
	require.Equal(t, 2, repo.reads)
	require.Empty(t, settings.GatewayErrorMessage(ctx, errorprivacy.ServiceBusy))
	require.Equal(t, 2, repo.reads)
}
