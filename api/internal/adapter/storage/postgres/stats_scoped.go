package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// scopedStatsSQL buckets the events of many triggers in one grouped pass over the
// trigger_id index. Same buckets as GetStats: time_bucket on the event time,
// bounds inclusive, only the buckets that hold events. The window function keeps
// the first MaxStatsBucketsPerTrigger buckets of each trigger, like GetStats's
// LIMIT.
const scopedStatsSQL = `
	SELECT trigger_id, bucket, cnt FROM (
		SELECT trigger_id, bucket, cnt,
		       row_number() OVER (PARTITION BY trigger_id ORDER BY bucket) AS rn
		FROM (
			SELECT trigger_id, time_bucket($1::interval, time) AS bucket, COUNT(*) AS cnt
			FROM events
			WHERE trigger_id = ANY($2) AND time >= $3 AND time <= $4%s
			GROUP BY trigger_id, bucket
		) g
	) r
	WHERE rn <= %d
	ORDER BY trigger_id, bucket
	LIMIT %d`

// GetStatsByTrigger returns the buckets of every trigger in one query, whatever
// the number of triggers. It returns port.ErrScopedStatsTooLarge when the result
// would exceed port.MaxScopedStatsBuckets rows.
func (r *EventRepository) GetStatsByTrigger(ctx context.Context, query port.ScopedStatsQuery) (map[uuid.UUID][]port.StatsBucket, error) {
	result := make(map[uuid.UUID][]port.StatsBucket)
	if len(query.TriggerIDs) == 0 {
		return result, nil
	}

	from, to, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}
	interval, err := parseInterval(query.Interval)
	if err != nil {
		return nil, fmt.Errorf("invalid interval: %w", err)
	}

	args := []interface{}{interval, query.TriggerIDs, from, to}
	filterClause := ""
	if len(query.Filter) > 0 {
		filterJSON, err := encodeFilter(query.Filter)
		if err != nil {
			return nil, fmt.Errorf("invalid filter: %w", err)
		}
		filterClause = " AND metadata @> $5"
		args = append(args, filterJSON)
	}

	// One row past the cap tells "exactly at the cap" from "over it".
	stmt := fmt.Sprintf(scopedStatsSQL, filterClause, port.MaxStatsBucketsPerTrigger, port.MaxScopedStatsBuckets+1)
	rows, err := r.db.Pool.Query(ctx, stmt, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query scoped stats: %w", err)
	}
	defer rows.Close()

	total := 0
	for rows.Next() {
		var (
			triggerID  uuid.UUID
			bucketTime time.Time
			count      int64
		)
		if err := rows.Scan(&triggerID, &bucketTime, &count); err != nil {
			return nil, fmt.Errorf("failed to scan scoped stats row: %w", err)
		}
		total++
		if total > port.MaxScopedStatsBuckets {
			return nil, port.ErrScopedStatsTooLarge
		}
		result[triggerID] = append(result[triggerID], port.StatsBucket{
			Time:  bucketTime.Format(time.RFC3339),
			Count: count,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating scoped stats: %w", err)
	}
	return result, nil
}
