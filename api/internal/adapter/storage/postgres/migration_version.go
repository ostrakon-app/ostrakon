package postgres

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/ostrakon-app/ostrakon/api/migrations"
)

// LatestMigrationVersion returns the highest version among the embedded up
// migrations. It is used at startup to warn when the applied schema lags behind.
func LatestMigrationVersion() (uint, error) {
	return latestMigrationVersion(migrations.FS)
}

// latestMigrationVersion scans an fs.FS for *.up.sql files and returns the
// highest leading version number.
func latestMigrationVersion(fsys fs.FS) (uint, error) {
	matches, err := fs.Glob(fsys, "*.up.sql")
	if err != nil {
		return 0, fmt.Errorf("list embedded migrations: %w", err)
	}

	var latest uint
	for _, name := range matches {
		version, err := migrationVersion(name)
		if err != nil {
			continue
		}
		if version > latest {
			latest = version
		}
	}
	return latest, nil
}

// MigrationLags reports whether the applied schema version is behind the
// latest embedded migration version.
func MigrationLags(applied, latest uint) bool {
	return applied < latest
}

// migrationVersion extracts the numeric version from a migration filename such
// as "030_backfill_trigger_owner.up.sql".
func migrationVersion(name string) (uint, error) {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	i := strings.IndexByte(name, '_')
	if i <= 0 {
		return 0, fmt.Errorf("invalid migration filename %q: missing version prefix", name)
	}
	version, err := strconv.ParseUint(name[:i], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid migration version in %q: %w", name, err)
	}
	return uint(version), nil
}
