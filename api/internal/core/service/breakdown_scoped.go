package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// ErrInvalidTimezone rejects a tz that is not an IANA zone name.
var ErrInvalidTimezone = errors.New("invalid timezone")

// Bounds of GET /events/breakdown.
const (
	// DefaultBreakdownLimit and MaxBreakdownLimit bound the values kept per metadata
	// axis; the rest of the events are reported in the total (see ScopedBreakdown).
	DefaultBreakdownLimit = 20
	MaxBreakdownLimit     = 50
	// CountryDimension is the pane alias of the server-derived sender country.
	CountryDimension = "@country"
	countryMetadata  = "_geo_country"
)

// ScopedBreakdown is the breakdown of one or two axes over a scope of triggers.
type ScopedBreakdown struct {
	Dimension string
	Cross     string
	// Measure is what the figures are: count, or sum:<key>.
	Measure  string
	From, To time.Time
	Result   *port.ScopedBreakdownResult
	// SkippedTriggerIDs are the requested trigger_ids that were missing or denied.
	SkippedTriggerIDs []uuid.UUID
	// Truncated is true when the scope held more readable triggers than the cap.
	Truncated bool
}

// breakdownAxis maps a requested axis to the repository one: the builtin time
// axes keep their name, the country alias is the server-generated geo key.
func breakdownAxis(axis string) string {
	if axis == CountryDimension {
		return countryMetadata
	}
	return axis
}

func isBuiltinAxis(axis string) bool {
	return axis == port.BreakdownHour || axis == port.BreakdownWeekday
}

// GetScopedBreakdown counts the events of a scope per value of dimension (and per
// pair of values with cross), over the whole range and filter. It is what the
// panes draw: the counts are exact, grouped over the scope before the limit is
// applied, never a merge of per-trigger figures. hour and weekday are read in tz
// (an IANA name, UTC when empty); the range is clamped to its last 30 days. A
// scope holding a trigger read through public visibility alone reads like an
// anonymous visitor: no filter on, and no axis or measure key of, server-generated
// metadata, and the triggers in ResolvedScope.Limited are only read for the last
// 30 days before now. measure is count (or empty) or sum:<key>, see ParseMeasure.
func (s *ScopedMetadataService) GetScopedBreakdown(ctx context.Context, subject *AuthSubject, spec ScopeSpec, dimension, cross, tz, measure, from, to string, filter map[string]interface{}, limit *int) (*ScopedBreakdown, error) {
	plan, err := newBreakdownPlan(dimension, cross, tz, measure, from, to, limit)
	if err != nil {
		return nil, err
	}

	ctx, resolved, release, err := s.begin(ctx, subject, spec)
	if err != nil {
		return nil, err
	}
	defer release()

	if len(resolved.PublicOnly) > 0 {
		if err := plan.checkPublic(filter); err != nil {
			return nil, err
		}
	}
	ids := scopeTriggerIDs(resolved)
	bound := boundScope(ids, resolved.Limited, plan.from, plan.to, from == "")
	if bound.empty {
		ids = nil
	}
	plan.from, plan.boundedIDs, plan.boundedSince = bound.from, bound.ids, bound.since
	return s.runBreakdown(ctx, plan, ids, filter, resolved.SkippedTriggerIDs, resolved.Truncated)
}

// breakdownPlan is a validated breakdown request: the axes, the measure key, the
// time zone, the window (clamped to MaxScopedMetadataLookback) and the value limit.
type breakdownPlan struct {
	dimension, cross, tz string
	axes                 []string
	sumKey               string
	from, to             time.Time
	topLimit             int
	// boundedIDs are the triggers only read since boundedSince, see boundScope.
	boundedIDs   []uuid.UUID
	boundedSince time.Time
}

func newBreakdownPlan(dimension, cross, tz, measure, from, to string, limit *int) (*breakdownPlan, error) {
	sumKey, err := ParseMeasure(measure)
	if err != nil {
		return nil, err
	}
	axes := []string{dimension}
	if cross != "" {
		axes = append(axes, cross)
	}
	for _, axis := range axes {
		if !isBuiltinAxis(axis) && !validFacetField(axis) {
			return nil, ErrInvalidFacetField
		}
	}
	if tz == "" {
		tz = "UTC"
	}
	if tz == "Local" {
		return nil, ErrInvalidTimezone
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, ErrInvalidTimezone
	}
	fromTime, toTime, err := port.ParseTimeRange(from, to)
	if err != nil || toTime.Before(fromTime) {
		return nil, ErrInvalidTimeRange
	}
	if toTime.Sub(fromTime) > MaxScopedMetadataLookback {
		fromTime = toTime.Add(-MaxScopedMetadataLookback)
	}
	topLimit := DefaultBreakdownLimit
	if limit != nil && *limit > 0 {
		topLimit = min(*limit, MaxBreakdownLimit)
	}
	return &breakdownPlan{
		dimension: dimension, cross: cross, tz: tz, axes: axes, sumKey: sumKey,
		from: fromTime, to: toTime, topLimit: topLimit,
	}, nil
}

