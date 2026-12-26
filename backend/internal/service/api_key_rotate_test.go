//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type rotationRepo struct {
	apiKeyRepoStub
	fields APIKeyUpdateFields
}

func (r *rotationRepo) Update(ctx context.Context, k *APIKey, fields APIKeyUpdateFields) error {
	r.fields = fields
	return r.apiKeyRepoStub.Update(ctx, k, fields)
}

func TestAPIKeyRotate(t *testing.T) {
	ctx := context.Background()
	old := &APIKey{ID: 5, UserID: 9, Key: "before-rotation"}
	newService := func() (*APIKeyService, *rotationRepo, *apiKeyCacheStub) {
		repo := &rotationRepo{apiKeyRepoStub: apiKeyRepoStub{apiKey: old}}
		cache := &apiKeyCacheStub{}
		cfg := &config.Config{}
		cfg.Default.APIKeyPrefix = "local-"
		return &APIKeyService{apiKeyRepo: repo, cache: cache, cfg: cfg}, repo, cache
	}
	t.Run("ownership and stale confirmation", func(t *testing.T) {
		svc, repo, cache := newService()
		_, err := svc.Rotate(ctx, old.ID, 8, svc.authCacheKey(old.Key))
		require.ErrorIs(t, err, ErrAPIKeyNotFound)
		_, err = svc.Rotate(ctx, old.ID, old.UserID, svc.authCacheKey("other-key"))
		require.ErrorIs(t, err, ErrAPIKeyChanged)
		require.Empty(t, repo.updatedKeys)
		require.Empty(t, cache.deleteAuthKeys)
	})
	t.Run("no credential returned on error", func(t *testing.T) {
		svc, repo, cache := newService()
		repo.updateErr = errors.New("write failed")
		result, err := svc.Rotate(ctx, old.ID, old.UserID, svc.authCacheKey(old.Key))
		require.ErrorIs(t, err, repo.updateErr)
		require.Nil(t, result)
		require.Empty(t, cache.deleteAuthKeys)
	})
	t.Run("preserve identity and invalidate both credentials", func(t *testing.T) {
		svc, repo, cache := newService()
		version := svc.authCacheKey(old.Key)
		result, err := svc.Rotate(ctx, old.ID, old.UserID, version)
		require.NoError(t, err)
		require.Equal(t, old.ID, result.ID)
		require.Equal(t, old.UserID, result.UserID)
		require.Regexp(t, "^local-[0-9a-f]{64}$", result.Key)
		require.Equal(t, APIKeyUpdateFields{RotateFrom: old.Key}, repo.fields)
		require.Len(t, repo.updatedKeys, 1)
		require.Equal(t, []string{version, svc.authCacheKey(result.Key)}, cache.deleteAuthKeys)
	})
}
