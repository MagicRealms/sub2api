package service

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionRenewalMonth(t *testing.T) {
	for _, tc := range []struct{ instant, expiry string }{
		{"2026-12-28T09:00:00-08:00", "2027-01-01T00:00:00+08:00"},
		{"2026-12-31T15:59:59Z", "2027-01-01T00:00:00+08:00"},
		{"2026-12-31T16:00:00Z", "2027-02-01T00:00:00+08:00"},
		{"2027-01-31T10:35:12+08:00", "2027-02-01T00:00:00+08:00"},
		{"2028-02-29T23:00:00+08:00", "2028-03-01T00:00:00+08:00"},
	} {
		now, err := time.Parse(time.RFC3339, tc.instant)
		require.NoError(t, err)
		require.Equal(t, tc.expiry, nextSubscriptionMonth(now).Format(time.RFC3339))
	}

	now := time.Date(2027, 1, 1, 0, 0, 0, 0, renewalZone)
	sub := renewedSubscriptionTerm(&UserSubscription{}, "", now, nextSubscriptionMonth(now))
	lastDay := now.AddDate(0, 0, 30)
	require.False(t, sub.NeedsMonthlyResetAt(lastDay))
	require.False(t, sub.canAutomaticallyResetMonthlyAt(lastDay))
	require.Equal(t, sub.ExpiresAt, *sub.MonthlyResetTime())
	sub.ExpiresAt = sub.ExpiresAt.AddDate(0, 1, 0)
	require.True(t, sub.canAutomaticallyResetMonthlyAt(lastDay))
	require.Equal(t, lastDay, *sub.MonthlyResetTime())
}

type renewalRepoStub struct {
	UserSubscriptionRepository
	t      *testing.T
	subs   []UserSubscription
	writes []UserSubscription
}

func (r *renewalRepoStub) ListForRenewal(ctx context.Context, lock bool) ([]UserSubscription, error) {
	require.Equal(r.t, lock, dbent.TxFromContext(ctx) != nil)
	return r.subs, nil
}

func (r *renewalRepoStub) RenewTerms(ctx context.Context, ids []int64, term *UserSubscription) (int, error) {
	require.NotNil(r.t, dbent.TxFromContext(ctx))
	for _, id := range ids {
		change := *term
		change.ID = id
		r.writes = append(r.writes, change)
	}
	return len(ids), nil
}

func TestSubscriptionRenewalRequiresCurrentPreview(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	defer func() { _ = client.Close() }()
	now := time.Date(2026, 12, 28, 19, 0, 0, 0, renewalZone)
	expiry := nextSubscriptionMonth(now)
	repo := &renewalRepoStub{t: t, subs: []UserSubscription{
		{ID: 1, Status: SubscriptionStatusActive, ExpiresAt: expiry},
		{ID: 2, Status: SubscriptionStatusExpired, ExpiresAt: now},
		{ID: 3, Status: SubscriptionStatusSuspended, ExpiresAt: expiry.AddDate(0, 0, 12)},
	}}
	svc := NewSubscriptionService(nil, repo, nil, client, nil)
	defer svc.Stop()
	svc.now = func() time.Time { return now }
	ctx := context.Background()
	preview, err := svc.PreviewRenewal(ctx)
	require.NoError(t, err)
	require.Equal(t, 3, preview.Count)
	require.Equal(t, 1, preview.Shortened)
	require.Equal(t, 1, preview.Reactivated)
	require.Equal(t, 1, preview.Suspended)
	now = expiry
	mock.ExpectBegin()
	mock.ExpectRollback()
	_, err = svc.RenewAllSubscriptions(ctx, preview.Revision)
	require.Error(t, err)
	require.Empty(t, repo.writes)

	preview, err = svc.PreviewRenewal(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, preview.Reactivated)
	repo.subs[0].MonthlyUsageUSD++
	mock.ExpectBegin()
	mock.ExpectCommit()
	result, err := svc.RenewAllSubscriptions(ctx, preview.Revision)
	require.NoError(t, err)
	require.Equal(t, preview, result)
	require.Len(t, repo.writes, 3)
	for i, term := range repo.writes {
		require.Equal(t, repo.subs[i].ID, term.ID)
		require.Equal(t, nextSubscriptionMonth(now), term.ExpiresAt)
		require.Equal(t, now, *term.MonthlyWindowStart)
	}
	require.Equal(t, SubscriptionStatusActive, repo.writes[1].Status)
	require.Equal(t, SubscriptionStatusSuspended, repo.writes[2].Status)
	repo.subs = repo.writes
	mock.ExpectBegin()
	mock.ExpectRollback()
	_, err = svc.RenewAllSubscriptions(ctx, preview.Revision)
	require.Error(t, err)
	require.Len(t, repo.writes, 3)
	require.NoError(t, mock.ExpectationsWereMet())
}
