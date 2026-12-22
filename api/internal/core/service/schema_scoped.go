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

var (
	// ErrTooManyScopedMetadata rejects a schema or facets call when the account already runs MaxConcurrentScopedMetadata.
	ErrTooManyScopedMetadata = errors.New("too many concurrent metadata requests")
	// ErrScopedMetadataTimeout reports a schema or facets call that exceeded ScopedMetadataTimeout.
	ErrScopedMetadataTimeout = errors.New("metadata request timed out")
)

// Bounds of the multi-trigger schema and facets (GET /events/schema, GET /events/facets).
const (
	// MaxScopedMetadataLookback is the widest window one call reads: facets clamp a
	// wider range to its last 30 days, the schema samples events of the last 30 days.
	MaxScopedMetadataLookback = MaxScopedEventsLookback
	// ScopedMetadataTimeout bounds one call, resolution and query.
	ScopedMetadataTimeout = ScopedEventsTimeout
	// MaxConcurrentScopedMetadata is the number of calls one account may run at once
	// (per API instance, schema and facets together).
	MaxConcurrentScopedMetadata = MaxConcurrentScopedEvents
)

// ScopedSchema is the merged metadata schema of a scope of triggers.
type ScopedSchema struct {
	// Fields is the union of the fields of every readable trigger, sorted by key.
	Fields []port.MetadataField
	// SampledEvents is the number of events the fields were discovered from (at
	// most port.SchemaSamplePerTrigger per trigger, last 30 days).
	SampledEvents int64
	// SkippedTriggerIDs are the requested trigger_ids that were missing or denied.
	SkippedTriggerIDs []uuid.UUID
	// Truncated is true when the scope held more readable triggers than the cap.
	Truncated bool
	// PublicOnly is true when the scope holds a trigger read through its public
	// visibility alone: the response then has no field stats.
	PublicOnly bool
}

// ScopedFacets is the facets of one metadata field over a scope of triggers.
type ScopedFacets struct {
	Result            *port.FacetResult
	SkippedTriggerIDs []uuid.UUID
	Truncated         bool
}

// ScopedMetadataService computes the metadata schema and the facets of many
// triggers in one call.
type ScopedMetadataService struct {
	resolver *ScopeResolver
	repo     port.ScopedMetadataRepository
	calls    exportLimiter
}

// NewScopedMetadataService creates a ScopedMetadataService.
func NewScopedMetadataService(resolver *ScopeResolver, repo port.ScopedMetadataRepository) *ScopedMetadataService {
	return &ScopedMetadataService{resolver: resolver, repo: repo}
}

// GetScopedSchema returns the metadata schema merged over the triggers of a scope
// the subject may read the stats of (see ScopeResolver). Per trigger it samples
// the same 1000 most recent events as GET /triggers/:id/metadata, restricted to
// the last 30 days; a key seen with several types keeps the smallest one in
// alphabetical order, the per-trigger rule applied across triggers too. When one
// trigger of the scope is read through its public visibility alone, every
// server-generated ("_") field is dropped from the merged schema.
func (s *ScopedMetadataService) GetScopedSchema(ctx context.Context, subject *AuthSubject, spec ScopeSpec) (*ScopedSchema, error) {
	ctx, resolved, release, err := s.begin(ctx, subject, spec)
	if err != nil {
		return nil, err
	}
	defer release()

	result := &ScopedSchema{
		Fields:            []port.MetadataField{},
		SkippedTriggerIDs: resolved.SkippedTriggerIDs,
		Truncated:         resolved.Truncated,
	}
	if len(resolved.Triggers) == 0 {
		return result, nil
	}
	res, err := s.schema(ctx, scopeTriggerIDs(resolved))
	if err != nil {
		return nil, err
	}
	result.Fields, result.SampledEvents = res.Fields, res.SampledEvents
	if len(resolved.PublicOnly) > 0 {
		result.Fields = dropSystemFields(result.Fields)
	}
	result.PublicOnly = len(resolved.Limited) > 0
	return result, nil
}

