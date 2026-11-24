package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Database migration commands",
	Long:  `Commands to manage database migrations (up, down, status).`,
}

var migrateUpCmd = &cobra.Command{
	Use:   "up",
	Short: "Apply all pending migrations",
	Long:  `Apply all pending database migrations to bring the schema up to date.`,
	RunE:  runMigrateUp,
}

var migrateBackfillEventIDsCmd = &cobra.Command{
	Use:   "backfill-event-ids",
	Short: "Assign ids to existing events (BEC-202 step b)",
	Long: `Assign an id to every live event that has none, one day per transaction,
then verify no NULL id remains and vacuum. Run it after migration 35 and before
migration 36. Idempotent and resumable. Expired events are deleted, not backfilled.`,
	RunE: runMigrateBackfillEventIDs,
}

var migrateDownCmd = &cobra.Command{
	Use:   "down",
	Short: "Rollback the last migration",
	Long:  `Rollback the most recently applied database migration.`,
	RunE:  runMigrateDown,
}

var migrateStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show current migration status",
	Long:  `Display the current migration version and state.`,
	RunE:  runMigrateStatus,
}

var migrateForceCmd = &cobra.Command{
	Use:   "force [version]",
	Short: "Force set migration version (fix dirty state)",
	Long:  `Force set the migration version without running migrations. Use this to fix a dirty database state.`,
	Args:  cobra.ExactArgs(1),
	RunE:  runMigrateForce,
}

// migrateUpTo stops `migrate up` at a version (0 = latest).
var migrateUpTo uint

func init() {
	migrateUpCmd.Flags().UintVar(&migrateUpTo, "to", 0, "migrate up to this version only (default: latest)")

	rootCmd.AddCommand(migrateCmd)
	migrateCmd.AddCommand(migrateBackfillEventIDsCmd)
	migrateCmd.AddCommand(migrateUpCmd)
	migrateCmd.AddCommand(migrateDownCmd)
	migrateCmd.AddCommand(migrateStatusCmd)
	migrateCmd.AddCommand(migrateForceCmd)
}

func getDB() (*postgres.DB, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load configuration: %w", err)
	}

	ctx := context.Background()
	db, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	return db, nil
}

func runMigrateUp(cmd *cobra.Command, args []string) error {
	db, err := getDB()
	if err != nil {
		return err
	}
	defer db.Close()

	slog.Info("applying migrations...")

	if migrateUpTo > 0 {
		if err := db.MigrateTo(migrateUpTo); err != nil {
			return fmt.Errorf("migration failed: %w", err)
		}
	} else if err := db.MigrateUp(); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	version, dirty, err := db.MigrateStatus()
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}

	slog.Info("migrations applied successfully", "version", version, "dirty", dirty)
	return nil
}

func runMigrateBackfillEventIDs(cmd *cobra.Command, args []string) error {
	db, err := getDB()
	if err != nil {
		return err
	}
	defer db.Close()

	slog.Info("backfilling events.id...")

	err = db.BackfillEventIDs(cmd.Context(), func(day time.Time, assigned, purged int64) {
		if assigned > 0 || purged > 0 {
			slog.Info("day processed", "day", day.Format(time.DateOnly), "assigned", assigned, "purged_expired", purged)
		}
	})
	if err != nil {
		return fmt.Errorf("backfill failed: %w", err)
	}

	slog.Info("events.id backfill complete; apply the remaining migrations with `migrate up`")
	return nil
}

func runMigrateDown(cmd *cobra.Command, args []string) error {
	db, err := getDB()
	if err != nil {
		return err
	}
	defer db.Close()

	// Get current version before rollback
	versionBefore, _, err := db.MigrateStatus()
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}

	if versionBefore == 0 {
		slog.Info("no migrations to rollback")
		return nil
	}

	slog.Info("rolling back last migration...", "current_version", versionBefore)

	if err := db.MigrateDown(); err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}

	version, dirty, err := db.MigrateStatus()
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}

	slog.Info("rollback completed", "version", version, "dirty", dirty)
	return nil
}

func runMigrateStatus(cmd *cobra.Command, args []string) error {
	db, err := getDB()
	if err != nil {
		return err
	}
	defer db.Close()

	version, dirty, err := db.MigrateStatus()
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}

	if version == 0 {
		slog.Info("no migrations applied yet")
	} else {
		slog.Info("migration status", "version", version, "dirty", dirty)
	}

	if dirty {
		slog.Warn("database is in dirty state - a migration may have failed")
	}

	return nil
}

func runMigrateForce(cmd *cobra.Command, args []string) error {
	version, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("invalid version number: %w", err)
	}

	db, err := getDB()
	if err != nil {
		return err
	}
	defer db.Close()

	slog.Info("forcing migration version...", "version", version)

	if err := db.MigrateForce(version); err != nil {
		return fmt.Errorf("force failed: %w", err)
	}

	slog.Info("migration version forced successfully", "version", version)
	return nil
}
