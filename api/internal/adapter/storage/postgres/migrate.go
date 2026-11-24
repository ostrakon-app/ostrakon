package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/ostrakon-app/ostrakon/api/migrations"
)

// getMigrate creates a new migrate instance
func (db *DB) getMigrate() (*migrate.Migrate, error) {
	// Convert pgxpool to standard *sql.DB for golang-migrate
	sqlDB := stdlib.OpenDBFromPool(db.Pool)

	// Create postgres driver for migrate
	driver, err := postgres.WithInstance(sqlDB, &postgres.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to create migrate driver: %w", err)
	}

	// Create source from embedded filesystem
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("failed to create migrate source: %w", err)
	}

	// Create migrate instance
	m, err := migrate.NewWithInstance("iofs", source, "postgres", driver)
	if err != nil {
		return nil, fmt.Errorf("failed to create migrate instance: %w", err)
	}

	return m, nil
}

// MigrateUp applies all pending database migrations
func (db *DB) MigrateUp() error {
	latest, err := LatestMigrationVersion()
	if err != nil {
		return err
	}
	if err := db.requireEventIDBackfill(latest); err != nil {
		return err
	}

	m, err := db.getMigrate()
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		var dirty migrate.ErrDirty
		if errors.As(err, &dirty) {
			return fmt.Errorf("database schema is dirty at version %d, a migration failed half way: fix it by hand, then run `ostrakon-api migrate force <version>`: %w", dirty.Version, err)
		}
		return fmt.Errorf("migration up failed: %w", err)
	}

	return nil
}

// MigrateDown rolls back the last migration
func (db *DB) MigrateDown() error {
	m, err := db.getMigrate()
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Steps(-1); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migration down failed: %w", err)
	}

	return nil
}

// MigrateStatus returns the current migration version and dirty state
func (db *DB) MigrateStatus() (version uint, dirty bool, err error) {
	m, err := db.getMigrate()
	if err != nil {
		return 0, false, err
	}
	defer m.Close()

	version, dirty, err = m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	return version, dirty, err
}

// MigrateTo migrates up or down to exactly the given version. Used to stop a
// rollout between two migrations that must not run back to back (BEC-202:
// events.id column, then the backfill, then NOT NULL).
func (db *DB) MigrateTo(version uint) error {
	if err := db.requireEventIDBackfill(version); err != nil {
		return err
	}

	m, err := db.getMigrate()
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migration to %d failed: %w", version, err)
	}

	return nil
}

// MigrateForce sets the migration version without running migrations
// Use this to fix a dirty database state
func (db *DB) MigrateForce(version int) error {
	m, err := db.getMigrate()
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Force(version); err != nil {
		return fmt.Errorf("migration force failed: %w", err)
	}

	return nil
}

// eventIDNotNullMigration is the migration that makes events.id NOT NULL.
const eventIDNotNullMigration uint = 36

// requireEventIDBackfill refuses to cross migration 36 while events rows
// without an id exist. The migration would fail anyway, but golang-migrate then
// leaves the database dirty; checking first keeps the schema clean and tells the
// operator what to run. An empty events table (fresh install, tests) passes.
func (db *DB) requireEventIDBackfill(target uint) error {
	if target < eventIDNotNullMigration {
		return nil
	}
	applied, dirty, err := db.MigrateStatus()
	if err != nil {
		return err
	}
	if dirty || applied >= eventIDNotNullMigration {
		return nil
	}

	ctx := context.Background()
	var hasTable, hasID bool
	err = db.Pool.QueryRow(ctx, `
		SELECT to_regclass('events') IS NOT NULL,
		       EXISTS (SELECT 1 FROM pg_attribute
		               WHERE attrelid = to_regclass('events') AND attname = 'id' AND NOT attisdropped)`).Scan(&hasTable, &hasID)
	if err != nil {
		return fmt.Errorf("failed to inspect events.id: %w", err)
	}
	if !hasTable {
		return nil
	}
	query := `SELECT count(*) FROM events`
	if hasID {
		query += ` WHERE id IS NULL`
	}

	var pending int64
	if err := db.Pool.QueryRow(ctx, query).Scan(&pending); err != nil {
		return fmt.Errorf("failed to count events without id: %w", err)
	}
	if pending > 0 {
		return fmt.Errorf("%d event row(s) have no id: run `ostrakon-api migrate up --to 35`, then `ostrakon-api migrate backfill-event-ids`, then `ostrakon-api migrate up`", pending)
	}
	return nil
}
