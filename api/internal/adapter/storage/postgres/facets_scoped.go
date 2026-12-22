package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// GetScopedMetadataFacets is GetMetadataFacets over `trigger_id = ANY(...)`: the
// same two aggregations, run once over the whole scope. Values are grouped across
// every trigger before the top N is cut, so counts are exact (a merge of
// per-trigger top values would miss a value that is never first in a trigger).
func (r *EventRepository) GetScopedMetadataFacets(ctx context.Context, query port.ScopedFacetQuery) (*port.FacetResult, error) {
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}
	if to.Sub(from) > maxFacetLookback {
		from = to.Add(-maxFacetLookback)
	}
	res := &port.FacetResult{From: from, To: to, Top: []port.FacetValue{}}
	if len(query.TriggerIDs) == 0 {
		return res, nil
	}

	filterClause := ""
	args := []interface{}{query.TriggerIDs, from, to, query.Field}
	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		filterClause = " AND metadata @> $5"
		args = append(args, filterJSON)
	}
	// filterClause is part of both statements, so is the per-trigger bound.
	if len(query.BoundedTriggerIDs) > 0 {
		filterClause += boundedCond(len(args)+1, len(args)+2)
		args = append(args, query.BoundedSince, query.BoundedTriggerIDs)
	}

	ctx, cancel := context.WithTimeout(ctx, facetTimeout)
	defer cancel()

	// Same FILTER ordering as the per-trigger summary: the numeric cast only sees
	// JSON numbers.
	summaryQuery := `
		SELECT COUNT(*) AS total,
		       COUNT(*) FILTER (WHERE metadata ? $4) AS present,
		       MIN((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number') AS min,
		       MAX((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number') AS max
		FROM events
		WHERE trigger_id = ANY($1)
		  AND time >= $2
		  AND time <= $3
	` + filterClause
	if err := r.db.Pool.QueryRow(ctx, summaryQuery, args...).Scan(&res.TotalEvents, &res.Present, &res.Min, &res.Max); err != nil {
		return nil, fmt.Errorf("failed to query scoped facet summary: %w", err)
	}

	if query.Limit <= 0 {
		return res, nil
	}

	topQuery := `
		SELECT metadata->$4 AS value, COUNT(*) AS count
		FROM events
		WHERE trigger_id = ANY($1)
		  AND time >= $2
		  AND time <= $3
		  AND jsonb_typeof(metadata->$4) IN ('string', 'number', 'boolean')
	` + filterClause + fmt.Sprintf(`
		GROUP BY value
		ORDER BY count DESC, value ASC
		LIMIT %d
	`, query.Limit)

	rows, err := r.db.Pool.Query(ctx, topQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query scoped facet values: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var v port.FacetValue
		var raw []byte
		if err := rows.Scan(&raw, &v.Count); err != nil {
			return nil, fmt.Errorf("failed to scan scoped facet value: %w", err)
		}
		v.Value = json.RawMessage(raw)
		res.Top = append(res.Top, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating scoped facet values: %w", err)
	}
	return res, nil
}
