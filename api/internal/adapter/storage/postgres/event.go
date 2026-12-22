package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

type EventRepository struct {
	db *DB
	// idsReady caches a successful CheckEventIDsReady: the schema only moves
	// forward while a binary runs, so a pass never needs to be repeated.
	idsReady atomic.Bool
	// rawBreakdown makes GetScopedBreakdown skip the hourly aggregate. Set by tests only
	// (export_test.go), to compare both paths.
	rawBreakdown bool
}

func NewEventRepository(db *DB) *EventRepository {
	return &EventRepository{db: db}
}

// BulkInsert efficiently inserts multiple events using COPY protocol
func (r *EventRepository) BulkInsert(ctx context.Context, events []*domain.Event) error {
	if len(events) == 0 {
		return nil
	}

	// Use CopyFrom for efficient bulk inserts
	rows := make([][]interface{}, len(events))
	for i, e := range events {
		rows[i] = []interface{}{
			e.Time,
			e.TriggerID,
			e.Metadata,
			e.ExpiresAt,
		}
	}

	_, err := r.db.Pool.CopyFrom(
		ctx,
		pgx.Identifier{"events"},
		[]string{"time", "trigger_id", "metadata", "expires_at"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("failed to bulk insert events: %w", err)
	}

	return nil
}

// GetStats returns aggregated statistics for a trigger
func (r *EventRepository) GetStats(ctx context.Context, query port.StatsQuery) (*port.StatsResult, error) {
	// Parse time range
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	// Parse interval for time_bucket
	interval, err := parseInterval(query.Interval)
	if err != nil {
		return nil, fmt.Errorf("invalid interval: %w", err)
	}

	// Build query with optional metadata filter. A sum reads only the events whose
	// value is a JSON number: the key is bound, never concatenated.
	selectCols := "COUNT(*) AS count"
	if query.SumKey != "" {
		selectCols = "COUNT(*) AS count, " + clampSum("SUM((metadata->>$5::text)::numeric)") + " AS value, " + clampSum("SUM(SUM((metadata->>$5::text)::numeric)) OVER ()") + " AS total_value"
	}
	baseQuery := `
		SELECT
			time_bucket($1, time) AS bucket,
			` + selectCols + `
		FROM events
		WHERE trigger_id = $2
		  AND time >= $3
		  AND time <= $4
	`

	args := []interface{}{interval, query.TriggerID, from, to}
	if query.SumKey != "" {
		baseQuery += " AND jsonb_typeof(metadata->$5::text) = 'number'"
		args = append(args, query.SumKey)
	}

	// Add metadata filter if present
	if len(query.Filter) > 0 {
		baseQuery += fmt.Sprintf(" AND metadata @> $%d", len(args)+1)
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		args = append(args, filterJSON)
	}

	// Add LIMIT to prevent unbounded memory consumption on large time ranges
	const maxBuckets = 10000
	baseQuery += fmt.Sprintf(`
		GROUP BY bucket
		ORDER BY bucket ASC
		LIMIT %d
	`, maxBuckets)

	rows, err := r.db.Pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query stats: %w", err)
	}
	defer rows.Close()

	// Pre-allocate slice to avoid repeated memory allocations
	// Use a reasonable initial capacity based on expected bucket count
	buckets := make([]port.StatsBucket, 0, 256)
	var total int64
	var totalValue float64 // read from SQL, so it is exact and bounded

	for rows.Next() {
		var bucket port.StatsBucket
		var bucketTime time.Time
		var count int64

		if query.SumKey != "" {
			var value float64
			if err := rows.Scan(&bucketTime, &count, &value, &totalValue); err != nil {
				return nil, fmt.Errorf("failed to scan stats row: %w", err)
			}
			bucket.Value = &value
		} else if err := rows.Scan(&bucketTime, &count); err != nil {
			return nil, fmt.Errorf("failed to scan stats row: %w", err)
		}

		bucket.Time = bucketTime.Format(time.RFC3339)
		bucket.Count = count
		total += count

		buckets = append(buckets, bucket)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating stats: %w", err)
	}

	result := &port.StatsResult{
		TriggerID: query.TriggerID,
		From:      from.Format(time.RFC3339),
		To:        to.Format(time.RFC3339),
		Total:     total,
		Buckets:   buckets,
	}
	if query.SumKey != "" {
		result.TotalValue = &totalValue
	}
	return result, nil
}

