package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

var (
	ErrBufferFull       = errors.New("event buffer is full")
	ErrShuttingDown     = errors.New("event buffer is shutting down")
	ErrQuotaExceeded    = errors.New("public event quota exceeded")
	ErrBatchNotAllowed  = errors.New("batch events not allowed for this trigger")
	ErrMetadataTooLarge = errors.New("event metadata exceeds maximum allowed size")
	// ErrReservedMetadataFilter rejects metadata filters on server-generated keys
	// ("_"-prefixed) for public endpoints: they would turn stats/events into an
	// attribution oracle.
	ErrReservedMetadataFilter = errors.New("filter on reserved metadata fields is not allowed")
	// ErrInvalidTimeRange maps an unparseable from/to query to a client error.
	ErrInvalidTimeRange = errors.New("invalid time range")
	// ErrExportRangeTooLarge rejects CSV exports wider than MaxExportRange.
	ErrExportRangeTooLarge = errors.New("export range exceeds 31 days")
	// ErrTooManyExports rejects a CSV export when the account already runs MaxConcurrentExports.
	ErrTooManyExports = errors.New("too many concurrent exports")
	// ErrTooManyScopedEvents rejects a multi-trigger listing when the account already runs MaxConcurrentScopedEvents.
	ErrTooManyScopedEvents = errors.New("too many concurrent event listings")
	// ErrScopedEventsTimeout reports a multi-trigger listing that exceeded ScopedEventsTimeout.
	ErrScopedEventsTimeout = errors.New("event listing timed out")
)

// MaxBatchSize is the global maximum batch size
const MaxBatchSize = 100

// MaxMetadataSize is the service-level defense-in-depth limit for merged metadata (8 KB).
// The handler already enforces 4 KB on user input; this limit accounts for the
// additional server-injected default fields (_source_ip, _user_agent, _timestamp, etc.).
const MaxMetadataSize = 8 * 1024

// IngestBuffer is the interface for the event buffer
type IngestBuffer interface {
	// Push returns ErrBufferFull or ErrShuttingDown when the event is not accepted
	Push(event *domain.Event) error
	BufferLen() int
}

// EventService handles event operations
type EventService struct {
	buffer            IngestBuffer
	triggerRepo       port.TriggerRepository
	accountRepo       port.AccountRepository
	tenantRepo        port.TenantRepository
	eventRepo         port.EventRepository
	quotaRepo         port.PublicEventQuotaRepository
	triggerAccessRepo port.TriggerAccessRepository
	authzService      *AuthorizationService
	scopeResolver     *ScopeResolver
	exports           exportLimiter
	scopedListings    exportLimiter
	statsTimeout      time.Duration
	plansDisabled     bool
}

// NewEventService creates a new event service
func NewEventService(
	buffer IngestBuffer,
	triggerRepo port.TriggerRepository,
	accountRepo port.AccountRepository,
	eventRepo port.EventRepository,
	quotaRepo port.PublicEventQuotaRepository,
) *EventService {
	return &EventService{
		buffer:      buffer,
		triggerRepo: triggerRepo,
		accountRepo: accountRepo,
		eventRepo:   eventRepo,
		quotaRepo:   quotaRepo,
	}
}

// WithTenantRepo sets the tenant repository for tenant-owned trigger support
func (s *EventService) WithTenantRepo(repo port.TenantRepository) *EventService {
	s.tenantRepo = repo
	return s
}

// WithPlansDisabled lifts the plan limits of ingestion (community edition): the
// public event quota is not applied and events never expire.
func (s *EventService) WithPlansDisabled() *EventService {
	s.plansDisabled = true
	return s
}

// newEvent builds an event with the retention of the owner plan, or none when
// plans are disabled.
func (s *EventService) newEvent(triggerID uuid.UUID, metadata json.RawMessage, plan domain.PlanTier, sourceAccountID *uuid.UUID, sourceAuthType domain.AuthType) *domain.Event {
	event := domain.NewEvent(triggerID, metadata, plan, sourceAccountID, sourceAuthType)
	if s.plansDisabled {
		event.ExpiresAt = domain.NoExpiry
	}
	return event
}

// resolveOwnerPlan returns the plan tier for a trigger's owner.
// For account-owned triggers: looks up the account's plan.
// For tenant-owned triggers: looks up the tenant's plan.
// Falls back to PlanFree on error.
func (s *EventService) resolveOwnerPlan(ctx context.Context, trigger *domain.Trigger) (domain.PlanTier, error) {
	if s.plansDisabled {
		return domain.PlanAdmin, nil // no plan retention, newEvent overrides the expiry
	}
	switch trigger.OwnerType {
	case domain.OwnerTypeAccount:
		account, err := s.accountRepo.GetByID(ctx, trigger.OwnerID)
		if err != nil {
			return "", fmt.Errorf("failed to get owner account: %w", err)
		}
		if account == nil {
			return "", ErrAccountNotFound
		}
		return account.Plan, nil
	case domain.OwnerTypeTenant:
		if s.tenantRepo == nil {
			// No tenant repo configured, fall back to account lookup via legacy AccountID
			if trigger.AccountID != uuid.Nil {
				account, err := s.accountRepo.GetByID(ctx, trigger.AccountID)
				if err != nil {
					return domain.PlanFree, nil
				}
				if account != nil {
					return account.Plan, nil
				}
			}
			return domain.PlanFree, nil
		}
		tenant, err := s.tenantRepo.GetByID(ctx, trigger.OwnerID)
		if err != nil {
			return "", fmt.Errorf("failed to get owner tenant: %w", err)
		}
		if tenant == nil {
			return domain.PlanFree, nil
		}
		return tenant.Plan, nil
	default:
		return domain.PlanFree, nil
	}
}

// WithTriggerAccessRepo sets the trigger access repository for collaboration features
func (s *EventService) WithTriggerAccessRepo(repo port.TriggerAccessRepository) *EventService {
	s.triggerAccessRepo = repo
	return s
}

