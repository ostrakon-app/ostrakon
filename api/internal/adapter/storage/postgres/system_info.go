package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SystemInfoRepository implements port.SystemInfoRepository.
type SystemInfoRepository struct {
	db *DB
}

// NewSystemInfoRepository creates a new system info repository.
func NewSystemInfoRepository(db *DB) *SystemInfoRepository {
	return &SystemInfoRepository{db: db}
}

// MigrationStatus reads the version golang-migrate recorded in schema_migrations.
func (r *SystemInfoRepository) MigrationStatus(ctx context.Context) (uint, bool, error) {
	var version int64
	var dirty bool
	err := r.db.Pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("read schema_migrations: %w", err)
	}
	return uint(version), dirty, nil
}

// ExpectedMigration returns the highest embedded migration version.
func (r *SystemInfoRepository) ExpectedMigration() (uint, error) {
	return LatestMigrationVersion()
}

// TimescaleDBVersion returns the timescaledb extension version, "" when absent.
func (r *SystemInfoRepository) TimescaleDBVersion(ctx context.Context) (string, error) {
	var version string
	err := r.db.Pool.QueryRow(ctx, `SELECT extversion FROM pg_extension WHERE extname = 'timescaledb'`).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read timescaledb version: %w", err)
	}
	return version, nil
}
