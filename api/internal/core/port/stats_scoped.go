package port

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrInvalidStatsInterval reports an interval outside StatsIntervals.
var ErrInvalidStatsInterval = errors.New("invalid interval")

// StatsIntervals maps the accepted `interval` values to the PostgreSQL interval
// the buckets are cut with. Shared by every stats endpoint.
var StatsIntervals = map[string]string{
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

// ParseStatsInterval converts an interval value to its PostgreSQL form. An empty
// value is one hour.
func ParseStatsInterval(s string) (string, error) {
	if s == "" {
		return "1 hour", nil
	}
	if interval, ok := StatsIntervals[s]; ok {
		return interval, nil
	}
	return "", fmt.Errorf("%w: %s", ErrInvalidStatsInterval, s)
}

// MaxStatsBucketsPerTrigger caps the buckets returned for one trigger (the first
// ones in time order), like GET /triggers/:id/stats.
const MaxStatsBucketsPerTrigger = 10000

// MaxScopedStatsBuckets caps the buckets of one multi-trigger call, all triggers
// together. Beyond it the repository returns ErrScopedStatsTooLarge.
const MaxScopedStatsBuckets = 200000

// ErrScopedStatsTooLarge reports a window and interval that would produce more
// than MaxScopedStatsBuckets buckets for the requested triggers.
var ErrScopedStatsTooLarge = errors.New("scoped stats exceed the bucket limit")

// ScopedStatsQuery is the stats of several triggers in one grouped query.
type ScopedStatsQuery struct {
	TriggerIDs []uuid.UUID
	// From and To are absolute (the service resolves relative bounds once).
	From     string
	To       string
	Interval string // 1m, 1h, 1d
	Filter   map[string]interface{}
}

// ScopedStatsRepository reads the buckets of many triggers at once.
type ScopedStatsRepository interface {
	// GetStatsByTrigger returns the non-empty buckets of every trigger, in time
	// order, keyed by trigger. A trigger without events has no key.
	GetStatsByTrigger(ctx context.Context, query ScopedStatsQuery) (map[uuid.UUID][]StatsBucket, error)
}