// WithAuthorizationService sets the authorization service for centralized permission checks
func (s *EventService) WithAuthorizationService(authz *AuthorizationService) *EventService {
	s.authzService = authz
	return s
}

// IngestOptions contains options for event ingestion
type IngestOptions struct {
	SourceIP  string
	UserAgent string
	// Geo fields are populated by the GeoIP enrichment middleware when enabled.
	// Coordinates are nil when the lookup produced no location.
	GeoCountry string
	GeoCity    string
	GeoLat     *float64
	GeoLon     *float64
	// ClientID identifies the emitting web tab (X-Ostrakon-Client-Id). Only set
	// for JWT ingestion; carried in the SSE source, never stored.
	ClientID string
}

// defaultMetadata builds the server-injected metadata for an event.
// Geo coordinates are only attached when the lookup actually resolved a
// location, so a country-only lookup never records a bogus (0, 0) position.
func defaultMetadata(opts IngestOptions) domain.DefaultMetadata {
	return domain.DefaultMetadata{
		SourceIP:   opts.SourceIP,
		UserAgent:  opts.UserAgent,
		GeoCountry: opts.GeoCountry,
		GeoCity:    opts.GeoCity,
		GeoLat:     opts.GeoLat,
		GeoLon:     opts.GeoLon,
		Timestamp:  time.Now(),
	}
}

// sourceClientID returns the emitting tab ID to carry in the SSE source. Only JWT
// sessions have a tab; API keys and SDKs always count on every stream.
func sourceClientID(authType domain.AuthType, opts IngestOptions) string {
	if authType != domain.AuthTypeJWT {
		return ""
	}
	return opts.ClientID
}

// Ingest adds an event to the buffer
func (s *EventService) Ingest(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, metadata json.RawMessage, authType domain.AuthType, opts IngestOptions) error {
	// Get trigger to verify it exists and get account info
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "hit" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionHit) {
		return ErrTriggerForbidden
	}

	// A caller reaching the trigger only through its public visibility shares
	// the public quota with anonymous visitors.
	if s.consumesPublicQuota(ctx, accountID, trigger) {
		if err := s.reservePublicQuota(ctx, triggerID); err != nil {
			return err
		}
	}

	// Resolve owner plan (for expiry calculation)
	ownerPlan, err := s.resolveOwnerPlan(ctx, trigger)
	if err != nil {
		return fmt.Errorf("failed to resolve owner plan: %w", err)
	}

	// Merge default metadata with user metadata
	defaults := defaultMetadata(opts)

	mergedMetadata, err := domain.MergeMetadata(defaults, metadata)
	if err != nil {
		return fmt.Errorf("failed to merge metadata: %w", err)
	}

	// Defense-in-depth: reject metadata that exceeds service-level size limit
	if len(mergedMetadata) > MaxMetadataSize {
		return ErrMetadataTooLarge
	}

	// Create event with source account ID and auth type for SSE broadcast
	event := s.newEvent(triggerID, mergedMetadata, ownerPlan, &accountID, authType)
	event.SourceClientID = sourceClientID(authType, opts)

	// Push to buffer
	if err := s.buffer.Push(event); err != nil {
		return err
	}

	telemetry.RecordEventIngested()
	return nil
}

// WithStatsTimeout sets the bound of one GetStats / GetStatsPublic query. Zero or
// negative keeps DefaultStatsTimeout.
func (s *EventService) WithStatsTimeout(d time.Duration) *EventService {
	s.statsTimeout = d
	return s
}

// getStats runs the stats query under the stats timeout: a slow query gives up
// and frees its pool connection instead of holding it.
func (s *EventService) getStats(ctx context.Context, query port.StatsQuery) (*port.StatsResult, error) {
	timeout := s.statsTimeout
	if timeout <= 0 {
		timeout = DefaultStatsTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result, err := s.eventRepo.GetStats(ctx, query)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedStatsTimeout
		}
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}
	return result, nil
}

// GetStats returns aggregated statistics for a trigger. measure is count (or empty)
// or sum:<key>, see ParseMeasure.
func (s *EventService) GetStats(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, from, to, interval, measure string, filter map[string]interface{}) (*port.StatsResult, error) {
	sumKey, err := ParseMeasure(measure)
	if err != nil {
		return nil, err
	}

	// Verify trigger exists
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "stats" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, ErrTriggerForbidden
	}

	// A reader whose access comes from public visibility alone is an anonymous one:
	// no filter on server-generated metadata.
	publicOnly := s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
		if domain.IsSystemMetadataKey(sumKey) {
			return nil, ErrInvalidMeasure
		}
	}

	// Build query
	query := port.StatsQuery{
		TriggerID: triggerID,
		From:      from,
		To:        to,
		Interval:  interval,
		Filter:    filter,
		SumKey:    sumKey,
	}

	// Get stats
	return s.getStats(ctx, query)
}

// GetBufferLen returns the current buffer length
func (s *EventService) GetBufferLen() int {
	return s.buffer.BufferLen()
}