// GetEvents returns a keyset-paginated list of events for one or several
// triggers, ordered by (time, id). It refuses to run before the events.id
// migrations are complete (see CheckEventIDsReady).
func (r *EventRepository) GetEvents(ctx context.Context, query port.EventsQuery) (*port.EventsResult, error) {
	if err := r.ensureEventIDsReady(ctx); err != nil {
		return nil, err
	}

	// Parse time range
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	from, to = cursorWindow(from, to, query.Cursor, query.SortOrder == "asc")

	// Validate and apply limits
	limit := query.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	// Fetch one extra to detect hasMore
	fetchLimit := limit + 1

	sortOrder := "DESC"
	if query.SortOrder == "asc" {
		sortOrder = "ASC"
	}
	baseQuery, args, err := buildEventsPage(query, from, to, sortOrder, fetchLimit)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.Pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query events: %w", err)
	}
	defer rows.Close()

	events := make([]*domain.Event, 0, limit)
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(&e.ID, &e.Time, &e.TriggerID, &e.Metadata, &e.ExpiresAt); err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, &e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating events: %w", err)
	}

	// Determine if there are more results
	hasMore := len(events) > limit
	if hasMore {
		events = events[:limit] // Remove the extra event
	}

	// Calculate next cursor
	var nextCursor *domain.EventCursor
	if hasMore && len(events) > 0 {
		lastEvent := events[len(events)-1]
		nextCursor = &domain.EventCursor{Time: lastEvent.Time, ID: &lastEvent.ID}
	}

	return &port.EventsResult{
		TriggerID:  query.TriggerID,
		Events:     events,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// exportStatementTimeout caps one export query on the database side.
const exportStatementTimeout = 5 * time.Minute

// lateralMaxTriggers is the largest trigger set GetEvents serves with one index
// probe per trigger (LATERAL) and a merge. Measured on 1M events with a 30 day
// window (BEC202 bench, TestEventMultiTriggerBench): for 3 and 10 rare triggers
// the probes take 0.9 and 1.7 ms against 23 and 8 ms for `trigger_id = ANY`,
// but from 30 triggers up ANY wins (1.8 ms against 6 ms at 30, 1 ms against
// 33 ms at 500, 2 ms against 520 ms at 10000, where every probe returns up to
// LIMIT rows to merge). The threshold sits between the two measured points.
const lateralMaxTriggers = 16

// cursorWindow makes the cursor the start of the window: its time is the lower
// bound when ascending, the upper bound when descending. A relative bound
// ("now-1h") is recomputed on every page and would otherwise move past the
// cursor and drop events; the cursor already says where the previous page
// stopped.
func cursorWindow(from, to time.Time, cursor *domain.EventCursor, asc bool) (time.Time, time.Time) {
	if cursor == nil {
		return from, to
	}
	if asc {
		return cursor.Time, to
	}
	return from, cursor.Time
}

// eventTriggerIDs returns the triggers an events query covers, without
// duplicates (a repeated id would make the per-trigger probes return its rows
// twice).
func eventTriggerIDs(query port.EventsQuery) []uuid.UUID {
	if len(query.TriggerIDs) == 0 {
		return []uuid.UUID{query.TriggerID}
	}
	seen := make(map[uuid.UUID]struct{}, len(query.TriggerIDs))
	ids := make([]uuid.UUID, 0, len(query.TriggerIDs))
	for _, id := range query.TriggerIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

// buildEventsPage builds the page query of GetEvents: the select of
// buildEventsSelect, ordered by (time, id), at most fetchLimit rows. A small set
// of several triggers is read with one index probe per trigger, merged globally.
func buildEventsPage(query port.EventsQuery, from, to time.Time, dir string, fetchLimit int) (string, []interface{}, error) {
	ids := eventTriggerIDs(query)
	if len(ids) < 2 || len(ids) > lateralMaxTriggers {
		sql, args, err := buildEventsSelect(query, from, to, true)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("%s ORDER BY time %s, id %s LIMIT %d", sql, dir, dir, fetchLimit), args, nil
	}

	inner, args, err := buildEventsSelectFor(query, from, to, true, "trigger_id = t.tid", ids)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf(`SELECT e.id, e.time, e.trigger_id, e.metadata, e.expires_at
		FROM unnest($1::uuid[]) AS t(tid), LATERAL (%s ORDER BY time %s, id %s LIMIT %d) e
		ORDER BY e.time %s, e.id %s LIMIT %d`,
		inner, dir, dir, fetchLimit, dir, dir, fetchLimit), args, nil
}

// buildEventsSelect builds the events SELECT with the range, cursor and
// metadata filter conditions, without ORDER BY or LIMIT. Shared by GetEvents
// and ExportEvents so both apply the exact same filtering. withID adds the id
// column first in the select list (GetEvents only: export never reads id).
func buildEventsSelect(query port.EventsQuery, from, to time.Time, withID bool) (string, []interface{}, error) {
	triggerIDs := eventTriggerIDs(query)
	// One trigger keeps the scalar equality: the planner serves it from the
	// (trigger_id, time DESC, id DESC) index, whereas `= ANY(array)` is filtered
	// over the time index, which degrades on a sparse trigger of a busy table.
	triggerCond := "trigger_id = ANY($1)"
	var triggerArg interface{} = triggerIDs
	if len(triggerIDs) == 1 {
		triggerCond = "trigger_id = $1"
		triggerArg = triggerIDs[0]
	}
	return buildEventsSelectFor(query, from, to, withID, triggerCond, triggerArg)
}

// buildEventsSelectFor is buildEventsSelect with the trigger condition and its
// $1 argument chosen by the caller.
func buildEventsSelectFor(query port.EventsQuery, from, to time.Time, withID bool, triggerCond string, triggerArg interface{}) (string, []interface{}, error) {
	columns := "time, trigger_id, metadata, expires_at"
	if withID {
		columns = "id, " + columns
	}
	baseQuery := fmt.Sprintf(`
		SELECT %s
		FROM events
		WHERE %s
		  AND time >= $2
		  AND time <= $3
	`, columns, triggerCond)
	args := []interface{}{triggerArg, from, to}
	argIndex := 4

	// Add cursor condition. With an id the position is the (time, id) pair; the
	// explicit time bound lets the planner exclude chunks, which the row
	// comparison alone does not. Without an id (legacy time-only cursor) the
	// old strict time comparison applies.
	if c := query.Cursor; c != nil {
		asc := query.SortOrder == "asc"
		switch {
		case c.ID == nil && asc:
			baseQuery += fmt.Sprintf(" AND time > $%d", argIndex)
			args = append(args, c.Time)
			argIndex++
		case c.ID == nil:
			baseQuery += fmt.Sprintf(" AND time < $%d", argIndex)
			args = append(args, c.Time)
			argIndex++
		case asc:
			baseQuery += fmt.Sprintf(" AND time >= $%d AND (time, id) > ($%d, $%d)", argIndex, argIndex, argIndex+1)
			args = append(args, c.Time, *c.ID)
			argIndex += 2
		default:
			baseQuery += fmt.Sprintf(" AND time <= $%d AND (time, id) < ($%d, $%d)", argIndex, argIndex, argIndex+1)
			args = append(args, c.Time, *c.ID)
			argIndex += 2
		}
	}

	// Add metadata filter
	if len(query.Filter) > 0 {
		baseQuery += fmt.Sprintf(" AND metadata @> $%d", argIndex)
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return "", nil, fmt.Errorf("invalid filter: %w", err)
		}
		args = append(args, filterJSON)
		argIndex++
	}

	// Per-trigger lower bound, on the rows themselves so that neither from nor a
	// cursor can reach behind it.
	if len(query.BoundedTriggerIDs) > 0 {
		baseQuery += boundedCond(argIndex, argIndex+1)
		args = append(args, query.BoundedSince, query.BoundedTriggerIDs)
	}

	return baseQuery, args, nil
}

// boundedCond leaves out the events of some triggers older than a time: since and
// ids are the numbers of the parameters holding that time and those triggers.
func boundedCond(since, ids int) string {
	return fmt.Sprintf(" AND (time >= $%d OR trigger_id <> ALL($%d))", since, ids)
}

// ExportEvents streams every event matching the query in ascending time order,
// calling fn for each row. Rows are read from the connection as they arrive, so
// memory stays flat whatever the volume. Limit and Cursor are ignored.
func (r *EventRepository) ExportEvents(ctx context.Context, query port.EventsQuery, fn func(*domain.Event) error) error {
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return fmt.Errorf("invalid time range: %w", err)
	}

	query.Cursor = nil
	query.SortOrder = "asc"
	sql, args, err := buildEventsSelect(query, from, to, false)
	if err != nil {
		return err
	}

	// cancel is called before rows.Close on every failure: pgx's Close would
	// otherwise drain the rest of the result instead of aborting the query.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// A read-only transaction lets SET LOCAL bound the statement server-side,
	// including a client that stops reading.
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("failed to begin export transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", exportStatementTimeout.Milliseconds())); err != nil {
		return fmt.Errorf("failed to set export timeout: %w", err)
	}

	rows, err := tx.Query(ctx, sql+" ORDER BY time ASC", args...)
	if err != nil {
		return fmt.Errorf("failed to query events: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		// pgx serves rows already buffered on the connection without looking at
		// the context, so a cancel can go unseen until the buffer runs dry (or
		// forever on a short result). Check it between rows.
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("export cancelled: %w", err)
		}
		var e domain.Event
		if err := rows.Scan(&e.Time, &e.TriggerID, &e.Metadata, &e.ExpiresAt); err != nil {
			cancel()
			return fmt.Errorf("failed to scan event: %w", err)
		}
		if err := fn(&e); err != nil {
			cancel()
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("error iterating events: %w", err)
	}
	return nil
}

