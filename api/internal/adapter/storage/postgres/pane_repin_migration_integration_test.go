//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BEC-249: migration 043 re-pins the unpinned panes at the end of their scope, in
// creation order, without touching the pinned ones nor updated_at.
func TestMigration043_RepinUnpinnedPanes(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-repin")

	toVersion := func(target uint) {
		t.Helper()
		for {
			version, dirty, err := db.DB.MigrateStatus()
			require.NoError(t, err)
			require.False(t, dirty)
			if version <= target {
				return
			}
			require.NoError(t, db.DB.MigrateDown())
		}
	}
	toVersion(42)

	scope, otherScope := uuid.New(), uuid.New()
	old := time.Now().Add(-240 * time.Hour).UTC().Truncate(time.Microsecond)
	insert := func(scopeID uuid.UUID, name string, pinned bool, position int, ageHours int) uuid.UUID {
		id := uuid.New()
		created := old.Add(time.Duration(-ageHours) * time.Hour)
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, pinned, position, created_at, updated_at)
			VALUES ($1, $2, 'trigger', $3, $4, '{"viz":"bars"}'::jsonb, $5, $6, $7, $7)`,
			id, account.ID, scopeID, name, pinned, position, created)
		require.NoError(t, err)
		return id
	}
	// Inserted out of creation order on purpose: u-late (1h old) before u-early (50h old).
	pinned1 := insert(scope, "p1", true, 0, 100)
	pinned2 := insert(scope, "p2", true, 4, 90)
	uLate := insert(scope, "u-late", false, 0, 1)
	uEarly := insert(scope, "u-early", false, 0, 50)
	alone := insert(otherScope, "alone", false, 0, 10)

	require.NoError(t, db.DB.MigrateTo(43))

	type row struct {
		pinned   bool
		position int
		updated  time.Time
		created  time.Time
	}
	read := func(id uuid.UUID) (r row) {
		require.NoError(t, db.Pool.QueryRow(ctx,
			`SELECT pinned, position, updated_at, created_at FROM panes WHERE id = $1`, id).
			Scan(&r.pinned, &r.position, &r.updated, &r.created))
		return
	}

	for _, id := range []uuid.UUID{pinned1, pinned2, uLate, uEarly, alone} {
		r := read(id)
		assert.True(t, r.pinned)
		assert.True(t, r.created.Equal(r.updated), "updated_at is not bumped by the re-pin, got %s", r.updated)
	}
	assert.Equal(t, 0, read(pinned1).position, "pinned panes keep their position")
	assert.Equal(t, 4, read(pinned2).position)
	assert.Equal(t, 5, read(uEarly).position, "after the max pinned position, oldest first")
	assert.Equal(t, 6, read(uLate).position)
	assert.Equal(t, 0, read(alone).position, "a scope with no pinned pane starts at 0")

	// The trigger is back on after the migration: a normal update bumps updated_at.
	_, err := db.Pool.Exec(ctx, `UPDATE panes SET name = 'renamed' WHERE id = $1`, uEarly)
	require.NoError(t, err)
	assert.True(t, read(uEarly).updated.After(old), "pane_updated_at trigger re-enabled")

	// Down is a no-op: the panes stay pinned.
	toVersion(42)
	assert.True(t, read(uLate).pinned)
	assert.Equal(t, 6, read(uLate).position)
}
