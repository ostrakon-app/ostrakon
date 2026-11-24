//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func newDeleteExpiredFixture(t *testing.T) (*testhelpers.TestDB, *postgres.EventRepository, string) {
	t.Helper()
	db := testhelpers.NewTestDB(t)
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "delexp")
	trigger := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "delexp-trigger", domain.VisibilityPrivate)
	return db, postgres.NewEventRepository(db.DB), trigger.ID.String()
}

func scalarString(t *testing.T, db *testhelpers.TestDB, query string, args ...any) string {
	t.Helper()
	var s string
	require.NoError(t, db.Pool.QueryRow(context.Background(), query, args...).Scan(&s))
	return s
}

// A ctid is only unique within one chunk: an expired row and a live row of
// different chunks can share it, and a ctid-only delete removes both.
func TestEventRepository_DeleteExpired_SameCtidAcrossChunks(t *testing.T) {
	db, repo, trigger := newDeleteExpiredFixture(t)
	ctx := context.Background()

	_, err := db.Pool.Exec(ctx, `INSERT INTO events VALUES (now() - interval '60 days', $1, '{}', now() - interval '1 day')`, trigger)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `INSERT INTO events VALUES (now(), $1, '{}', now() + interval '60 days')`, trigger)
	require.NoError(t, err)

	require.Equal(t, 2, countRows(t, db.Pool, `SELECT count(DISTINCT tableoid) FROM events`), "rows must sit in separate chunks")
	require.Equal(t, 1, countRows(t, db.Pool, `SELECT count(DISTINCT ctid) FROM events`), "rows must share the same ctid")

	deleted, err := repo.DeleteExpired(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	require.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM events`))
	require.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM events WHERE expires_at > now()`), "the live row must survive")
}

// Several batches (batch size is 10000), several chunks, expired and live rows
// interleaved in every chunk: exactly the live rows must survive.
func TestEventRepository_DeleteExpired_MultiChunkMultiBatch(t *testing.T) {
	db, repo, trigger := newDeleteExpiredFixture(t)
	ctx := context.Background()

	// Alternate which kind is inserted first so expired and live rows of different
	// chunks land on the same ctids.
	for chunk := 0; chunk < 4; chunk++ {
		kinds := []string{"expired", "live"}
		if chunk%2 == 1 {
			kinds = []string{"live", "expired"}
		}
		for n, kind := range kinds {
			expires := "now() + interval '30 days'"
			if kind == "expired" {
				expires = "now() - interval '1 hour'"
			}
			_, err := db.Pool.Exec(ctx, `
				INSERT INTO events
				SELECT now() - make_interval(days => $2) + make_interval(secs => i + $3), $1, '{}', `+expires+`
				FROM generate_series(1, 6000) i`, trigger, 30*(chunk+1), n*6000)
			require.NoError(t, err)
		}
	}
	require.GreaterOrEqual(t, countRows(t, db.Pool, `SELECT count(DISTINCT tableoid) FROM events`), 4)
	require.Equal(t, 48000, countRows(t, db.Pool, `SELECT count(*) FROM events`))
	require.Positive(t, countRows(t, db.Pool, `SELECT count(*) FROM events a JOIN events b ON a.ctid = b.ctid AND a.tableoid <> b.tableoid WHERE a.expires_at <= now() AND b.expires_at > now()`), "expired and live rows must share ctids")

	const liveSet = `SELECT COALESCE(string_agg(time::text, ',' ORDER BY time), '') FROM events WHERE expires_at > now()`
	before := scalarString(t, db, liveSet)

	deleted, err := repo.DeleteExpired(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 24000, deleted)
	require.Equal(t, 24000, countRows(t, db.Pool, `SELECT count(*) FROM events`))
	require.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM events WHERE expires_at <= now()`))
	require.Equal(t, before, scalarString(t, db, liveSet), "the surviving set must be exactly the live rows")
}