// IngestPublic adds an event to the buffer for a public trigger (anonymous access)
func (s *EventService) IngestPublic(ctx context.Context, triggerID uuid.UUID, metadata json.RawMessage, opts IngestOptions) error {
	// Get trigger to verify it exists and is public with events enabled
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return ErrTriggerNotFound
	}

	// Verify trigger allows public events
	if !trigger.CanAcceptPublicEvents() {
		return ErrPublicEventsNotAllowed
	}

	// Check quota (if quotaRepo is configured)
	if err := s.reservePublicQuota(ctx, triggerID); err != nil {
		return err
	}

	// Resolve owner plan (for expiry calculation)
	ownerPlan, err := s.resolveOwnerPlan(ctx, trigger)
	if err != nil {
		return fmt.Errorf("failed to resolve owner plan: %w", err)
	}

	// Merge default metadata with user metadata
	defaults := defaultMetadata(opts)

	mergedMetadata, err := domain.MergeMetadata(defaults, metadata)
	if err != nil {
		return fmt.Errorf("failed to merge metadata: %w", err)
	}

	// Defense-in-depth: reject metadata that exceeds service-level size limit
	if len(mergedMetadata) > MaxMetadataSize {
		return ErrMetadataTooLarge
	}

	// Create event (no source account ID or auth type for public events)
	event := s.newEvent(triggerID, mergedMetadata, ownerPlan, nil, "")

	// Push to buffer
	if err := s.buffer.Push(event); err != nil {
		return err
	}

	telemetry.RecordEventIngested()
	return nil
}

// validatePublicFilter rejects filters on server-generated metadata keys.
// Public endpoints must fail closed: filtering on _source_ip, _user_agent or
// _geo_* would let an anonymous caller confirm whether a given value hit the trigger.
func validatePublicFilter(filter map[string]interface{}) error {
	for key := range filter {
		if domain.IsSystemMetadataKey(key) {
			return ErrReservedMetadataFilter
		}
	}
	return nil
}

// GetStatsPublic returns aggregated statistics for a public trigger
func (s *EventService) GetStatsPublic(ctx context.Context, triggerID uuid.UUID, from, to, interval string, filter map[string]interface{}) (*port.StatsResult, error) {
	if err := validatePublicFilter(filter); err != nil {
		return nil, err
	}

	// Verify trigger exists and is public
	trigger, err := s.triggerRepo.GetPublicByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Build query
	query := port.StatsQuery{
		TriggerID: triggerID,
		From:      from,
		To:        to,
		Interval:  interval,
		Filter:    filter,
	}

	// Get stats
	return s.getStats(ctx, query)
}

// GetGeo returns event counts grouped by country and city for a trigger (authenticated)
func (s *EventService) GetGeo(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, from, to string, filter map[string]interface{}) (*port.GeoStatsResult, error) {
	// Verify trigger exists
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "stats" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, ErrTriggerForbidden
	}

	// A reader whose access comes from public visibility alone is an anonymous one:
	// no filter on server-generated metadata.
	publicOnly := s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	result, err := s.eventRepo.GetGeoStats(ctx, port.GeoQuery{
		TriggerIDs: []uuid.UUID{triggerID},
		From:       from,
		To:         to,
		Filter:     filter,
	})
	if err != nil {
		if errors.Is(err, port.ErrInvalidTimeRange) {
			return nil, ErrInvalidTimeRange
		}
		return nil, fmt.Errorf("failed to get geo stats: %w", err)
	}

	return result, nil
}

// GetGeoPublic returns event counts grouped by country and city for a public trigger
func (s *EventService) GetGeoPublic(ctx context.Context, triggerID uuid.UUID, from, to string, filter map[string]interface{}) (*port.GeoStatsResult, error) {
	if err := validatePublicFilter(filter); err != nil {
		return nil, err
	}

	// Verify trigger exists and is public
	trigger, err := s.triggerRepo.GetPublicByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	result, err := s.eventRepo.GetGeoStats(ctx, port.GeoQuery{
		TriggerIDs: []uuid.UUID{triggerID},
		From:       from,
		To:         to,
		Filter:     filter,
	})
	if err != nil {
		if errors.Is(err, port.ErrInvalidTimeRange) {
			return nil, ErrInvalidTimeRange
		}
		return nil, fmt.Errorf("failed to get geo stats: %w", err)
	}

	return result, nil
}

// GetEvents returns a paginated list of events for a trigger (authenticated). A
// public-only reader has the window of GetEventsPublic, see boundPublicEvents.
func (s *EventService) GetEvents(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, from, to string, filter map[string]interface{}, sortOrder string, limit int, cursor *domain.EventCursor) (*port.EventsResult, error) {
	// Verify trigger exists
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "stats" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, ErrTriggerForbidden
	}

	// A reader whose access comes from public visibility alone is an anonymous one:
	// no filter on server-generated metadata.
	publicOnly := s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	// Build query
	query := port.EventsQuery{
		TriggerID: triggerID,
		From:      from,
		To:        to,
		Filter:    filter,
		SortOrder: sortOrder,
		Limit:     limit,
		Cursor:    cursor,
	}

	if publicOnly {
		bounded, empty, err := boundPublicEvents(query)
		if err != nil {
			return nil, err
		}
		if empty {
			return &port.EventsResult{TriggerID: triggerID, Events: []*domain.Event{}}, nil
		}
		query = bounded
	}

	// Get events
	result, err := s.eventRepo.GetEvents(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get events: %w", err)
	}

	if publicOnly {
		result = stripEventsResult(result)
	}

	return result, nil
}

// GetEventsPublic returns a paginated list of events for a public trigger. It only
// reads the last MaxScopedMetadataLookback (30 days) before now: an older from, and an
// older ascending cursor, are moved up to that bound, and a window that ends before it
// is an empty page. The handler defaults an absent from to now-1h.
func (s *EventService) GetEventsPublic(ctx context.Context, triggerID uuid.UUID, from, to string, filter map[string]interface{}, sortOrder string, limit int, cursor *domain.EventCursor) (*port.EventsResult, error) {
	if err := validatePublicFilter(filter); err != nil {
		return nil, err
	}

	// Verify trigger exists and is public
	trigger, err := s.triggerRepo.GetPublicByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Build query
	query := port.EventsQuery{
		TriggerID: triggerID,
		From:      from,
		To:        to,
		Filter:    filter,
		SortOrder: sortOrder,
		Limit:     limit,
		Cursor:    cursor,
	}

	query, empty, err := boundPublicEvents(query)
	if err != nil {
		return nil, err
	}
	if empty {
		return &port.EventsResult{TriggerID: triggerID, Events: []*domain.Event{}}, nil
	}

	// Get events
	result, err := s.eventRepo.GetEvents(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get events: %w", err)
	}

	// Anonymous callers must never see server-generated metadata (_source_ip, _user_agent, _geo_*).
	return stripEventsResult(result), nil
}

