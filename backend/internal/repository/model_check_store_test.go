//go:build unit || integration

package repository

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestModelCheckRedisExclusiveLeaseAndTerminalHistory(t *testing.T) {
	mock := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mock.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewModelCheckStore(rdb)
	ctx := context.Background()
	for _, ticket := range []string{"ticket-1", "ticket-2"} {
		require.NoError(t, store.Put(ctx, ticket, "version", 18*time.Minute))
	}
	claim := func(ticket, job string) int {
		n, err := store.Claim(ctx, ticket, "cooldown", "version", 10, "pending", job, 20*time.Minute)
		require.NoError(t, err)
		return n
	}
	require.Equal(t, 1, claim("ticket-1", "one"))
	require.Zero(t, claim("ticket-1", "again"))
	require.Equal(t, 20*time.Minute, mock.TTL("pending"))
	mock.FastForward(17 * time.Minute)
	require.Equal(t, -1, claim("ticket-2", "two"))
	finish := func(id string) {
		require.NoError(t, store.SaveReport(ctx, "private", []byte(id), "public", []byte("summary"), "latest", "limited", time.Hour, "pending", id))
	}
	finish("one")
	require.False(t, mock.Exists("pending"))
	require.Equal(t, 1, claim("ticket-2", "two"))
	finish("stale")
	value, _ := mock.Get("pending")
	require.Equal(t, "two", value)
	finish("two")
	require.False(t, mock.Exists("pending"))
	list, err := store.List(ctx, "private", 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"two"}, list)
	mock.FastForward(2 * time.Hour)
	require.Empty(t, mock.Keys())
}

func TestModelCheckSharedArtworkKeepsFingerprintStatus(t *testing.T) {
	mock := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mock.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	s := NewModelCheckStore(rdb)
	ctx := context.Background()
	require.NoError(t, s.Put(ctx, "latest", "limited", time.Hour))
	require.NoError(t, s.SaveReport(ctx, "mine", []byte("receipt"), "animations", []byte("drawing"), "", "ready", time.Hour, "", ""))
	items, err := s.List(ctx, "animations", 0, 5)
	require.NoError(t, err)
	require.Equal(t, []string{"drawing"}, items)
	require.Equal(t, "limited", rdb.Get(ctx, "latest").Val())
	require.False(t, mock.Exists(""))
	mock.FastForward(2 * time.Hour)
	require.Empty(t, mock.Keys())
}

func TestModelCheckListHeads(t *testing.T) {
	mock := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mock.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()
	store := NewModelCheckStore(rdb)
	require.NoError(t, rdb.LPush(ctx, "one", "old", "new").Err())
	require.NoError(t, rdb.LPush(ctx, "two", "latest").Err())
	got, err := store.ListHeads(ctx, []string{"gone", "one", "two"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"one": "new", "two": "latest"}, got)
}
