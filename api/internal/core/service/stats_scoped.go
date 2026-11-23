package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

var (
	// ErrInvalidStatsInterval maps an unknown interval to a client error.
	ErrInvalidStatsInterval = errors.New("invalid interval")
	// ErrTooManyScopedStats rejects a multi-trigger stats call when the account already runs MaxConcurrentScopedStats.
	ErrTooManyScopedStats = errors.New("too many concurrent stats requests")
	// ErrScopedStatsTimeout reports a multi-trigger stats call that exceeded ScopedStatsTimeout.
	ErrScopedStatsTimeout = errors.New("stats request timed out")
	// ErrScopedStatsTooLarge rejects a window and interval that yield too many buckets.
	ErrScopedStatsTooLarge = errors.New("stats exceed the bucket limit")
)

// Bounds of the multi-trigger stats (GET /stats, GET /public/stats).
const (
	// MaxScopedStatsLookback is the widest window one call reads: a wider range is
	// clamped to its last 30 days, like GET /events.
	MaxScopedStatsLookback = MaxScopedEventsLookback
	// DefaultStatsTimeout bounds the query of one single-trigger or group stats call
	// when none is configured (stats.timeout).
	DefaultStatsTimeout = 10 * time.Second
	// ScopedStatsTimeout bounds one call, resolution and query.
	ScopedStatsTimeout = ScopedEventsTimeout
	// MaxConcurrentScopedStats is the number of calls one account may run at once
	// (per API instance).
	MaxConcurrentScopedStats = MaxConcurrentScopedEvents
	// MaxConcurrentPublicStatsPerClient is the number of GET /public/stats calls one
	// client IP may run at once (per API instance). Anonymous callers have no
	// account to key a cap on, and a dense call (50 triggers over 30 days) scans for
	// 130-230 ms: two slots let a page load its sparklines without letting one
	// client monopolize the scan capacity.
	MaxConcurrentPublicStatsPerClient = 2
	// MaxConcurrentPublicStats is the number of GET /public/stats calls all the
	// anonymous clients may run at once (per API instance). Many IPs together (a
	// botnet) stay under the per-client cap, so this global ceiling keeps the
	// public path from exhausting the DB pool shared with authenticated traffic.
	MaxConcurrentPublicStats = 16
)

// ScopedStats is the buckets of a scope of triggers, one pass.
type ScopedStats struct {
	// Triggers holds one entry per readable trigger, in scope order. A trigger
	// without events has no buckets: it is not a skipped trigger.
	Triggers []ScopedTriggerStats
	// SkippedTriggerIDs are the requested trigger_ids that were missing or denied
	// (public path: missing or not public).
	SkippedTriggerIDs []uuid.UUID
	// Truncated is true when the scope held more readable triggers than the cap.
	Truncated bool
}

// ScopedTriggerStats is the buckets of one trigger.
type ScopedTriggerStats struct {
	TriggerID uuid.UUID
	Buckets   []port.StatsBucket
}

// ScopedStatsService computes the stats of many triggers in one call.
type ScopedStatsService struct {
	resolver *ScopeResolver
	repo     port.ScopedStatsRepository
	triggers port.TriggerRepository
	calls    exportLimiter
	public   publicStatsLimiter
}

// publicStatsLimiter counts the running anonymous stats calls, per client and in
// total. The zero value is ready to use.
type publicStatsLimiter struct {
	mu        sync.Mutex
	total     int
	perClient map[string]int
}

func (l *publicStatsLimiter) acquire(clientKey string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.perClient == nil {
		l.perClient = make(map[string]int)
	}
	if l.total >= MaxConcurrentPublicStats || l.perClient[clientKey] >= MaxConcurrentPublicStatsPerClient {
		return false
	}
	l.total++
	l.perClient[clientKey]++
	return true
}

func (l *publicStatsLimiter) release(clientKey string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if l.perClient[clientKey] <= 1 {
		delete(l.perClient, clientKey)
		return
	}
	l.perClient[clientKey]--
}

// NewScopedStatsService creates a ScopedStatsService. triggers serves the public
// path, resolver the authenticated one.
func NewScopedStatsService(resolver *ScopeResolver, repo port.ScopedStatsRepository, triggers port.TriggerRepository) *ScopedStatsService {
	return &ScopedStatsService{resolver: resolver, repo: repo, triggers: triggers}
}