// GetScopedFacets returns the top values, coverage and numeric range of one
// metadata field over every event of the scope within the range and filter, with
// the semantics of GET /triggers/:id/metadata/facets: limit nil is the default,
// above the maximum is capped, 0 skips the top values; the range is clamped to
// its last 30 days. The triggers in ResolvedScope.Limited are only read for the
// last 30 days before now. Counts are exact sums over the scope.
func (s *ScopedMetadataService) GetScopedFacets(ctx context.Context, subject *AuthSubject, spec ScopeSpec, field, from, to string, filter map[string]interface{}, limit *int) (*ScopedFacets, error) {
	if !validFacetField(field) {
		return nil, ErrInvalidFacetField
	}
	topLimit := facetTopLimit(limit)
	fromTime, toTime, err := port.ParseTimeRange(from, to)
	if err != nil || toTime.Before(fromTime) {
		return nil, ErrInvalidTimeRange
	}
	if toTime.Sub(fromTime) > MaxScopedMetadataLookback {
		fromTime = toTime.Add(-MaxScopedMetadataLookback)
	}

	ctx, resolved, release, err := s.begin(ctx, subject, spec)
	if err != nil {
		return nil, err
	}
	defer release()

	// A scope holding a trigger read through public visibility alone reads like an
	// anonymous visitor: no filter on, and no facet of, server-generated metadata.
	if len(resolved.PublicOnly) > 0 {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
		if domain.IsSystemMetadataKey(field) {
			return nil, ErrInvalidFacetField
		}
	}

	result := &ScopedFacets{
		Result:            &port.FacetResult{From: fromTime, To: toTime, Top: []port.FacetValue{}},
		SkippedTriggerIDs: resolved.SkippedTriggerIDs,
		Truncated:         resolved.Truncated,
	}
	if len(resolved.Triggers) == 0 {
		return result, nil
	}
	ids := scopeTriggerIDs(resolved)

	// Server-injected keys are facetable only when the merged schema exposes them,
	// like on one trigger.
	if domain.IsSystemMetadataKey(field) {
		res, err := s.schema(ctx, ids)
		if err != nil {
			return nil, err
		}
		exposed := false
		for _, f := range res.Fields {
			if f.Key == field {
				exposed = true
				break
			}
		}
		if !exposed {
			return nil, ErrInvalidFacetField
		}
	}

	bound := boundScope(ids, resolved.Limited, fromTime, toTime, from == "")
	if bound.empty {
		return result, nil
	}

	facets, err := s.repo.GetScopedMetadataFacets(ctx, port.ScopedFacetQuery{
		TriggerIDs: ids,
		Field:      field,
		// Absolute bounds so the repository queries exactly the window validated here.
		From:              bound.from.UTC().Format(time.RFC3339Nano),
		To:                toTime.UTC().Format(time.RFC3339Nano),
		Filter:            filter,
		Limit:             topLimit,
		BoundedTriggerIDs: bound.ids,
		BoundedSince:      bound.since,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedMetadataTimeout
		}
		return nil, fmt.Errorf("metadata.GetScopedFacets: %w", err)
	}
	result.Result = facets
	return result, nil
}

// begin takes the account's concurrency slot, bounds the call and resolves the
// scope. release must be deferred by the caller.
func (s *ScopedMetadataService) begin(ctx context.Context, subject *AuthSubject, spec ScopeSpec) (context.Context, *ResolvedScope, func(), error) {
	if s.resolver == nil {
		return nil, nil, nil, errors.New("metadata.begin: scope resolver not configured")
	}
	if !s.calls.acquireUpTo(subject.AccountID, MaxConcurrentScopedMetadata) {
		return nil, nil, nil, ErrTooManyScopedMetadata
	}
	ctx, cancel := context.WithTimeout(ctx, ScopedMetadataTimeout)
	release := func() {
		cancel()
		s.calls.release(subject.AccountID)
	}

	resolved, err := s.resolver.Resolve(ctx, subject, spec)
	if err != nil {
		release()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, nil, nil, ErrScopedMetadataTimeout
		}
		return nil, nil, nil, fmt.Errorf("metadata.begin: %w", err)
	}
	return ctx, resolved, release, nil
}

// schema runs the one merged-schema query.
func (s *ScopedMetadataService) schema(ctx context.Context, ids []uuid.UUID) (*port.ScopedSchemaResult, error) {
	res, err := s.repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{
		TriggerIDs: ids,
		Since:      time.Now().Add(-MaxScopedMetadataLookback).UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedMetadataTimeout
		}
		return nil, fmt.Errorf("metadata.schema: %w", err)
	}
	return res, nil
}

func scopeTriggerIDs(resolved *ResolvedScope) []uuid.UUID {
	ids := make([]uuid.UUID, len(resolved.Triggers))
	for i, t := range resolved.Triggers {
		ids[i] = t.ID
	}
	return ids
}
