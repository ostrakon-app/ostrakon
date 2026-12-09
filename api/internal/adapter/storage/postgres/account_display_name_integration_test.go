//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestAccountRepository_DisplayName(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	named := newIntegrationAccount(t, repo, "named")
	other := newIntegrationAccount(t, repo, "other")
	unnamed := newIntegrationAccount(t, repo, "unnamed")

	// A fresh account has no name.
	got, err := repo.GetByID(ctx, named.ID)
	require.NoError(t, err)
	assert.Nil(t, got.DisplayName)

	// Set, read back through GetByID.
	name := "Alice B."
	require.NoError(t, repo.UpdateDisplayName(ctx, named.ID, &name))
	got, err = repo.GetByID(ctx, named.ID)
	require.NoError(t, err)
	require.NotNil(t, got.DisplayName)
	assert.Equal(t, name, *got.DisplayName)

	// Not unique: two accounts can share a name.
	require.NoError(t, repo.UpdateDisplayName(ctx, other.ID, &name))

	// Bulk read returns the named accounts only, unknown ids are ignored.
	names, err := repo.GetDisplayNames(ctx, []uuid.UUID{named.ID, other.ID, unnamed.ID, uuid.New()})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]string{named.ID: name, other.ID: name}, names)

	empty, err := repo.GetDisplayNames(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)

	// Clear with nil: the column goes back to NULL.
	require.NoError(t, repo.UpdateDisplayName(ctx, named.ID, nil))
	got, err = repo.GetByID(ctx, named.ID)
	require.NoError(t, err)
	assert.Nil(t, got.DisplayName)
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM accounts WHERE id = $1 AND display_name IS NOT NULL`, named.ID))

	names, err = repo.GetDisplayNames(ctx, []uuid.UUID{named.ID, other.ID})
	require.NoError(t, err)
	assert.Equal(t, map[uuid.UUID]string{other.ID: name}, names)
}

// BEC-303: migration 046 adds a nullable accounts.display_name, leaving the
// existing rows untouched (NULL); down drops it.
func TestMigration046_AccountDisplayName(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 45)
	ctx := context.Background()
	accountID := newPre047Account(t, db.Pool, "display-name-migration")

	columnExists := func() (exists bool) {
		require.NoError(t, db.Pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'accounts' AND column_name = 'display_name')`).Scan(&exists))
		return
	}
	require.False(t, columnExists())

	require.NoError(t, db.DB.MigrateTo(46))
	assert.True(t, columnExists())
	var displayName *string
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1`, accountID).Scan(&displayName))
	assert.Nil(t, displayName, "existing accounts have no name")

	require.NoError(t, db.DB.MigrateTo(45))
	assert.False(t, columnExists(), "down drops the column")
	assert.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM accounts WHERE id = $1`, accountID), "down keeps the account")
}
