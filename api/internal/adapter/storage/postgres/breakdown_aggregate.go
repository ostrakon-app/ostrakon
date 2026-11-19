package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// aggregateRefreshLag matches end_offset of the refresh policy of events_hourly: the
// last hour is left to the real-time part.
const aggregateRefreshLag = time.Hour

// aggregateRange decides whether a breakdown can be read from events_hourly, and
// returns the whole hours [from, to) of the window it covers (the ragged edges stay on
// raw events). It reports false for a metadata filter, any axis but hour and weekday, a window with no
// whole hour, and a zone whose offset is not a whole number of hours during the window:
// an hour bucket would straddle two local hours.
func aggregateRange(query port.ScopedBreakdownQuery, from, to time.Time) (time.Time, time.Time, bool) {
	if len(query.Filter) > 0 {
		return time.Time{}, time.Time{}, false
	}
	for _, axis := range []string{query.Dimension, query.Cross} {
		if axis != "" && axis != port.BreakdownHour && axis != port.BreakdownWeekday {
			return time.Time{}, time.Time{}, false
		}
	}
	aggFrom := from.UTC().Truncate(time.Hour)
	if aggFrom.Before(from) {
		aggFrom = aggFrom.Add(time.Hour)
	}
	aggTo := to.UTC().Truncate(time.Hour)
	if !aggTo.After(aggFrom) {
		return time.Time{}, time.Time{}, false
	}
	if !wholeHourZone(query.Timezone, aggFrom, aggTo) {
		return time.Time{}, time.Time{}, false
	}
	return aggFrom, aggTo, true
}

// wholeHourZone reports whether every hour of [from, to) lies in a single local hour:
// the zone offset is a whole number of hours, and constant, inside each of them.
func wholeHourZone(tz string, from, to time.Time) bool {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return false
	}
	for h := from; h.Before(to); h = h.Add(time.Hour) {
		_, start := h.In(loc).Zone()
		_, end := h.Add(time.Hour - time.Second).In(loc).Zone()
		if start%3600 != 0 || start != end {
			return false
		}
	}
	return true
}

// refreshEventsHourly re-materialises the window of events_hourly that breakdowns can
// read (the policy's window) now rather than at the next policy run. Call it after
// deleting events: a delete only marks its hours invalid, and until they are
// re-materialised the aggregate keeps counting the deleted events. It does nothing when
// no hour of the window changed. Must run on the pool, not inside a transaction.
func refreshEventsHourly(ctx context.Context, q execer) error {
	now := time.Now().UTC()
	from := now.Add(-maxFacetLookback - 24*time.Hour).Truncate(time.Hour)
	to := now.Add(-aggregateRefreshLag).Truncate(time.Hour)
	if _, err := q.Exec(ctx, `CALL refresh_continuous_aggregate('events_hourly', $1::timestamptz, $2::timestamptz)`, from, to); err != nil {
		return fmt.Errorf("failed to refresh events_hourly: %w", err)
	}
	return nil
}