// boundPublicEvents keeps an events query inside what an anonymous visitor reads,
// the last MaxScopedMetadataLookback (30 days) before now: an older from, and an
// older ascending cursor, are moved up to that bound. empty is true when the window
// ends before it: there is nothing to query. An absent from parses as now, so it is
// moved to the bound too, never left open.
func boundPublicEvents(query port.EventsQuery) (bounded port.EventsQuery, empty bool, err error) {
	fromTime, toTime, err := port.ParseTimeRange(query.From, query.To)
	if err != nil {
		return query, false, ErrInvalidTimeRange
	}
	oldest := time.Now().Add(-MaxScopedMetadataLookback)
	if toTime.Before(oldest) {
		return query, true, nil
	}
	if query.From == "" || fromTime.Before(oldest) {
		query.From = oldest.UTC().Format(time.RFC3339Nano)
	}
	// The repository makes an ascending cursor the start of the window.
	if query.SortOrder == "asc" && query.Cursor != nil && query.Cursor.Time.Before(oldest) {
		id := int64(0)
		query.Cursor = &domain.EventCursor{Time: oldest, ID: &id}
	}
	return query, false, nil
}

// limitedIDs returns the triggers of ids that are in limited (see ResolvedScope.Limited).
func limitedIDs(ids []uuid.UUID, limited map[uuid.UUID]bool) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range ids {
		if limited[id] {
			out = append(out, id)
		}
	}
	return out
}

// scopeBound is how the age bound of boundPublicEvents applies to an aggregate over
// several triggers.
type scopeBound struct {
	// from is the start of the window, raised when every trigger is limited.
	from time.Time
	// ids are the limited triggers of a mixed scope, whose rows older than since the
	// query leaves out.
	ids   []uuid.UUID
	since time.Time
	// empty is true when every trigger is limited and the window ends before the bound.
	empty bool
}

// mixedBoundGrace lets a mixed scope take a window of exactly 30 days as recent: its
// from is computed before the bound is, so it always falls just short of it.
const mixedBoundGrace = time.Minute

// boundScope bounds a read of [from, to] over the triggers ids, the limited ones alone.
// In a mixed scope a window starting after the bound, or at most mixedBoundGrace before
// it, gets no condition on the rows, which would turn off the hourly aggregate. An
// absent from keeps it.
func boundScope(ids []uuid.UUID, limited map[uuid.UUID]bool, from, to time.Time, absentFrom bool) scopeBound {
	out := scopeBound{from: from}
	bounded := limitedIDs(ids, limited)
	if len(bounded) == 0 {
		return out
	}
	since := time.Now().Add(-MaxScopedMetadataLookback)
	switch {
	case len(bounded) < len(ids):
		if absentFrom || from.Before(since.Add(-mixedBoundGrace)) {
			out.ids, out.since = bounded, since
		}
	case to.Before(since):
		out.empty = true
	case from.Before(since):
		out.from = since
	}
	return out
}

// stripEventsResult returns a copy of result without server-generated metadata keys
// (_source_ip, _user_agent, _geo_*), so the repository-owned result stays untouched.
func stripEventsResult(result *port.EventsResult) *port.EventsResult {
	sanitizedEvents := make([]*domain.Event, len(result.Events))
	for i, event := range result.Events {
		sanitizedEvents[i] = stripEvent(event)
	}

	return &port.EventsResult{
		TriggerID:  result.TriggerID,
		Events:     sanitizedEvents,
		NextCursor: result.NextCursor,
		HasMore:    result.HasMore,
	}
}

// stripEvent returns a copy of event without server-generated metadata keys.
func stripEvent(event *domain.Event) *domain.Event {
	sanitized := *event
	sanitized.Metadata = domain.StripSystemMetadataJSON(event.Metadata)
	return &sanitized
}

// IngestBatch adds multiple events to the buffer for an authenticated request
// Returns the number of events that were successfully pushed to the buffer
func (s *EventService) IngestBatch(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, events []json.RawMessage, authType domain.AuthType, opts IngestOptions) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}

	// Get trigger to verify it exists and get account info
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return 0, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return 0, ErrTriggerNotFound
	}

	// Check if trigger allows batch events
	if !trigger.AllowsBatchEvents() {
		return 0, ErrBatchNotAllowed
	}

	// Verify caller owns this trigger or has "hit" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionHit) {
		return 0, ErrTriggerForbidden
	}

	// Resolve owner plan (for expiry calculation)
	ownerPlan, err := s.resolveOwnerPlan(ctx, trigger)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve owner plan: %w", err)
	}

	// Apply trigger-specific batch size limit
	effectiveLimit := trigger.GetEffectiveMaxBatchSize(MaxBatchSize)
	if len(events) > effectiveLimit {
		events = events[:effectiveLimit]
	}

	// Same quota and truncation as the public batch for a public-only caller.
	allowedByQuota := len(events)
	if s.consumesPublicQuota(ctx, accountID, trigger) {
		allowedByQuota, err = s.reservePublicQuotaN(ctx, triggerID, len(events))
		if err != nil {
			return 0, err
		}
	}

	// Process events
	accepted := 0
	pushErr := ErrBufferFull // reported when nothing was accepted
	for i, metadata := range events {
		if i >= allowedByQuota {
			break
		}

		// Merge default metadata with user metadata
		defaults := defaultMetadata(opts)

		mergedMetadata, err := domain.MergeMetadata(defaults, metadata)
		if err != nil {
			// Skip invalid metadata, continue with others
			continue
		}

		// Skip metadata that exceeds service-level size limit
		if len(mergedMetadata) > MaxMetadataSize {
			continue
		}

		// Create event with source account ID and auth type for SSE broadcast
		event := s.newEvent(triggerID, mergedMetadata, ownerPlan, &accountID, authType)
		event.SourceClientID = sourceClientID(authType, opts)

		// Push to buffer
		if err := s.buffer.Push(event); err != nil {
			// Buffer full or shutting down, stop processing
			pushErr = err
			break
		}

		accepted++
		telemetry.RecordEventIngested()
	}

	if accepted == 0 && len(events) > 0 {
		return 0, pushErr
	}

	return accepted, nil
}

