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

// BEC-233: migration 040 drops the stored pane range so existing panes follow
// the page, without touching the other config keys or the pinned order.
func TestMigration040_PaneRangeFollowPage(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-range")

	// Back to the schema before 040 (later migrations, if any, sit on top).
	for {
		version, dirty, err := db.DB.MigrateStatus()
		require.NoError(t, err)
		require.False(t, dirty)
		if version <= 39 {
			break
		}
		require.NoError(t, db.DB.MigrateDown())
	}

	old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Microsecond)
	insert := func(name, config string) uuid.UUID {
		id := uuid.New()
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, pinned, created_at, updated_at)
			VALUES ($1, $2, 'trigger', $3, $4, $5::jsonb, true, $6, $6)`,
			id, account.ID, uuid.New(), name, config, old)
		require.NoError(t, err)
		return id
	}
	withRange := insert("with range", `{"range":"7d","kind":"donut"}`)
	withoutRange := insert("without range", `{"kind":"map"}`)

	// Stop at 44: later migrations (045) delete panes whose scope row does not exist.
	require.NoError(t, db.DB.MigrateTo(44))

	read := func(id uuid.UUID) (hasRange bool, kind string, updated time.Time) {
		require.NoError(t, db.Pool.QueryRow(ctx,
			`SELECT config ? 'range', config->>'kind', updated_at FROM panes WHERE id = $1`, id).
			Scan(&hasRange, &kind, &updated))
		return
	}
	hasRange, kind, updated := read(withRange)
	assert.False(t, hasRange, "the stored range is dropped")
	assert.Equal(t, "donut", kind, "other config keys are kept")
	assert.True(t, old.Equal(updated), "updated_at (pinned order) is not bumped, got %s", updated)

	hasRange, kind, updated = read(withoutRange)
	assert.False(t, hasRange)
	assert.Equal(t, "map", kind)
	assert.True(t, old.Equal(updated))

	// The trigger is back on after the migration: a normal update bumps updated_at.
	_, err := db.Pool.Exec(ctx, `UPDATE panes SET name = 'renamed' WHERE id = $1`, withRange)
	require.NoError(t, err)
	_, _, updated = read(withRange)
	assert.True(t, updated.After(old), "pane_updated_at trigger re-enabled")

	// Down restores a 24h range on panes that have none (later migrations go down first).
	for {
		version, dirty, err := db.DB.MigrateStatus()
		require.NoError(t, err)
		require.False(t, dirty)
		if version <= 39 {
			break
		}
		require.NoError(t, db.DB.MigrateDown())
	}
	hasRange, _, _ = read(withoutRange)
	assert.True(t, hasRange, "down gives every pane a range back")
}
