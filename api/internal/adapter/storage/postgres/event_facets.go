package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hoka/becounted/internal/core/port"
)

const (
	// maxFacetLookback bounds the scanned range like GetGeoStats: an unbounded
	// `from` cannot force a full-table scan.
	maxFacetLookback = 30 * 24 * time.Hour
	// facetTimeout caps the two aggregation queries of one field.
	facetTimeout = 10 * time.Second
	// defaultFacetLimit and maxFacetLimit bound the number of top values.
	defaultFacetLimit = 5
	maxFacetLimit     = 50
)

// GetMetadataFacets returns the top values, coverage and numeric range of one
// metadata key over all the events of a trigger within the range and filter.
func (r *EventRepository) GetMetadataFacets(ctx context.Context, query port.FacetQuery) (*port.FacetResult, error) {
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}
	if to.Sub(from) > maxFacetLookback {
		from = to.Add(-maxFacetLookback)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = defaultFacetLimit
	}
	if limit > maxFacetLimit {
		limit = maxFacetLimit
	}

	filterClause := ""
	args := []interface{}{query.TriggerID, from, to, query.Field}
	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		filterClause = " AND metadata @> $5"
		args = append(args, filterJSON)
	}

	ctx, cancel := context.WithTimeout(ctx, facetTimeout)
	defer cancel()

	// The FILTER clause runs before the aggregate argument, so the numeric cast
	// only sees rows whose value is a JSON number: a string under the same key
	// cannot abort the query.
	summaryQuery := `
		SELECT COUNT(*) AS total,
		       COUNT(*) FILTER (WHERE metadata ? $4) AS present,
		       MIN((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number') AS min,
		       MAX((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number') AS max
		FROM events
		WHERE trigger_id = $1
		  AND time >= $2
		  AND time <= $3
	` + filterClause

	res := &port.FacetResult{From: from, To: to, Top: []port.FacetValue{}}
	if err := r.db.Pool.QueryRow(ctx, summaryQuery, args...).Scan(&res.TotalEvents, &res.Present, &res.Min, &res.Max); err != nil {
		return nil, fmt.Errorf("failed to query facet summary: %w", err)
	}

	// Only scalar values are returned: they are the ones a client can send back
	// as an exact `metadata @> {key: value}` filter. Grouping on the jsonb value
	// keeps "1" (number) and "\"1\"" (string) apart.
	topQuery := `
		SELECT metadata->$4 AS value, COUNT(*) AS count
		FROM events
		WHERE trigger_id = $1
		  AND time >= $2
		  AND time <= $3
		  AND jsonb_typeof(metadata->$4) IN ('string', 'number', 'boolean')
	` + filterClause + fmt.Sprintf(`
		GROUP BY value
		ORDER BY count DESC, value ASC
		LIMIT %d
	`, limit)

	rows, err := r.db.Pool.Query(ctx, topQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query facet values: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var v port.FacetValue
		var raw []byte
		if err := rows.Scan(&raw, &v.Count); err != nil {
			return nil, fmt.Errorf("failed to scan facet value: %w", err)
		}
		v.Value = json.RawMessage(raw)
		res.Top = append(res.Top, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating facet values: %w", err)
	}

	return res, nil
}