// IngestPublicBatch adds multiple events to the buffer for a public trigger
// Returns the number of events that were successfully pushed to the buffer
func (s *EventService) IngestPublicBatch(ctx context.Context, triggerID uuid.UUID, events []json.RawMessage, opts IngestOptions) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}

	// Get trigger to verify it exists and is public with events enabled
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return 0, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return 0, ErrTriggerNotFound
	}

	// Check if trigger allows batch events
	if !trigger.AllowsBatchEvents() {
		return 0, ErrBatchNotAllowed
	}

	// Verify trigger allows public events
	if !trigger.CanAcceptPublicEvents() {
		return 0, ErrPublicEventsNotAllowed
	}

	// Apply trigger-specific batch size limit
	effectiveLimit := trigger.GetEffectiveMaxBatchSize(MaxBatchSize)
	if len(events) > effectiveLimit {
		events = events[:effectiveLimit]
	}

	// Check quota and reserve slots (if quotaRepo is configured)
	allowedByQuota, err := s.reservePublicQuotaN(ctx, triggerID, len(events))
	if err != nil {
		return 0, err
	}

	// Resolve owner plan (for expiry calculation)
	ownerPlan, err := s.resolveOwnerPlan(ctx, trigger)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve owner plan: %w", err)
	}

	// Process events (up to allowedByQuota)
	accepted := 0
	pushErr := ErrBufferFull // reported when nothing was accepted
	for i, metadata := range events {
		if i >= allowedByQuota {
			break
		}

		// Merge default metadata with user metadata
		defaults := defaultMetadata(opts)

		mergedMetadata, err := domain.MergeMetadata(defaults, metadata)
		if err != nil {
			// Skip invalid metadata, continue with others
			continue
		}

		// Skip metadata that exceeds service-level size limit
		if len(mergedMetadata) > MaxMetadataSize {
			continue
		}

		// Create event (no source account ID or auth type for public events)
		event := s.newEvent(triggerID, mergedMetadata, ownerPlan, nil, "")

		// Push to buffer
		if err := s.buffer.Push(event); err != nil {
			// Buffer full or shutting down, stop processing
			pushErr = err
			break
		}

		accepted++
		telemetry.RecordEventIngested()
	}

	if accepted == 0 && len(events) > 0 {
		return 0, pushErr
	}

	return accepted, nil
}

// IngestPublicBySlug adds a public event to a trigger identified by its slug
// This is a convenience method that looks up the trigger by slug first
func (s *EventService) IngestPublicBySlug(ctx context.Context, slug string, metadata json.RawMessage, opts IngestOptions) error {
	// Get trigger by slug
	trigger, err := s.triggerRepo.GetPublicBySlug(ctx, slug)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return ErrTriggerNotFound
	}

	slog.Debug("IngestPublicBySlug resolved slug to trigger",
		"slug", slug,
		"trigger_id", trigger.ID,
		"trigger_name", trigger.Name,
	)

	// Delegate to IngestPublic with the found trigger ID
	return s.IngestPublic(ctx, trigger.ID, metadata, opts)
}

// IngestPublicBatchBySlug adds multiple public events to a trigger identified by its slug
// This is a convenience method that looks up the trigger by slug first
func (s *EventService) IngestPublicBatchBySlug(ctx context.Context, slug string, events []json.RawMessage, opts IngestOptions) (int, error) {
	// Get trigger by slug
	trigger, err := s.triggerRepo.GetPublicBySlug(ctx, slug)
	if err != nil {
		return 0, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return 0, ErrTriggerNotFound
	}

	// Delegate to IngestPublicBatch with the found trigger ID
	return s.IngestPublicBatch(ctx, trigger.ID, events, opts)
}

// GetMetadataSchema returns discovered metadata fields and their types for a trigger's
// events (authenticated). publicOnly tells the caller reads them like an anonymous
// visitor: no server field, and the response must not carry the field stats.
func (s *EventService) GetMetadataSchema(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID) (fields []port.MetadataField, total int64, publicOnly bool, err error) {
	// Verify trigger exists
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, 0, false, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, 0, false, ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "stats" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, 0, false, ErrTriggerForbidden
	}

	// Get metadata schema from repository
	fields, total, err = s.eventRepo.GetMetadataSchemaWithStats(ctx, triggerID)
	if err != nil {
		return nil, 0, false, fmt.Errorf("failed to get metadata schema: %w", err)
	}

	publicOnly = s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		fields = dropSystemFields(fields)
	}

	return fields, total, publicOnly, nil
}

// GetMetadataSchemaPublic returns discovered metadata fields and their types for a public trigger's events
func (s *EventService) GetMetadataSchemaPublic(ctx context.Context, triggerID uuid.UUID) ([]port.MetadataField, int64, error) {
	// Verify trigger exists and is public
	trigger, err := s.triggerRepo.GetPublicByID(ctx, triggerID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, 0, ErrTriggerNotFound
	}

	// No stats: anonymous callers must not learn the cardinality of the data.
	fields, total, err := s.eventRepo.GetMetadataSchema(ctx, triggerID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get metadata schema: %w", err)
	}

	// Anonymous callers must not learn the names of server-generated fields
	// (_source_ip, _user_agent, _geo_*): their presence is an attribution oracle.
	return dropSystemFields(fields), total, nil
}

