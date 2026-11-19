package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// scopedSchemaSQL samples the most recent events of each trigger (one index probe
// per trigger through LATERAL, so a chatty trigger cannot crowd out a quiet one)
// and merges their keys. The type rule is the one of GetMetadataSchema:
// DISTINCT ON (key) ordered by jsonb_typeof, so a conflict keeps the smallest type.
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
		SELECT DISTINCT ON (key) key, jsonb_typeof(value) AS type
		FROM sampled, jsonb_each(metadata)
		ORDER BY key, jsonb_typeof(value)
	),
	sample_count AS (SELECT COUNT(*) AS total FROM sampled)
	SELECT mk.key, mk.type, sc.total
	FROM metadata_keys mk CROSS JOIN sample_count sc
	UNION ALL
	SELECT '', '', total FROM sample_count WHERE NOT EXISTS (SELECT 1 FROM metadata_keys)`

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

	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(scopedSchemaSQL, port.SchemaSamplePerTrigger), query.TriggerIDs, since)
	if err != nil {
		return nil, fmt.Errorf("failed to query scoped metadata schema: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var key, typ string
		if err := rows.Scan(&key, &typ, &res.SampledEvents); err != nil {
			return nil, fmt.Errorf("failed to scan scoped metadata field: %w", err)
		}
		if key != "" {
			res.Fields = append(res.Fields, port.MetadataField{Key: key, Type: typ})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating scoped metadata fields: %w", err)
	}
	return res, nil
}
