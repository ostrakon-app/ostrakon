package postgres

import (
	"context"
	"fmt"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// clampSum bounds a numeric sum to +-maxSumValue before it becomes a float8: a sum
// past the float8 range would fail the statement ("out of range") or reach Infinity,
// which JSON cannot carry. A sum beyond the bound reads as the bound.
func clampSum(expr string) string {
	return "LEAST(GREATEST(" + expr + ", -1e308::numeric), 1e308::numeric)::float8"
}

// breakdownBuiltinLimit never cuts a builtin axis (24 hours, 7 weekdays).
const breakdownBuiltinLimit = 1000

// GetScopedBreakdown counts the events of the scope per value of one axis, or per
// pair of axes, in one statement over `trigger_id = ANY(...)`. Values are grouped
// across every trigger before the limit is cut, so counts are exact. Only scalar
// metadata values count (a value that is an object, an array, null or "" has no
// bucket), and an event lacking a value is left out of that axis. With SumKey the
// figure of a value is the sum of that metadata key over its events, read on raw
// events only: an event whose key is missing or not a JSON number is left out.
func (r *EventRepository) GetScopedBreakdown(ctx context.Context, query port.ScopedBreakdownQuery) (*port.ScopedBreakdownResult, error) {
	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}
	if to.Sub(from) > maxFacetLookback {
		from = to.Add(-maxFacetLookback)
	}
	res := &port.ScopedBreakdownResult{Buckets: []port.BreakdownBucket{}, Pairs: []port.BreakdownPair{}}
	if len(query.TriggerIDs) == 0 {
		return res, nil
	}

	args := []interface{}{query.TriggerIDs, from, to}
	arg := func(v interface{}) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	filterClause := ""
	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		filterClause = " AND metadata @> " + arg(filterJSON)
	}
	bounded := len(query.BoundedTriggerIDs) > 0
	if bounded {
		filterClause += boundedCond(len(args)+1, len(args)+2)
		args = append(args, query.BoundedSince, query.BoundedTriggerIDs)
	}
	// The zone is bound only when an axis reads the time: an unused parameter
	// fails type inference.
	tz := ""
	zone := func() string {
		if tz == "" {
			tz = arg(query.Timezone)
		}
		return tz
	}

	// Hour and weekday requests without filter read the hourly aggregate for
	// the whole hours of the window and raw events for its two ragged edges. A
	// per-trigger bound falls inside an hour, so it reads raw events only.
	aggFrom, aggTo, useAgg := aggregateRange(query, from, to)
	useAgg = useAgg && !r.rawBreakdown && query.SumKey == "" && !bounded
	timeCol := "time"
	if useAgg {
		timeCol = "t"
	}
	// source is what the axes read, with its row weight; raw events weigh 1 each.
	source := `
				FROM events
				WHERE trigger_id = ANY($1)
				  AND time >= $2
				  AND time <= $3` + filterClause
	count := "count(*)"
	// val is the SQL value summed per event, empty for a count.
	val := ""
	if query.SumKey != "" {
		key := arg(query.SumKey) + "::text"
		source += " AND jsonb_typeof(metadata->" + key + ") = 'number'"
		val = "(metadata->>" + key + ")::numeric"
	}
	if useAgg {
		a, b := arg(aggFrom), arg(aggTo)
		source = `
				FROM (
					SELECT bucket AS t, n FROM events_hourly
					WHERE trigger_id = ANY($1) AND bucket >= ` + a + ` AND bucket < ` + b + `
					UNION ALL
					SELECT time, 1 FROM events
					WHERE trigger_id = ANY($1) AND time >= $2 AND time < ` + a + `
					UNION ALL
					SELECT time, 1 FROM events
					WHERE trigger_id = ANY($1) AND time >= ` + b + ` AND time <= $3
				) s`
		count = "sum(n)"
	}

	// axisExpr is the SQL value of one axis as text, NULL when the event has none.
	axisExpr := func(axis string) string {
		switch axis {
		case port.BreakdownHour:
			return "EXTRACT(HOUR FROM " + timeCol + " AT TIME ZONE " + zone() + "::text)::int::text"
		case port.BreakdownWeekday:
			return "EXTRACT(ISODOW FROM " + timeCol + " AT TIME ZONE " + zone() + "::text)::int::text"
		}
		key := arg(axis) + "::text"
		return "CASE WHEN jsonb_typeof(metadata->" + key + ") IN ('string', 'number', 'boolean') AND metadata->>" + key + " <> '' THEN metadata->>" + key + " END"
	}
	// axisOrder ranks the values of an axis: natural order for the builtin ones,
	// most frequent first otherwise; count is the SQL count expression.
	axisOrder := func(axis, value, count string) string {
		if axis == port.BreakdownHour || axis == port.BreakdownWeekday {
			return value + "::int"
		}
		return count + " DESC, " + value
	}
	// pairOrder gives the pairs a stable order: the same figures must come back in the
	// same order whatever the plan (hash or sort grouping, aggregate or raw source).
	pairOrder := func(axis, value string) string {
		if axis == port.BreakdownHour || axis == port.BreakdownWeekday {
			return value + "::int"
		}
		return value
	}
	axisLimit := func(axis string) string {
		if axis == port.BreakdownHour || axis == port.BreakdownWeekday {
			return fmt.Sprintf("%d", breakdownBuiltinLimit)
		}
		return fmt.Sprintf("%d", query.Limit)
	}

	ctx, cancel := context.WithTimeout(ctx, facetTimeout)
	defer cancel()

	if query.Cross == "" {
		dim := axisExpr(query.Dimension)
		weight := ""
		sumCols, rank := "", count
		if useAgg {
			weight = ", n"
		}
		if val != "" {
			weight = ", " + val + " AS v"
			sumCols = ", " + clampSum("sum(v)") + " AS value, " + clampSum("sum(sum(v)) OVER ()") + " AS total_value"
			rank = "sum(v)"
		}
		q := `
			SELECT d, ` + count + `::bigint AS n, (sum(` + count + `) OVER ())::bigint AS total` + sumCols + `
			FROM (
				SELECT ` + dim + ` AS d` + weight + source + `
			) b
			WHERE d IS NOT NULL
			GROUP BY d
			ORDER BY ` + axisOrder(query.Dimension, "d", rank) + `
			LIMIT ` + axisLimit(query.Dimension)
		rows, err := r.db.Pool.Query(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("failed to query scoped breakdown: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var b port.BreakdownBucket
			if val != "" {
				var value, totalValue float64
				if err := rows.Scan(&b.Key, &b.Count, &res.Total, &value, &totalValue); err != nil {
					return nil, fmt.Errorf("failed to scan scoped breakdown: %w", err)
				}
				b.Value, res.TotalValue = &value, &totalValue
			} else if err := rows.Scan(&b.Key, &b.Count, &res.Total); err != nil {
				return nil, fmt.Errorf("failed to scan scoped breakdown: %w", err)
			}
			res.Buckets = append(res.Buckets, b)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("error iterating scoped breakdown: %w", err)
		}
		if val != "" && res.TotalValue == nil {
			zero := 0.0
			res.TotalValue = &zero
		}
		return res, nil
	}

	// Pairs: group once, keep the top values of each axis, and gather the cross
	// values beyond the top into a NULL cross_key so that the sums stay exact.
	dim, cross := axisExpr(query.Dimension), axisExpr(query.Cross)
	pairSum, pairCols, outCols, pairRank := "", "", "", "sum(n)"
	if val != "" {
		pairSum = ", sum(" + val + ") AS v"
		pairCols = ", v"
		outCols = ", value"
		pairRank = "sum(v)"
	}
	keptSum := ""
	if val != "" {
		keptSum = ", " + clampSum("sum(v)") + " AS value"
	}
	q := `
		WITH pairs AS (
			SELECT ` + dim + ` AS d, ` + cross + ` AS c, ` + count + ` AS n` + pairSum + source + `
			GROUP BY 1, 2
		), full_pairs AS (
			SELECT d, c, n` + pairCols + ` FROM pairs WHERE d IS NOT NULL AND c IS NOT NULL
		), top_d AS (
			SELECT d FROM full_pairs GROUP BY d
			ORDER BY ` + axisOrder(query.Dimension, "d", pairRank) + `
			LIMIT ` + axisLimit(query.Dimension) + `
		), top_c AS (
			SELECT c FROM full_pairs GROUP BY c
			ORDER BY ` + axisOrder(query.Cross, "c", pairRank) + `
			LIMIT ` + axisLimit(query.Cross) + `
		)
		SELECT d, cross_key, n` + outCols + ` FROM (
			SELECT d, CASE WHEN c IN (SELECT c FROM top_c) THEN c END AS cross_key, sum(n)::bigint AS n` + keptSum + `
			FROM full_pairs
			WHERE d IN (SELECT d FROM top_d)
			GROUP BY 1, 2
		) kept
		ORDER BY ` + pairOrder(query.Dimension, "d") + `, ` + pairOrder(query.Cross, "cross_key") + ` NULLS LAST`
	rows, err := r.db.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query scoped breakdown pairs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p port.BreakdownPair
		if val != "" {
			var value float64
			if err := rows.Scan(&p.Key, &p.CrossKey, &p.Count, &value); err != nil {
				return nil, fmt.Errorf("failed to scan scoped breakdown pair: %w", err)
			}
			p.Value = &value
		} else if err := rows.Scan(&p.Key, &p.CrossKey, &p.Count); err != nil {
			return nil, fmt.Errorf("failed to scan scoped breakdown pair: %w", err)
		}
		res.Pairs = append(res.Pairs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating scoped breakdown pairs: %w", err)
	}
	return res, nil
}