// dropSystemFields returns fields without the server-generated ("_"-prefixed) ones.
func dropSystemFields(fields []port.MetadataField) []port.MetadataField {
	publicFields := make([]port.MetadataField, 0, len(fields))
	for _, field := range fields {
		if domain.IsSystemMetadataKey(field.Key) {
			continue
		}
		publicFields = append(publicFields, field)
	}
	return publicFields
}

// canAccessTrigger checks if an account can perform an action on a trigger.
// Uses AuthorizationService when available (handles tenant membership, access grants, etc.).
// Falls back to IsDirectOwner + manual triggerAccessRepo check for backward compatibility.
func (s *EventService) canAccessTrigger(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, action domain.Action) bool {
	if s.authzService != nil {
		subject := &AuthSubject{
			Type:      "account",
			AccountID: accountID,
		}
		canAccess, err := s.authzService.CanAccessTrigger(ctx, subject, triggerID, action)
		if err != nil {
			slog.Debug("canAccessTrigger authorization check failed", "error", err, "account_id", accountID, "trigger_id", triggerID, "action", action)
			return false
		}
		return canAccess
	}

	// Fallback: direct ownership check + manual triggerAccessRepo check
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil || trigger == nil {
		return false
	}

	if trigger.IsDirectOwner(accountID) {
		return true
	}

	if s.triggerAccessRepo != nil {
		var permission string
		switch action {
		case domain.ActionHit:
			permission = domain.PermissionHit
		default:
			// Stats, Read, etc. all use read-level check for fallback
			permission = domain.PermissionStats
		}
		hasAccess, err := s.triggerAccessRepo.CheckPermission(ctx, triggerID, domain.SubjectTypeAccount, accountID, permission)
		if err == nil && hasAccess {
			return true
		}
	}

	return false
}

// isPublicOnlyReader reports whether the caller reads the trigger through its public
// visibility alone: not owner, tenant member nor grantee. Call it after the access
// check. It fails closed: a failed lookup is public-only (see
// AuthorizationService.HasPrivilegedAccess). Without an AuthorizationService there
// is no public path.
func (s *EventService) isPublicOnlyReader(ctx context.Context, accountID uuid.UUID, trigger *domain.Trigger) bool {
	if s.authzService == nil {
		return false
	}
	return !s.authzService.HasPrivilegedAccess(ctx, &AuthSubject{Type: "account", AccountID: accountID}, trigger, domain.ActionStats)
}

// MaxExportRange is the widest time range a single CSV export may cover.
const MaxExportRange = 31 * 24 * time.Hour

// ExportTimeout bounds the duration of one export. Fiber has no write timeout,
// so without it a client that stops reading would pin a DB connection forever.
const ExportTimeout = 5 * time.Minute

// MaxConcurrentExports is the number of exports one account may run at once
// (per API instance), so a few slow exports cannot exhaust the DB pool.
const MaxConcurrentExports = 2

// exportLimiter counts running exports per account. The zero value is ready to use.
type exportLimiter struct {
	mu     sync.Mutex
	active map[uuid.UUID]int
}

func (l *exportLimiter) acquire(accountID uuid.UUID) bool {
	return l.acquireUpTo(accountID, MaxConcurrentExports)
}

func (l *exportLimiter) acquireUpTo(accountID uuid.UUID, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active == nil {
		l.active = make(map[uuid.UUID]int)
	}
	if l.active[accountID] >= max {
		return false
	}
	l.active[accountID]++
	return true
}

func (l *exportLimiter) release(accountID uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active[accountID] <= 1 {
		delete(l.active, accountID)
		return
	}
	l.active[accountID]--
}

// EventsExport is a validated export ready to be streamed. It carries what the
// caller needs to build response headers before the first row is written.
// Stream or Close must be called to release the account's export slot.
type EventsExport struct {
	TriggerName string
	From        time.Time
	To          time.Time

	repo      port.EventRepository
	query     port.EventsQuery
	limiter   *exportLimiter
	accountID uuid.UUID
	// stripSystem hides server-generated metadata from a public-only reader.
	stripSystem bool
	// empty is a range the reader may see nothing of: no query runs.
	empty bool
	once  sync.Once
}

// Close releases the export slot. It is idempotent and also run by Stream.
func (e *EventsExport) Close() {
	e.once.Do(func() { e.limiter.release(e.accountID) })
}

// Stream calls fn for every event in the export range, oldest first. It runs
// under ExportTimeout and a cancellable context: any error from fn cancels the
// query instead of letting the database finish the scan.
func (e *EventsExport) Stream(ctx context.Context, fn func(*domain.Event) error) error {
	defer e.Close()
	if e.empty {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, ExportTimeout)
	defer cancel()
	if err := e.repo.ExportEvents(ctx, e.query, func(event *domain.Event) error {
		if e.stripSystem {
			event = stripEvent(event)
		}
		return fn(event)
	}); err != nil {
		return fmt.Errorf("event.ExportEvents: %w", err)
	}
	return nil
}

