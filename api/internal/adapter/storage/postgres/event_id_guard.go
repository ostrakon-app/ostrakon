package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// EventIDsMinMigration is the migration that completes the events.id rollout
// (037: id NOT NULL since 036, plus the (trigger_id, time, id) index). The
// code that reads id must never run on a schema below it, so the rollout
// stays ordered: 035 column, backfill, 036/037/038, then this binary.
const EventIDsMinMigration uint = 37

// CheckEventIDsReady reports whether the schema is safe for code reading
// events.id: migration >= EventIDsMinMigration, not dirty, and the column
// really NOT NULL (a forced version cannot fake the catalog). It returns an
// error wrapping domain.ErrEventIDsNotReady otherwise.
func (r *EventRepository) CheckEventIDsReady(ctx context.Context) error {
	var version int64
	var dirty bool
	err := r.db.Pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("failed to read schema version: %w", err)
	}
	if dirty || version < int64(EventIDsMinMigration) {
		return fmt.Errorf("%w (applied migration %d, dirty=%t, need >= %d)", domain.ErrEventIDsNotReady, version, dirty, EventIDsMinMigration)
	}

	var notNull bool
	err = r.db.Pool.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT attnotnull FROM pg_attribute
			 WHERE attrelid = 'events'::regclass AND attname = 'id' AND NOT attisdropped),
			false)`).Scan(&notNull)
	if err != nil {
		return fmt.Errorf("failed to inspect events.id: %w", err)
	}
	if !notNull {
		return fmt.Errorf("%w (events.id is nullable)", domain.ErrEventIDsNotReady)
	}
	return nil
}

// ensureEventIDsReady runs CheckEventIDsReady until it passes once.
func (r *EventRepository) ensureEventIDsReady(ctx context.Context) error {
	if r.idsReady.Load() {
		return nil
	}
	if err := r.CheckEventIDsReady(ctx); err != nil {
		return err
	}
	r.idsReady.Store(true)
	return nil
}
