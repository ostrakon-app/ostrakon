//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
	"github.com/ostrakon-app/ostrakon/api/migrations"
)

func indexExists(t *testing.T, db *testhelpers.TestDB, name string) bool {
	t.Helper()
	return countRows(t, db.Pool, `SELECT count(*) FROM pg_indexes WHERE tablename = 'events' AND indexname = $1`, name) > 0
}

// BEC-202: the rollout order (a) column, (b) backfill, (c) NOT NULL + index
// must hold on a populated table, and (c) must fail loudly while NULL ids remain.
func TestEventIDMigrationSteps(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 34)
	ctx := context.Background()

	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec202mig")
	trigger := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "bec202-mig", domain.VisibilityPrivate)

	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.Pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}

	// Existing data before the id column: live rows over three days with a
	// repeated timestamp, plus expired rows.
	exec(`INSERT INTO events (time, trigger_id, metadata, expires_at)
	      SELECT date_trunc('day', now()) - (g % 3 || ' days')::interval + interval '1 hour', $1, '{}', now() + interval '30 days'
	      FROM generate_series(1, 30) g`, trigger.ID)
	exec(`INSERT INTO events (time, trigger_id, metadata, expires_at)
	      SELECT now() - interval '5 days' - (g || ' minutes')::interval, $1, '{}', now() - interval '1 day'
	      FROM generate_series(1, 5) g`, trigger.ID)

	// (a)
	require.NoError(t, db.DB.MigrateTo(35))
	assert.Equal(t, 35, countRows(t, db.Pool, `SELECT count(*) FROM events WHERE id IS NULL`), "existing rows are not rewritten")

	// Rows inserted through BulkInsert (CopyFrom omits id) get an id from the default.
	repo := postgres.NewEventRepository(db.DB)
	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{
		tieEvent(trigger.ID, time.Now(), "new-1"), tieEvent(trigger.ID, time.Now(), "new-2"),
	}))
	assert.Equal(t, 2, countRows(t, db.Pool, `SELECT count(*) FROM events WHERE id IS NOT NULL`))

	// (c) is refused while NULL ids remain, without leaving the database dirty.
	err := db.DB.MigrateTo(36)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "backfill-event-ids")
	applied, dirty, err := db.DB.MigrateStatus()
	require.NoError(t, err)
	assert.Equal(t, uint(35), applied)
	assert.False(t, dirty)

	// The migration file itself also fails loudly, and changes nothing.
	sqlBytes, err := migrations.FS.ReadFile("036_events_id_not_null.up.sql")
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, string(sqlBytes))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "backfill incomplete")
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM pg_attribute WHERE attrelid = 'events'::regclass AND attname = 'id' AND attnotnull`))

	// (b) backfill: live rows get distinct ids, expired rows are purged.
	var days int
	require.NoError(t, db.DB.BackfillEventIDs(ctx, func(_ time.Time, assigned, purged int64) { days++ }))
	assert.Positive(t, days)
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM events WHERE id IS NULL`))
	assert.Equal(t, 32, countRows(t, db.Pool, `SELECT count(*) FROM events`), "30 live + 2 new, 5 expired purged")
	assert.Equal(t, 32, countRows(t, db.Pool, `SELECT count(DISTINCT id) FROM events`), "ids are unique")

	// Idempotent.
	require.NoError(t, db.DB.BackfillEventIDs(ctx, nil))
	assert.Equal(t, 32, countRows(t, db.Pool, `SELECT count(*) FROM events`))

	// (c)
	require.NoError(t, db.DB.MigrateTo(36))
	assert.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM pg_attribute WHERE attrelid = 'events'::regclass AND attname = 'id' AND attnotnull`))
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM pg_constraint WHERE conrelid = 'events'::regclass AND conname = 'events_id_not_null'`), "temporary CHECK is dropped")
	require.ErrorIs(t, repo.CheckEventIDsReady(ctx), domain.ErrEventIDsNotReady, "index migration still pending")

	require.NoError(t, db.DB.MigrateUp())
	assert.True(t, indexExists(t, db, "idx_events_trigger_time_id"))
	assert.False(t, indexExists(t, db, "idx_events_trigger_id"), "redundant prefix index dropped")
	require.NoError(t, repo.CheckEventIDsReady(ctx))

	// Every step rolls back.
	require.NoError(t, db.DB.MigrateTo(34))
	assert.False(t, indexExists(t, db, "idx_events_trigger_time_id"))
	assert.True(t, indexExists(t, db, "idx_events_trigger_id"), "038 down restores the old index")
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM pg_attribute WHERE attrelid = 'events'::regclass AND attname = 'id' AND NOT attisdropped`))
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM pg_class WHERE relname = 'events_id_seq'`))
}

func TestBackfillEventIDs_RequiresColumn(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 34)
	err := db.DB.BackfillEventIDs(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migrate up --to 35")
}