// PrepareEventsExport checks access and bounds for a CSV export of a trigger's
// events. Everything that can fail with a client error fails here, before any
// byte is streamed.
func (s *EventService) PrepareEventsExport(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, from, to string, filter map[string]interface{}) (*EventsExport, error) {
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, ErrTriggerForbidden
	}

	// A reader whose access comes from public visibility alone is an anonymous one:
	// no filter on server-generated metadata.
	publicOnly := s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	fromTime, toTime, err := port.ParseTimeRange(from, to)
	if err != nil {
		return nil, ErrInvalidTimeRange
	}
	if toTime.Before(fromTime) {
		return nil, ErrInvalidTimeRange
	}
	if toTime.Sub(fromTime) > MaxExportRange {
		return nil, ErrExportRangeTooLarge
	}

	// Absolute bounds so the repository queries exactly the range validated here.
	query := port.EventsQuery{
		TriggerID: triggerID,
		From:      fromTime.UTC().Format(time.RFC3339Nano),
		To:        toTime.UTC().Format(time.RFC3339Nano),
		Filter:    filter,
	}
	// A public-only reader has the window of an anonymous one. A range entirely
	// older than it exports the header alone.
	empty := false
	if publicOnly {
		if query, empty, err = boundPublicEvents(query); err != nil {
			return nil, err
		}
		if !empty {
			if fromTime, _, err = port.ParseTimeRange(query.From, query.To); err != nil {
				return nil, ErrInvalidTimeRange
			}
		}
	}

	if !s.exports.acquire(accountID) {
		return nil, ErrTooManyExports
	}

	return &EventsExport{
		TriggerName: trigger.Name,
		From:        fromTime,
		To:          toTime,
		repo:        s.eventRepo,
		limiter:     &s.exports,
		accountID:   accountID,
		stripSystem: publicOnly,
		empty:       empty,
		query:       query,
	}, nil
}

// DefaultFacetLimit and MaxFacetLimit bound the number of top values of a facet.
const (
	DefaultFacetLimit = 5
	MaxFacetLimit     = 50
)

// MaxFacetFieldLength is the maximum length, in characters, of a facet field name.
const MaxFacetFieldLength = 128

// ErrInvalidFacetField rejects a facet field that is malformed or reserved
// without being exposed by the trigger's metadata schema.
var ErrInvalidFacetField = errors.New("invalid facet field")

// facetTopLimit is the one place the top-values bound lives: nil or negative
// means the default, above the maximum is capped, 0 skips the top values.
func facetTopLimit(limit *int) int {
	if limit != nil && *limit >= 0 {
		return min(*limit, MaxFacetLimit)
	}
	return DefaultFacetLimit
}

// GetMetadataFacets returns the top values, coverage and numeric range of one
// metadata field over all the events of a trigger (authenticated).
func (s *EventService) GetMetadataFacets(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, field, from, to string, filter map[string]interface{}, limit *int) (*port.FacetResult, error) {
	if !validFacetField(field) {
		return nil, ErrInvalidFacetField
	}

	topLimit := facetTopLimit(limit)

	// Verify trigger exists
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}

	// Verify caller owns this trigger or has "stats" permission via sharing
	if !s.canAccessTrigger(ctx, accountID, triggerID, domain.ActionStats) {
		return nil, ErrTriggerForbidden
	}

	// A reader whose access comes from public visibility alone is an anonymous one:
	// no filter on server-generated metadata.
	publicOnly := s.isPublicOnlyReader(ctx, accountID, trigger)
	if publicOnly {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	// A public-only reader never gets one: the schema hides them from it.
	if publicOnly && domain.IsSystemMetadataKey(field) {
		return nil, ErrInvalidFacetField
	}

	// Server-injected keys ("_"-prefixed) are readable only when the schema
	// endpoint already exposes them for this trigger.
	if domain.IsSystemMetadataKey(field) {
		fields, _, err := s.eventRepo.GetMetadataSchema(ctx, triggerID)
		if err != nil {
			return nil, fmt.Errorf("failed to get metadata schema: %w", err)
		}
		exposed := false
		for _, f := range fields {
			if f.Key == field {
				exposed = true
				break
			}
		}
		if !exposed {
			return nil, ErrInvalidFacetField
		}
	}

	// A public-only reader has the window of an anonymous one.
	if publicOnly {
		bounded, empty, err := boundPublicEvents(port.EventsQuery{From: from, To: to})
		if err != nil {
			return nil, err
		}
		if empty {
			fromTime, toTime, err := port.ParseTimeRange(from, to)
			if err != nil {
				return nil, ErrInvalidTimeRange
			}
			// The width clamp of a non-empty answer.
			if toTime.Sub(fromTime) > MaxScopedMetadataLookback {
				fromTime = toTime.Add(-MaxScopedMetadataLookback)
			}
			return &port.FacetResult{From: fromTime, To: toTime, Top: []port.FacetValue{}}, nil
		}
		from = bounded.From
	}

	result, err := s.eventRepo.GetMetadataFacets(ctx, port.FacetQuery{
		TriggerID: triggerID,
		Field:     field,
		From:      from,
		To:        to,
		Filter:    filter,
		Limit:     topLimit,
	})
	if err != nil {
		if errors.Is(err, port.ErrInvalidTimeRange) {
			return nil, ErrInvalidTimeRange
		}
		return nil, fmt.Errorf("failed to get metadata facets: %w", err)
	}

	return result, nil
}

