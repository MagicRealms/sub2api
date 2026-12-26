//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOpsAccountStatsScopeAndMeasurements(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	u := mustCreateUser(t, client, &service.User{})
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID})
	group := mustCreateGroup(t, client, &service.Group{Name: "account-stats", Platform: "openai"})
	other := mustCreateGroup(t, client, &service.Group{Name: "account-stats-other"})
	active := mustCreateAccount(t, client, &service.Account{Name: "line", Platform: "openai"})
	idle := mustCreateAccount(t, client, &service.Account{Name: "line", Platform: "openai"})
	old := mustCreateAccount(t, client, &service.Account{Name: "removed", Platform: "openai"})
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM usage_logs WHERE user_id=$1", u.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM account_groups WHERE group_id IN ($1,$2)", group.ID, other.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM accounts WHERE id IN ($1,$2,$3)", active.ID, idle.ID, old.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM groups WHERE id IN ($1,$2)", group.ID, other.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM api_keys WHERE id=$1", key.ID)
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id=$1", u.ID)
	})
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := integrationDB.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO account_groups(account_id,group_id) VALUES ($1,$3),($1,$4),($2,$3)", active.ID, idle.ID, group.ID, other.ID)
	exec("UPDATE accounts SET deleted_at=NOW() WHERE id=$1", old.ID)
	exec("UPDATE groups SET exclude_from_ops=true WHERE id=$1", other.ID)
	start := time.Date(2021, 6, 12, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	n := 0
	insert := func(acc, g int64, at time.Time, in, write, read, out, dur int, first any, agent string) {
		t.Helper()
		n++
		exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,group_id,request_id,model,input_tokens,cache_creation_tokens,cache_read_tokens,output_tokens,duration_ms,first_token_ms,user_agent,created_at)
 VALUES ($1,$2,$3,$4,$5,'demo',$6,$7,$8,$9,$10,$11,$12,$13)`, u.ID, key.ID, acc, g, fmt.Sprintf("stats-%d-%d", u.ID, n), in, write, read, out, dur, first, agent, at)
	}
	insert(active.ID, group.ID, start, 10, 0, 90, 100, 1000, 100, "")
	insert(active.ID, group.ID, start, 800, 100, 100, 300, 9000, 400, "")
	insert(active.ID, group.ID, start, 0, 0, 0, 20, 0, nil, "")
	insert(active.ID, group.ID, start, 0, 0, 0, 0, 500, 150, "")
	insert(active.ID, group.ID, end, 900, 0, 0, 1000, 900, 333, "")
	insert(active.ID, group.ID, start.Add(-time.Second), 900, 0, 0, 1000, 900, 333, "")
	insert(active.ID, group.ID, start, 100, 0, 0, 1000, 900, 333, service.ChannelMonitorProbeLogAgent)
	insert(active.ID, other.ID, start, 450, 0, 0, 300, 1000, 100, "")
	insert(old.ID, group.ID, start, 0, 0, 0, 4, 0, nil, "")
	repo := NewOpsRepository(integrationDB)
	load := func(platform string, g *int64) map[int64]service.OpsAccountStatsItem {
		t.Helper()
		rows, err := repo.GetDashboardAccountStats(ctx, &service.OpsDashboardFilter{StartTime: start, EndTime: end, GroupID: g, Platform: platform})
		require.NoError(t, err)
		result := map[int64]service.OpsAccountStatsItem{}
		for _, r := range rows {
			require.NotContains(t, result, r.AccountID)
			result[r.AccountID] = r
		}
		return result
	}
	for _, rows := range []map[int64]service.OpsAccountStatsItem{load("", nil), load(" OpenAI ", &group.ID)} {
		require.Contains(t, rows, idle.ID)
		require.Zero(t, rows[idle.ID].RequestCount)
		require.Nil(t, rows[idle.ID].CacheHitRate)
		require.Nil(t, rows[idle.ID].LastRequestAt)
		require.True(t, rows[old.ID].Deleted)
		require.Nil(t, rows[old.ID].MedianFirstTokenMs)
		require.Nil(t, rows[old.ID].AvgTokensPerSec)
		r := rows[active.ID]
		require.EqualValues(t, 3, r.RequestCount)
		require.EqualValues(t, 1100, r.TotalPromptTokens)
		require.EqualValues(t, 420, r.TotalOutputTokens)
		require.InDelta(t, 19000.0/1100, *r.CacheHitRate, 1e-6)
		require.Equal(t, 40.0, *r.AvgTokensPerSec)
		require.EqualValues(t, 2, r.RequestsWithFirstToken)
		require.Equal(t, 250.0, *r.MedianFirstTokenMs)
		require.Equal(t, 250.0, *r.AvgFirstTokenMs)
		require.InDelta(t, 385.0, *r.P95FirstTokenMs, 0.01)
		require.True(t, start.Equal(*r.LastRequestAt))
	}
	require.Empty(t, load("anthropic", &group.ID))
	scoped := load("", &other.ID)
	require.Len(t, scoped, 1)
	require.EqualValues(t, 1, scoped[active.ID].RequestCount)
	require.Zero(t, *scoped[active.ID].CacheHitRate)
}