// clampToRecent bounds the window to the MaxScopedMetadataLookback before now, on top
// of the bound on its length: from moves up to now-30d, and a window that ends before
// that is ErrInvalidTimeRange. The public pane path uses it so a visitor cannot page
// through the whole history with a 30-day window dated far back.
func (p *breakdownPlan) clampToRecent(now time.Time) error {
	oldest := now.Add(-MaxScopedMetadataLookback)
	if p.to.Before(oldest) {
		return ErrInvalidTimeRange
	}
	if p.from.Before(oldest) {
		p.from = oldest
	}
	return nil
}

// checkPublic applies the rules of a read through public visibility alone: no
// filter on, and no axis or measure key of, server-generated metadata.
func (p *breakdownPlan) checkPublic(filter map[string]interface{}) error {
	if err := validatePublicFilter(filter); err != nil {
		return err
	}
	for _, axis := range p.axes {
		if domain.IsSystemMetadataKey(breakdownAxis(axis)) {
			return ErrInvalidFacetField
		}
	}
	if domain.IsSystemMetadataKey(p.sumKey) {
		return ErrInvalidMeasure
	}
	return nil
}

// runBreakdown reads the breakdown of a validated plan over the triggers ids.
func (s *ScopedMetadataService) runBreakdown(ctx context.Context, plan *breakdownPlan, ids []uuid.UUID, filter map[string]interface{}, skipped []uuid.UUID, truncated bool) (*ScopedBreakdown, error) {
	out := &ScopedBreakdown{
		Dimension:         plan.dimension,
		Cross:             plan.cross,
		Measure:           measureName(plan.sumKey),
		From:              plan.from,
		To:                plan.to,
		Result:            &port.ScopedBreakdownResult{},
		SkippedTriggerIDs: skipped,
		Truncated:         truncated,
	}
	// A sum over nothing is 0, as the repository answers it (pairs carry no total).
	if plan.sumKey != "" && plan.cross == "" {
		out.Result.TotalValue = new(float64)
	}
	if len(ids) == 0 {
		return out, nil
	}

	// Server-injected keys are readable only when the merged schema exposes them,
	// like facets; a pane on a key no event of the scope carries is simply empty.
	keys := make([]string, 0, len(plan.axes)+1)
	for _, axis := range plan.axes {
		keys = append(keys, breakdownAxis(axis))
	}
	keys = append(keys, plan.sumKey)
	for _, key := range keys {
		if domain.IsSystemMetadataKey(key) {
			exposed, err := s.exposes(ctx, ids, key)
			if err != nil {
				return nil, err
			}
			if !exposed {
				return out, nil
			}
		}
	}

	res, err := s.repo.GetScopedBreakdown(ctx, port.ScopedBreakdownQuery{
		TriggerIDs: ids,
		Dimension:  breakdownAxis(plan.dimension),
		Cross:      breakdownAxis(plan.cross),
		From:       plan.from.UTC().Format(time.RFC3339Nano),
		To:         plan.to.UTC().Format(time.RFC3339Nano),
		Filter:     filter,
		Timezone:   plan.tz,
		Limit:      plan.topLimit,
		SumKey:     plan.sumKey,

		BoundedTriggerIDs: plan.boundedIDs,
		BoundedSince:      plan.boundedSince,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedMetadataTimeout
		}
		return nil, fmt.Errorf("metadata.GetScopedBreakdown: %w", err)
	}
	out.Result = res
	return out, nil
}

// exposes reports whether the merged schema of the triggers holds the key.
func (s *ScopedMetadataService) exposes(ctx context.Context, ids []uuid.UUID, key string) (bool, error) {
	res, err := s.schema(ctx, ids)
	if err != nil {
		return false, err
	}
	for _, f := range res.Fields {
		if f.Key == key {
			return true, nil
		}
	}
	return false, nil
}