// validFacetField accepts non-empty names of at most MaxFacetFieldLength
// characters made of valid UTF-8 without control characters.
func validFacetField(field string) bool {
	if field == "" || !utf8.ValidString(field) || utf8.RuneCountInString(field) > MaxFacetFieldLength {
		return false
	}
	for _, r := range field {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Bounds of the multi-trigger event listing (GET /events).
const (
	// DefaultScopedEventsLimit and MaxScopedEventsLimit bound one page.
	DefaultScopedEventsLimit = 100
	MaxScopedEventsLimit     = 200
	// MaxScopedEventsLookback is the widest window one call reads: a wider range is
	// clamped to its last 30 days (like the facets and the geo aggregation), so an
	// unbounded `from` cannot force a scan of the whole table.
	MaxScopedEventsLookback = 30 * 24 * time.Hour
	// ScopedEventsTimeout bounds one call, resolution and query. The context
	// deadline makes the driver cancel the running statement on the server.
	ScopedEventsTimeout = 10 * time.Second
	// MaxConcurrentScopedEvents is the number of listings one account may run at
	// once (per API instance).
	MaxConcurrentScopedEvents = 4
)

// ScopedEvents is one page of the events of a scope of triggers.
type ScopedEvents struct {
	Events     []*domain.Event
	NextCursor *domain.EventCursor
	HasMore    bool
	// SkippedTriggerIDs are the requested trigger_ids that were missing or denied.
	SkippedTriggerIDs []uuid.UUID
	// Truncated is true when the scope held more readable triggers than the cap.
	Truncated bool
}

// WithScopeResolver sets the resolver GetScopedEvents needs.
func (s *EventService) WithScopeResolver(resolver *ScopeResolver) *EventService {
	s.scopeResolver = resolver
	return s
}

// GetScopedEvents returns a page of the events of every trigger of a scope the
// subject may read the data of, in one global (time, id) order. Triggers the
// subject cannot read are left out (see ScopeResolver). The window is bounded to
// MaxScopedEventsLookback and the call to ScopedEventsTimeout.
func (s *EventService) GetScopedEvents(ctx context.Context, subject *AuthSubject, spec ScopeSpec, from, to string, filter map[string]interface{}, sortOrder string, limit int, cursor *domain.EventCursor) (*ScopedEvents, error) {
	if s.scopeResolver == nil {
		return nil, errors.New("event.GetScopedEvents: scope resolver not configured")
	}
	fromTime, toTime, err := port.ParseTimeRange(from, to)
	if err != nil || toTime.Before(fromTime) {
		return nil, ErrInvalidTimeRange
	}
	if toTime.Sub(fromTime) > MaxScopedEventsLookback {
		fromTime = toTime.Add(-MaxScopedEventsLookback)
	}
	if limit <= 0 {
		limit = DefaultScopedEventsLimit
	}
	limit = min(limit, MaxScopedEventsLimit)
	cursor = clampScopedCursor(cursor, toTime, sortOrder == "asc")

	if !s.scopedListings.acquireUpTo(subject.AccountID, MaxConcurrentScopedEvents) {
		return nil, ErrTooManyScopedEvents
	}
	defer s.scopedListings.release(subject.AccountID)

	ctx, cancel := context.WithTimeout(ctx, ScopedEventsTimeout)
	defer cancel()

	resolved, err := s.scopeResolver.Resolve(ctx, subject, spec)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedEventsTimeout
		}
		return nil, fmt.Errorf("event.GetScopedEvents: %w", err)
	}

	result := &ScopedEvents{
		Events:            []*domain.Event{},
		SkippedTriggerIDs: resolved.SkippedTriggerIDs,
		Truncated:         resolved.Truncated,
	}
	if len(resolved.Triggers) == 0 {
		return result, nil
	}

	// Triggers read through their public visibility alone follow the anonymous
	// rules: server-generated metadata is stripped from their events, and a filter
	// on such keys is refused for the whole call (it would be an oracle on a
	// visitor's IP / user agent / location of any public trigger in the scope).
	if len(resolved.PublicOnly) > 0 {
		if err := validatePublicFilter(filter); err != nil {
			return nil, err
		}
	}

	triggerIDs := make([]uuid.UUID, len(resolved.Triggers))
	for i, t := range resolved.Triggers {
		triggerIDs[i] = t.ID
	}
	query := port.EventsQuery{
		TriggerIDs: triggerIDs,
		// Absolute bounds so the repository queries exactly the window validated here.
		From:      fromTime.UTC().Format(time.RFC3339Nano),
		To:        toTime.UTC().Format(time.RFC3339Nano),
		Filter:    filter,
		SortOrder: sortOrder,
		Limit:     limit,
		Cursor:    cursor,
	}
	// The triggers read through their public visibility alone are bounded to what
	// an anonymous visitor reads; the others keep the whole window. When they are all
	// bounded the window itself is moved, so that no older row is scanned.
	if bounded := limitedIDs(triggerIDs, resolved.Limited); len(bounded) == len(triggerIDs) {
		var empty bool
		if query, empty, err = boundPublicEvents(query); err != nil {
			return nil, err
		}
		if empty {
			return result, nil
		}
	} else if len(bounded) > 0 {
		query.BoundedTriggerIDs = bounded
		query.BoundedSince = time.Now().Add(-MaxScopedMetadataLookback)
	}
	page, err := s.eventRepo.GetEvents(ctx, query)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedEventsTimeout
		}
		return nil, fmt.Errorf("event.GetScopedEvents: %w", err)
	}
	result.Events = page.Events
	if len(resolved.PublicOnly) > 0 {
		// Copies: the repository-owned page stays untouched.
		result.Events = make([]*domain.Event, len(page.Events))
		for i, event := range page.Events {
			if !resolved.PublicOnly[event.TriggerID] {
				result.Events[i] = event
				continue
			}
			sanitized := *event
			sanitized.Metadata = domain.StripSystemMetadataJSON(event.Metadata)
			result.Events[i] = &sanitized
		}
	}
	result.NextCursor = page.NextCursor
	result.HasMore = page.HasMore
	return result, nil
}

// clampScopedCursor brings a client-supplied cursor back into the window the
// listing may read. The repository makes the cursor the start of the window (see
// cursorWindow), so an old ascending cursor would bypass MaxScopedEventsLookback
// and a future descending one would read past `to`. Ascending, a cursor older than
// to-30d becomes (to-30d, id 0); descending, one newer than to becomes
// (to, max id). Both then page exactly like a request without cursor. A cursor
// inside the window is returned untouched.
func clampScopedCursor(cursor *domain.EventCursor, to time.Time, asc bool) *domain.EventCursor {
	if cursor == nil {
		return nil
	}
	if asc {
		if floor := to.Add(-MaxScopedEventsLookback); cursor.Time.Before(floor) {
			id := int64(0)
			return &domain.EventCursor{Time: floor, ID: &id}
		}
		return cursor
	}
	if cursor.Time.After(to) {
		id := int64(math.MaxInt64)
		return &domain.EventCursor{Time: to, ID: &id}
	}
	return cursor
}
