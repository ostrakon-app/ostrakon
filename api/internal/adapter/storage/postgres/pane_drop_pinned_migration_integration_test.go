//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-250: migration 044 drops panes.pinned (and its partial index) without
// touching the rows nor updated_at; down brings the column back, true everywhere.
func TestMigration044_DropPinned(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 43)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-drop-pinned")

	old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Microsecond)
	id := uuid.New()
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, pinned, position, width, created_at, updated_at)
		VALUES ($1, $2, 'trigger', $3, 'kept', '{"viz":"bars"}'::jsonb, true, 3, 'full', $4, $4)`,
		id, account.ID, uuid.New(), old)
	require.NoError(t, err)

	columnExists := func() (exists bool) {
		require.NoError(t, db.Pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'panes' AND column_name = 'pinned')`).Scan(&exists))
		return
	}
	indexExists := func() (exists bool) {
		require.NoError(t, db.Pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'idx_panes_pinned')`).Scan(&exists))
		return
	}
	require.True(t, columnExists())
	require.True(t, indexExists())

	require.NoError(t, db.DB.MigrateTo(44))

	assert.False(t, columnExists(), "pinned column dropped")
	assert.False(t, indexExists(), "partial pinned index dropped with it")
	var name, width string
	var position int
	var updated time.Time
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT name, width, position, updated_at FROM panes WHERE id = $1`, id).
		Scan(&name, &width, &position, &updated))
	assert.Equal(t, "kept", name)
	assert.Equal(t, "full", width)
	assert.Equal(t, 3, position)
	assert.True(t, old.Equal(updated), "updated_at is not bumped, got %s", updated)

	// The updated_at trigger no longer reads the dropped column: a layout change
	// keeps updated_at, an edit bumps it.
	_, err = db.Pool.Exec(ctx, `UPDATE panes SET width = 'half', position = 1 WHERE id = $1`, id)
	require.NoError(t, err)
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT updated_at FROM panes WHERE id = $1`, id).Scan(&updated))
	assert.True(t, old.Equal(updated), "a layout change keeps updated_at")
	_, err = db.Pool.Exec(ctx, `UPDATE panes SET name = 'renamed' WHERE id = $1`, id)
	require.NoError(t, err)
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT updated_at FROM panes WHERE id = $1`, id).Scan(&updated))
	assert.True(t, updated.After(old), "an edit bumps updated_at")
	before := updated

	require.NoError(t, db.DB.MigrateTo(43))

	assert.True(t, columnExists(), "down re-adds the column")
	assert.True(t, indexExists(), "down re-creates the index")
	var pinned bool
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT pinned FROM panes WHERE id = $1`, id).Scan(&pinned))
	assert.True(t, pinned, "down defaults every pane to pinned")
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT updated_at FROM panes WHERE id = $1`, id).Scan(&updated))
	assert.True(t, before.Equal(updated), "down does not bump updated_at either")
}
