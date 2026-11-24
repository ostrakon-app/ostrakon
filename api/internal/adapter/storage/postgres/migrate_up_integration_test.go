//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// TestMigrateUp_ConcurrentAndIdempotent is what `serve` relies on when
// database.auto_migrate is on: several instances starting together on a
// database behind the latest migration all succeed, and a restart on an
// up-to-date schema is a no-op.
func TestMigrateUp_ConcurrentAndIdempotent(t *testing.T) {
	tdb := testhelpers.NewTestDBAt(t, 10)

	latest, err := postgres.LatestMigrationVersion()
	require.NoError(t, err)

	const instances = 4
	var wg sync.WaitGroup
	errs := make([]error, instances)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = tdb.DB.MigrateUp()
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	version, dirty, err := tdb.DB.MigrateStatus()
	require.NoError(t, err)
	assert.Equal(t, latest, version)
	assert.False(t, dirty)

	// Up to date: golang-migrate's ErrNoChange is not an error.
	require.NoError(t, tdb.DB.MigrateUp())
}

func TestMigrateUp_RefusesDirtySchema(t *testing.T) {
	tdb := testhelpers.NewTestDBAt(t, 10)
	_, err := tdb.Pool.Exec(context.Background(), `UPDATE schema_migrations SET dirty = true`)
	require.NoError(t, err)

	err = tdb.DB.MigrateUp()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "dirty at version 10")
	assert.Contains(t, err.Error(), "migrate force")
	version, dirty, err := tdb.DB.MigrateStatus()
	require.NoError(t, err)
	assert.Equal(t, uint(10), version, "nothing was applied")
	assert.True(t, dirty)
}
