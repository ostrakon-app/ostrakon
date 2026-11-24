package postgres

import (
	"context"
	"fmt"
	"time"
)

// EventIDBackfillProgress is called after each day is processed.
type EventIDBackfillProgress func(day time.Time, assigned, purged int64)

// BackfillEventIDs is step (b) of the BEC-202 events.id rollout. It assigns an
// id from events_id_seq to every live row that still has none, one UTC day at a
// time, each day in its own transaction (one statement = one transaction), so
// no single transaction holds the whole table and a crash loses at most one
// day. It is idempotent and resumable: only `id IS NULL` rows are touched.
//
// Rows already expired (expires_at <= now) are not given an id: the retention
// worker deletes them anyway, so they are deleted here instead of being
// rewritten. Without that, migration 036 (NOT NULL) could never succeed.
//
// It ends by verifying that no NULL id remains (error otherwise) and by
// running VACUUM (ANALYZE, PARALLEL 0) (parallel workers need shared memory, which a default 64 MB docker /dev/shm lacks), because the updates leave one dead tuple per row.
func (db *DB) BackfillEventIDs(ctx context.Context, progress EventIDBackfillProgress) error {
	var hasColumn bool
	err := db.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_attribute
		               WHERE attrelid = 'events'::regclass AND attname = 'id' AND NOT attisdropped)`).Scan(&hasColumn)
	if err != nil {
		return fmt.Errorf("failed to inspect events.id: %w", err)
	}
	if !hasColumn {
		return fmt.Errorf("events.id does not exist: apply migration 35 first (ostrakon-api migrate up --to 35)")
	}

	var first, last *time.Time
	if err := db.Pool.QueryRow(ctx, `SELECT min(time), max(time) FROM events`).Scan(&first, &last); err != nil {
		return fmt.Errorf("failed to read events time range: %w", err)
	}

	if first != nil && last != nil {
		day := first.UTC().Truncate(24 * time.Hour)
		for ; !day.After(*last); day = day.Add(24 * time.Hour) {
			next := day.Add(24 * time.Hour)

			purged, err := db.Pool.Exec(ctx, `
				DELETE FROM events
				WHERE time >= $1 AND time < $2 AND id IS NULL AND expires_at <= now()`, day, next)
			if err != nil {
				return fmt.Errorf("failed to purge expired events of %s: %w", day.Format(time.DateOnly), err)
			}
			assigned, err := db.Pool.Exec(ctx, `
				UPDATE events SET id = nextval('events_id_seq')
				WHERE time >= $1 AND time < $2 AND id IS NULL`, day, next)
			if err != nil {
				return fmt.Errorf("failed to backfill events of %s: %w", day.Format(time.DateOnly), err)
			}
			if progress != nil {
				progress(day, assigned.RowsAffected(), purged.RowsAffected())
			}
		}
	}

	var missing int64
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE id IS NULL`).Scan(&missing); err != nil {
		return fmt.Errorf("failed to verify backfill: %w", err)
	}
	if missing > 0 {
		return fmt.Errorf("backfill incomplete: %d row(s) still have a NULL id", missing)
	}

	if _, err := db.Pool.Exec(ctx, `VACUUM (ANALYZE, PARALLEL 0) events`); err != nil {
		return fmt.Errorf("failed to vacuum events: %w", err)
	}
	return nil
}