// DeleteExpired removes events past their expiration time using batched deletion
// to avoid long-running locks on high-throughput systems.
func (r *EventRepository) DeleteExpired(ctx context.Context) (int64, error) {
	const batchSize = 10000
	const batchPause = 100 * time.Millisecond

	var totalDeleted int64
	// A deleted event still counted by the hourly aggregate would outlive its deletion
	// until the next policy run: re-materialise the window, also after a partial run.
	defer func() {
		if totalDeleted == 0 {
			return
		}
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if err := refreshEventsHourly(refreshCtx, r.db.Pool); err != nil {
			slog.Warn("events_hourly not refreshed after expiry purge", "error", err)
		}
	}()

	for {
		// Rows are matched on (trigger_id, time), never on ctid: on a hypertable a
		// ctid is only unique within one chunk, so a ctid delete also removes live
		// rows of other chunks sharing the same ctid. The expires_at guard keeps a
		// live row that shares its (trigger_id, time) with an expired one.
		query := `
			WITH batch AS (
				SELECT trigger_id, time FROM events WHERE expires_at < NOW() LIMIT $1
			)
			DELETE FROM events e
			USING batch b
			WHERE e.trigger_id = b.trigger_id AND e.time = b.time AND e.expires_at < NOW()
		`

		result, err := r.db.Pool.Exec(ctx, query, batchSize)
		if err != nil {
			if totalDeleted > 0 {
				return totalDeleted, fmt.Errorf("deleted %d events before error: %w", totalDeleted, err)
			}
			return 0, fmt.Errorf("failed to delete expired events: %w", err)
		}

		deleted := result.RowsAffected()
		totalDeleted += deleted

		if deleted < batchSize {
			break
		}

		// Pause between batches to reduce lock contention
		select {
		case <-time.After(batchPause):
		case <-ctx.Done():
			return totalDeleted, ctx.Err()
		}
	}

	return totalDeleted, nil
}

