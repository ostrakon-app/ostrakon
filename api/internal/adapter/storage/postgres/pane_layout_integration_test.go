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
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-234: pane position and width, and the updated_at trigger that must ignore them.
func TestPaneLayout(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-layout")
	repo := postgres.NewPaneRepository(db.DB)
	scopeID := uuid.New()

	config := domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h}
	create := func(scope uuid.UUID, name string) *domain.Pane {
		t.Helper()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, scope, name, config)
		require.NoError(t, repo.Create(ctx, pane))
		return pane
	}
	names := func(panes []*domain.Pane) []string {
		out := make([]string, len(panes))
		for i, p := range panes {
			out[i] = p.Name
		}
		return out
	}
	list := func(scope uuid.UUID) []*domain.Pane {
		t.Helper()
		panes, err := repo.ListByScope(ctx, account.ID, "trigger", scope)
		require.NoError(t, err)
		return panes
	}

	a, b, c := create(scopeID, "a"), create(scopeID, "b"), create(scopeID, "c")
	assert.Equal(t, []string{"a", "b", "c"}, names(list(scopeID)), "new panes append")

	t.Run("reorder persists the order", func(t *testing.T) {
		ok, err := repo.Reorder(ctx, account.ID, "trigger", scopeID, []uuid.UUID{c.ID, a.ID, b.ID})
		require.NoError(t, err)
		require.True(t, ok)
		panes := list(scopeID)
		assert.Equal(t, []string{"c", "a", "b"}, names(panes))
		assert.Equal(t, []int{0, 1, 2}, []int{panes[0].Position, panes[1].Position, panes[2].Position})

		d := create(scopeID, "d")
		assert.Equal(t, []string{"c", "a", "b", "d"}, names(list(scopeID)))
		assert.Equal(t, 3, list(scopeID)[3].Position, "%s", d.ID)
	})

	t.Run("a foreign or out-of-scope id rolls everything back", func(t *testing.T) {
		before := names(list(scopeID))
		other := create(uuid.New(), "elsewhere")

		ok, err := repo.Reorder(ctx, account.ID, "trigger", scopeID, []uuid.UUID{b.ID, other.ID})
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Equal(t, before, names(list(scopeID)))

		ok, err = repo.Reorder(ctx, account.ID, "trigger", scopeID, []uuid.UUID{b.ID, uuid.New()})
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Equal(t, before, names(list(scopeID)))

		ok, err = repo.Reorder(ctx, uuid.New(), "trigger", scopeID, []uuid.UUID{b.ID})
		require.NoError(t, err)
		assert.False(t, ok, "another account cannot move the pane")
	})

	t.Run("a layout change does not bump updated_at, an edit does", func(t *testing.T) {
		old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Microsecond)
		_, err := db.Pool.Exec(ctx, `ALTER TABLE panes DISABLE TRIGGER pane_updated_at`)
		require.NoError(t, err)
		_, err = db.Pool.Exec(ctx, `UPDATE panes SET updated_at = $1 WHERE id = $2`, old, a.ID)
		require.NoError(t, err)
		_, err = db.Pool.Exec(ctx, `ALTER TABLE panes ENABLE TRIGGER pane_updated_at`)
		require.NoError(t, err)

		full := domain.PaneWidthFull
		_, err = repo.Update(ctx, a.ID, account.ID, port.PaneUpdate{Width: &full})
		require.NoError(t, err)
		ok, err := repo.Reorder(ctx, account.ID, "trigger", scopeID, []uuid.UUID{a.ID, c.ID, b.ID})
		require.NoError(t, err)
		require.True(t, ok)

		got, err := repo.Get(ctx, a.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.PaneWidthFull, got.Width)
		assert.True(t, old.Equal(got.UpdatedAt), "layout change must keep updated_at, got %s", got.UpdatedAt)

		name := "renamed"
		edited, err := repo.Update(ctx, a.ID, account.ID, port.PaneUpdate{Name: &name})
		require.NoError(t, err)
		assert.True(t, edited.UpdatedAt.After(old), "an edit bumps updated_at")
	})

	t.Run("the width check rejects unknown values", func(t *testing.T) {
		_, err := db.Pool.Exec(ctx, `UPDATE panes SET width = 'wide' WHERE id = $1`, a.ID)
		assert.Error(t, err)
	})
}

// BEC-234: migration 042 makes existing map panes full width (their current look)
// and leaves the other panes, and updated_at, alone.
func TestMigration042_MapPanesFullWidth(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 41)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-width")

	old := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Microsecond)
	insert := func(viz string) uuid.UUID {
		id := uuid.New()
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO panes (id, account_id, scope_type, scope_id, name, config, created_at, updated_at)
			VALUES ($1, $2, 'trigger', $3, $4, jsonb_build_object('viz', $4::text), $5, $5)`,
			id, account.ID, uuid.New(), viz, old)
		require.NoError(t, err)
		return id
	}
	mapID, barsID := insert("map"), insert("bars")

	// Stop at 44: later migrations (045) delete panes whose scope row does not exist.
	require.NoError(t, db.DB.MigrateTo(44))

	read := func(id uuid.UUID) (width string, position int, updated time.Time) {
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT width, position, updated_at FROM panes WHERE id = $1`, id).
			Scan(&width, &position, &updated))
		return
	}
	width, position, updated := read(mapID)
	assert.Equal(t, "full", width)
	assert.Equal(t, 0, position)
	assert.True(t, old.Equal(updated), "updated_at is not bumped, got %s", updated)
	width, _, _ = read(barsID)
	assert.Equal(t, "half", width)
}
