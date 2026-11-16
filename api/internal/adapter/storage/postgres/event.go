package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

type EventRepository struct {
	db *DB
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

	// Build query with optional metadata filter
	baseQuery := `
		SELECT
			time_bucket($1, time) AS bucket,
			COUNT(*) AS count
		FROM events
		WHERE trigger_id = $2
		  AND time >= $3
		  AND time <= $4
	`

	args := []interface{}{interval, query.TriggerID, from, to}

	// Add metadata filter if present
	if len(query.Filter) > 0 {
		baseQuery += " AND metadata @> $5"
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

	for rows.Next() {
		var bucket port.StatsBucket
		var bucketTime time.Time
		var count int64

		if err := rows.Scan(&bucketTime, &count); err != nil {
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

	return &port.StatsResult{
		TriggerID: query.TriggerID,
		From:      from.Format(time.RFC3339),
		To:        to.Format(time.RFC3339),
		Total:     total,
		Buckets:   buckets,
	}, nil
}

// GetEvents returns a paginated list of events for a trigger
func (r *EventRepository) GetEvents(ctx context.Context, query port.EventsQuery) (*port.EventsResult, error) {
	// Parse time range
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	// Validate and apply limits
	limit := query.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	// Fetch one extra to detect hasMore
	fetchLimit := limit + 1

	baseQuery, args, err := buildEventsSelect(query, from, to)
	if err != nil {
		return nil, err
	}

	// Add sorting and limit
	sortOrder := "DESC"
	if query.SortOrder == "asc" {
		sortOrder = "ASC"
	}
	baseQuery += fmt.Sprintf(" ORDER BY time %s LIMIT %d", sortOrder, fetchLimit)

	rows, err := r.db.Pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query events: %w", err)
	}
	defer rows.Close()

	events := make([]*domain.Event, 0, limit)
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(&e.Time, &e.TriggerID, &e.Metadata, &e.ExpiresAt); err != nil {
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
	var nextCursor *time.Time
	if hasMore && len(events) > 0 {
		lastEvent := events[len(events)-1]
		nextCursor = &lastEvent.Time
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

// buildEventsSelect builds the events SELECT with the range, cursor and
// metadata filter conditions, without ORDER BY or LIMIT. Shared by GetEvents
// and ExportEvents so both apply the exact same filtering.
func buildEventsSelect(query port.EventsQuery, from, to time.Time) (string, []interface{}, error) {
	baseQuery := `
		SELECT time, trigger_id, metadata, expires_at
		FROM events
		WHERE trigger_id = $1
		  AND time >= $2
		  AND time <= $3
	`
	args := []interface{}{query.TriggerID, from, to}
	argIndex := 4

	// Add cursor condition
	if query.Cursor != nil {
		if query.SortOrder == "asc" {
			baseQuery += fmt.Sprintf(" AND time > $%d", argIndex)
		} else {
			baseQuery += fmt.Sprintf(" AND time < $%d", argIndex)
		}
		args = append(args, *query.Cursor)
		argIndex++
	}

	// Add metadata filter
	if len(query.Filter) > 0 {
		baseQuery += fmt.Sprintf(" AND metadata @> $%d", argIndex)
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return "", nil, fmt.Errorf("invalid filter: %w", err)
		}
		args = append(args, filterJSON)
	}

	return baseQuery, args, nil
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
	sql, args, err := buildEventsSelect(query, from, to)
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
// Matches both account-owned triggers (owner_type='account', owner_id=accountID)
// and legacy triggers using the deprecated account_id column.
func (r *EventRepository) CountByAccountIDInPeriod(ctx context.Context, accountID uuid.UUID, from, to time.Time) (int64, error) {
	query := `
		SELECT COUNT(e.*)
		FROM events e
		INNER JOIN triggers t ON e.trigger_id = t.id
		WHERE ((t.owner_type = 'account' AND t.owner_id = $1)
		   OR (t.owner_type = '' AND t.account_id = $1))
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
	if s == "" {
		return "1 hour", nil
	}

	// Map common intervals
	intervals := map[string]string{
		"1m":  "1 minute",
		"5m":  "5 minutes",
		"15m": "15 minutes",
		"30m": "30 minutes",
		"1h":  "1 hour",
		"6h":  "6 hours",
		"12h": "12 hours",
		"1d":  "1 day",
		"7d":  "7 days",
		"30d": "30 days",
	}

	if interval, ok := intervals[s]; ok {
		return interval, nil
	}

	return "", fmt.Errorf("invalid interval: %s", s)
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
