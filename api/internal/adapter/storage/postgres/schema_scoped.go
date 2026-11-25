package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// scopedSchemaSQL samples the most recent events of each trigger (one index probe
// per trigger through LATERAL, so a chatty trigger cannot crowd out a quiet one)
// and merges their keys, with per key the number of sampled events holding it
// (present) and its distinct values, counted over the same sample in the same
// single query and capped to port.MaxScopedDistinct on the Go side. Distinct values
// come from a hash GROUP BY (key, value) then a count per key: COUNT(DISTINCT value)
// sorts every (key, value) pair and measured 10x slower on 100k sampled events.
// The type rule is the one of GetMetadataSchema: the smallest jsonb_typeof of the key (min over text, the order of the former
// DISTINCT ON), so a conflict keeps the smallest type.
// The window has no upper bound, like the per-trigger query.
const scopedSchemaSQL = `
	WITH sampled AS MATERIALIZED (
		SELECT s.metadata
		FROM unnest($1::uuid[]) AS t(id),
		LATERAL (
			SELECT metadata FROM events
			WHERE trigger_id = t.id AND time >= $2
			ORDER BY time DESC
			LIMIT %d
		) s
	),
	metadata_keys AS (
		SELECT key, MIN(type) AS type, SUM(n)::bigint AS present, COUNT(*) AS distinct_values
		FROM (
			SELECT key, value, COUNT(*) AS n, MIN(jsonb_typeof(value)) AS type
			FROM sampled, jsonb_each(metadata)
			GROUP BY key, value
		) kv
		GROUP BY key
	),
	sample_count AS (SELECT COUNT(*) AS total FROM sampled)
	SELECT mk.key, mk.type, mk.present, mk.distinct_values, sc.total
	FROM metadata_keys mk CROSS JOIN sample_count sc
	UNION ALL
	SELECT '', '', 0::bigint, 0::bigint, total FROM sample_count WHERE NOT EXISTS (SELECT 1 FROM metadata_keys)
	ORDER BY key`

// GetScopedMetadataSchema returns the merged metadata schema of the triggers in
// one query, whatever their number.
func (r *EventRepository) GetScopedMetadataSchema(ctx context.Context, query port.ScopedSchemaQuery) (*port.ScopedSchemaResult, error) {
	res := &port.ScopedSchemaResult{Fields: []port.MetadataField{}}
	if len(query.TriggerIDs) == 0 {
		return res, nil
	}
	since, err := time.Parse(time.RFC3339Nano, query.Since)
	if err != nil {
		return nil, fmt.Errorf("invalid since: %w", err)
	}
	return r.sampleSchema(ctx, query.TriggerIDs, since)
}

// GetMetadataSchemaWithStats returns the schema of one trigger as GetMetadataSchema
// does (same 1000 most recent events, no window, all-time total), with the
// present and distinct stats of GetScopedMetadataSchema: it runs the same SQL on
// that single trigger, not a second implementation.
func (r *EventRepository) GetMetadataSchemaWithStats(ctx context.Context, triggerID uuid.UUID) ([]port.MetadataField, int64, error) {
	// Events are never older than the epoch: the window of the scoped query is open.
	res, err := r.sampleSchema(ctx, []uuid.UUID{triggerID}, time.Unix(0, 0))
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, triggerID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count trigger events: %w", err)
	}
	return res.Fields, total, nil
}

// sampleSchema runs scopedSchemaSQL over the triggers and events since the given time.
func (r *EventRepository) sampleSchema(ctx context.Context, triggerIDs []uuid.UUID, since time.Time) (*port.ScopedSchemaResult, error) {
	res := &port.ScopedSchemaResult{Fields: []port.MetadataField{}}
	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(scopedSchemaSQL, port.SchemaSamplePerTrigger), triggerIDs, since)
	if err != nil {
		return nil, fmt.Errorf("failed to query scoped metadata schema: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var key, typ string
		var present, distinct int64
		if err := rows.Scan(&key, &typ, &present, &distinct, &res.SampledEvents); err != nil {
			return nil, fmt.Errorf("failed to scan scoped metadata field: %w", err)
		}
		if key != "" {
			res.Fields = append(res.Fields, port.MetadataField{
				Key: key, Type: typ, Present: present,
				Distinct:       min(distinct, port.MaxScopedDistinct),
				DistinctCapped: distinct > port.MaxScopedDistinct,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating scoped metadata fields: %w", err)
	}
	return res, nil
}