// GetScopedStats returns the buckets of every trigger of a scope the subject may
// read the stats of (see ScopeResolver). The window is bounded to
// MaxScopedStatsLookback and the call to ScopedStatsTimeout.
func (s *ScopedStatsService) GetScopedStats(ctx context.Context, subject *AuthSubject, spec ScopeSpec, from, to, interval string, filter map[string]interface{}) (*ScopedStats, error) {
	if s.resolver == nil {
		return nil, errors.New("stats.GetScopedStats: scope resolver not configured")
	}
	fromTime, toTime, err := scopedStatsWindow(from, to, interval)
	if err != nil {
		return nil, err
	}

	if !s.calls.acquireUpTo(subject.AccountID, MaxConcurrentScopedStats) {
		return nil, ErrTooManyScopedStats
	}
	defer s.calls.release(subject.AccountID)

	ctx, cancel := context.WithTimeout(ctx, ScopedStatsTimeout)
	defer cancel()

	resolved, err := s.resolver.Resolve(ctx, subject, spec)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedStatsTimeout
		}
		return nil, fmt.Errorf("stats.GetScopedStats: %w", err)
	}

	// A filter on server-generated keys would be an oracle on a visitor's IP / user
	// agent / location of any public trigger in the scope (see GetScopedEvents).
	if len(resolved.PublicOnly) > 0 {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	ids := make([]uuid.UUID, len(resolved.Triggers))
	for i, t := range resolved.Triggers {
		ids[i] = t.ID
	}
	return s.read(ctx, ids, fromTime, toTime, interval, filter, resolved.SkippedTriggerIDs, resolved.Truncated)
}

// GetPublicScopedStats returns the buckets of the public triggers among ids.
// Every other id, private or nonexistent, is skipped without telling which.
//
// clientKey identifies the anonymous caller (its IP) for the concurrency caps
// MaxConcurrentPublicStatsPerClient and MaxConcurrentPublicStats.
func (s *ScopedStatsService) GetPublicScopedStats(ctx context.Context, clientKey string, ids []uuid.UUID, from, to, interval string, filter map[string]interface{}) (*ScopedStats, error) {
	if len(ids) == 0 || len(ids) > MaxScopeTriggerIDs {
		return nil, ErrInvalidScope
	}
	if err := validatePublicFilter(filter); err != nil {
		return nil, err
	}
	fromTime, toTime, err := scopedStatsWindow(from, to, interval)
	if err != nil {
		return nil, err
	}

	if !s.public.acquire(clientKey) {
		return nil, ErrTooManyScopedStats
	}
	defer s.public.release(clientKey)

	ctx, cancel := context.WithTimeout(ctx, ScopedStatsTimeout)
	defer cancel()

	requested := uniqueUUIDs(ids)
	candidates, err := s.triggers.GetByIDs(ctx, requested)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedStatsTimeout
		}
		return nil, fmt.Errorf("stats.GetPublicScopedStats: %w", err)
	}
	public := make(map[uuid.UUID]bool, len(candidates))
	for _, t := range candidates {
		if checkPublicAccess(t, domain.ActionStats) {
			public[t.ID] = true
		}
	}
	readable := make([]uuid.UUID, 0, len(public))
	skipped := []uuid.UUID{}
	for _, id := range requested {
		if public[id] {
			readable = append(readable, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	return s.read(ctx, readable, fromTime, toTime, interval, filter, skipped, false)
}

// read runs the one grouped query for the readable triggers.
func (s *ScopedStatsService) read(ctx context.Context, ids []uuid.UUID, from, to time.Time, interval string, filter map[string]interface{}, skipped []uuid.UUID, truncated bool) (*ScopedStats, error) {
	result := &ScopedStats{
		Triggers:          make([]ScopedTriggerStats, len(ids)),
		SkippedTriggerIDs: skipped,
		Truncated:         truncated,
	}
	if len(ids) == 0 {
		return result, nil
	}
	buckets, err := s.repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{
		TriggerIDs: ids,
		// Absolute bounds so the repository queries exactly the window validated here.
		From:     from.UTC().Format(time.RFC3339Nano),
		To:       to.UTC().Format(time.RFC3339Nano),
		Interval: interval,
		Filter:   filter,
	})
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return nil, ErrScopedStatsTimeout
		case errors.Is(err, port.ErrScopedStatsTooLarge):
			return nil, ErrScopedStatsTooLarge
		}
		return nil, fmt.Errorf("stats.GetScopedStats: %w", err)
	}
	for i, id := range ids {
		b := buckets[id]
		if b == nil {
			b = []port.StatsBucket{}
		}
		result.Triggers[i] = ScopedTriggerStats{TriggerID: id, Buckets: b}
	}
	return result, nil
}

// scopedStatsWindow validates the interval and resolves the window once, bounded
// to MaxScopedStatsLookback.
func scopedStatsWindow(from, to, interval string) (time.Time, time.Time, error) {
	if _, err := port.ParseStatsInterval(interval); err != nil {
		return time.Time{}, time.Time{}, ErrInvalidStatsInterval
	}
	fromTime, toTime, err := port.ParseTimeRange(from, to)
	if err != nil || toTime.Before(fromTime) {
		return time.Time{}, time.Time{}, ErrInvalidTimeRange
	}
	if toTime.Sub(fromTime) > MaxScopedStatsLookback {
		fromTime = toTime.Add(-MaxScopedStatsLookback)
	}
	return fromTime, toTime, nil
}