// CountByTriggerID returns the total event count for a trigger
func (r *EventRepository) CountByTriggerID(ctx context.Context, triggerID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM events WHERE trigger_id = $1`

	var count int64
	err := r.db.Pool.QueryRow(ctx, query, triggerID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count events: %w", err)
	}

	return count, nil
}

// CountByTriggerIDs returns total event counts for multiple triggers
func (r *EventRepository) CountByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	if len(triggerIDs) == 0 {
		return make(map[uuid.UUID]int64), nil
	}

	query := `SELECT trigger_id, COUNT(*) FROM events WHERE trigger_id = ANY($1) GROUP BY trigger_id`

	rows, err := r.db.Pool.Query(ctx, query, triggerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to count events by trigger IDs: %w", err)
	}
	defer rows.Close()

	counts := make(map[uuid.UUID]int64, len(triggerIDs))
	for rows.Next() {
		var triggerID uuid.UUID
		var count int64
		if err := rows.Scan(&triggerID, &count); err != nil {
			return nil, fmt.Errorf("failed to scan event count: %w", err)
		}
		counts[triggerID] = count
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating event counts: %w", err)
	}

	return counts, nil
}

// CountByAccountIDInPeriod counts events for all triggers owned by an account within a time period.
// Only account-owned triggers count (owner_type='account', owner_id=accountID), like CountByAccountID.
func (r *EventRepository) CountByAccountIDInPeriod(ctx context.Context, accountID uuid.UUID, from, to time.Time) (int64, error) {
	query := `
		SELECT COUNT(e.*)
		FROM events e
		INNER JOIN triggers t ON e.trigger_id = t.id
		WHERE t.owner_type = 'account' AND t.owner_id = $1
		  AND e.time >= $2
		  AND e.time <= $3
	`

	var count int64
	err := r.db.Pool.QueryRow(ctx, query, accountID, from, to).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count events by account: %w", err)
	}

	return count, nil
}

// parseInterval converts interval string to PostgreSQL interval
func parseInterval(s string) (string, error) {
	return port.ParseStatsInterval(s)
}

// encodeFilter converts a filter map to JSONB safely using json.Marshal
func encodeFilter(filter map[string]interface{}) ([]byte, error) {
	if len(filter) == 0 {
		return []byte("{}"), nil
	}

	// Use json.Marshal for safe encoding - prevents injection attacks
	return json.Marshal(filter)
}

// GetMetadataSchema returns discovered metadata fields and their inferred types for a trigger's events.
// Samples only the 1000 most recent events to avoid expensive jsonb_each expansion across the entire table.
func (r *EventRepository) GetMetadataSchema(ctx context.Context, triggerID uuid.UUID) ([]port.MetadataField, int64, error) {
	// Query to extract distinct keys and their types from JSONB metadata.
	// We sample the 1000 most recent events rather than scanning all events,
	// because jsonb_each on every row is extremely expensive for large triggers.
	query := `
		WITH sampled_events AS (
			SELECT metadata FROM events
			WHERE trigger_id = $1
			ORDER BY time DESC
			LIMIT 1000
		),
		metadata_keys AS (
			SELECT DISTINCT ON (key)
				key,
				jsonb_typeof(value) as type
			FROM sampled_events, jsonb_each(metadata)
			ORDER BY key, jsonb_typeof(value)
		),
		event_count AS (
			SELECT COUNT(*) as total FROM events WHERE trigger_id = $1
		)
		SELECT
			COALESCE(mk.key, '') as key,
			COALESCE(mk.type, '') as type,
			ec.total
		FROM metadata_keys mk
		CROSS JOIN event_count ec
		UNION ALL
		SELECT '', '', total FROM event_count ec WHERE NOT EXISTS (SELECT 1 FROM metadata_keys)
	`

	rows, err := r.db.Pool.Query(ctx, query, triggerID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query metadata schema: %w", err)
	}
	defer rows.Close()

	var fields []port.MetadataField
	var total int64

	for rows.Next() {
		var key, typ string
		if err := rows.Scan(&key, &typ, &total); err != nil {
			return nil, 0, fmt.Errorf("failed to scan metadata field: %w", err)
		}
		if key != "" {
			fields = append(fields, port.MetadataField{Key: key, Type: typ})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating metadata fields: %w", err)
	}

	return fields, total, nil
}

// GetGeoStats returns event counts grouped by country and by city for one or more
// triggers. Only events carrying server-injected _geo_* metadata are counted.
func (r *EventRepository) GetGeoStats(ctx context.Context, query port.GeoQuery) (*port.GeoStatsResult, error) {
	if len(query.TriggerIDs) == 0 {
		return &port.GeoStatsResult{Countries: map[string]int64{}, Cities: []port.GeoCityCount{}}, nil
	}

	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	// Geo aggregation scans JSONB keys across the whole range; bound the
	// lookback so an unbounded `from` (e.g. 1970) cannot force a full-table scan.
	const maxGeoLookback = 30 * 24 * time.Hour
	if to.Sub(from) > maxGeoLookback {
		from = to.Add(-maxGeoLookback)
	}

	// Cap the number of distinct buckets so a pathological trigger cannot make
	// the response unbounded.
	const maxBuckets = 1000

	filterClause := ""
	args := []interface{}{query.TriggerIDs, from, to}
	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		filterClause = " AND metadata @> $4"
		args = append(args, filterJSON)
	}

	countriesQuery := `
		SELECT metadata->>'_geo_country' AS country, COUNT(*) AS count
		FROM events
		WHERE trigger_id = ANY($1)
		  AND time >= $2
		  AND time <= $3
		  AND metadata ? '_geo_country'
	` + filterClause + fmt.Sprintf(`
		GROUP BY country
		ORDER BY count DESC
		LIMIT %d
	`, maxBuckets)

	countryRows, err := r.db.Pool.Query(ctx, countriesQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query geo countries: %w", err)
	}
	defer countryRows.Close()

	countries := make(map[string]int64)
	for countryRows.Next() {
		var country string
		var count int64
		if err := countryRows.Scan(&country, &count); err != nil {
			return nil, fmt.Errorf("failed to scan geo country row: %w", err)
		}
		countries[country] = count
	}
	if err := countryRows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating geo countries: %w", err)
	}
	// Release the connection before running the cities query.
	countryRows.Close()

	// jsonb_typeof guards the cast: a malformed _geo_lat (non-number) would
	// otherwise abort the whole query. The numeric bounds reject out-of-range
	// values before they reach float8 (which would error or yield Infinity).
	// Grouping by city name (not coordinates) keeps one bubble per city even
	// when its recorded coordinates vary slightly between events.
	citiesQuery := `
		SELECT metadata->>'_geo_city' AS name,
		       AVG((metadata->>'_geo_lat')::float8) AS lat,
		       AVG((metadata->>'_geo_lon')::float8) AS lon,
		       COUNT(*) AS count
		FROM events
		WHERE trigger_id = ANY($1)
		  AND time >= $2
		  AND time <= $3
		  AND metadata ? '_geo_city'
		  AND jsonb_typeof(metadata->'_geo_lat') = 'number'
		  AND jsonb_typeof(metadata->'_geo_lon') = 'number'
		  AND (metadata->>'_geo_lat')::numeric BETWEEN -90 AND 90
		  AND (metadata->>'_geo_lon')::numeric BETWEEN -180 AND 180
	` + filterClause + fmt.Sprintf(`
		GROUP BY name
		ORDER BY count DESC
		LIMIT %d
	`, maxBuckets)

	cityRows, err := r.db.Pool.Query(ctx, citiesQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query geo cities: %w", err)
	}
	defer cityRows.Close()

	cities := make([]port.GeoCityCount, 0, 64)
	for cityRows.Next() {
		var city port.GeoCityCount
		if err := cityRows.Scan(&city.Name, &city.Lat, &city.Lon, &city.Count); err != nil {
			return nil, fmt.Errorf("failed to scan geo city row: %w", err)
		}
		cities = append(cities, city)
	}
	if err := cityRows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating geo cities: %w", err)
	}

	return &port.GeoStatsResult{
		Countries: countries,
		Cities:    cities,
	}, nil
}

// GetStatsByTriggerIDs returns aggregated stats across multiple triggers in a single query
func (r *EventRepository) GetStatsByTriggerIDs(ctx context.Context, query port.GroupStatsQuery) (*port.GroupStatsResult, error) {
	if len(query.TriggerIDs) == 0 {
		return &port.GroupStatsResult{Buckets: []port.StatsBucket{}}, nil
	}

	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	interval, err := parseInterval(query.Interval)
	if err != nil {
		return nil, fmt.Errorf("invalid interval: %w", err)
	}

	baseQuery := `
		SELECT
			time_bucket($1, time) AS bucket,
			COUNT(*) AS count
		FROM events
		WHERE trigger_id = ANY($2) AND time >= $3 AND time <= $4
	`

	args := []interface{}{interval, query.TriggerIDs, from, to}

	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		baseQuery += " AND metadata @> $5"
		args = append(args, filterJSON)
	}

	baseQuery += " GROUP BY bucket ORDER BY bucket ASC LIMIT 10000"

	rows, err := r.db.Pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query group stats: %w", err)
	}
	defer rows.Close()

	buckets := make([]port.StatsBucket, 0, 256)
	var total int64

	for rows.Next() {
		var bucketTime time.Time
		var count int64
		if err := rows.Scan(&bucketTime, &count); err != nil {
			return nil, fmt.Errorf("failed to scan stats row: %w", err)
		}
		buckets = append(buckets, port.StatsBucket{
			Time:  bucketTime.Format(time.RFC3339),
			Count: count,
		})
		total += count
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating group stats: %w", err)
	}

	return &port.GroupStatsResult{
		From:    from.Format(time.RFC3339),
		To:      to.Format(time.RFC3339),
		Total:   total,
		Buckets: buckets,
	}, nil
}
