package port

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// ErrInvalidTimeRange is returned when a from/to query value cannot be parsed.
var ErrInvalidTimeRange = errors.New("invalid time range")

// ErrSharedTenantOwned is returned by AccountRepository.RequestDeletion when the
// account owns a tenant that still has other members. Deleting the account
// would silently destroy their workspace, so the deletion is refused.
// ErrInvitationUnavailable is returned by the invitation MarkUsed methods when the
// invitation was already used (or has expired) at the time of the atomic claim.
var ErrInvitationUnavailable = errors.New("invitation already used or expired")

// ErrInvitationNotFound is returned by TriggerInvitationRepository.Delete when no
// invitation with that ID exists on the given trigger.
var ErrInvitationNotFound = errors.New("invitation not found")

// ErrTriggerSlugTaken is returned by TriggerRepository.Create and Update when the
// slug violates the global unique index (idx_triggers_slug_unique), whoever owns
// the existing slug.
var ErrTriggerSlugTaken = errors.New("trigger slug already taken")

// ErrTriggerNameTaken is returned by TriggerRepository.Create and Update when the
// name violates the per-owner unique index (uq_triggers_owner_name), typically a
// concurrent create or rename that slipped past the service pre-check.
var ErrTriggerNameTaken = errors.New("trigger name already taken")

// ErrTriggerStale is returned by TriggerRepository.UpdateIfUnmodified when the stored
// updated_at no longer matches the version the caller read (or the row is gone).
var ErrTriggerStale = errors.New("trigger was modified since it was read")

// ErrUsernameTaken is returned by AccountRepository.Create, CreateBootstrap, and
// SetCredentials when the username violates idx_accounts_username_lower.
var ErrUsernameTaken = errors.New("username already taken")

// ErrEmailTaken is returned by AccountRepository.Create, CreateBootstrap, and
// SetCredentials when the email violates idx_accounts_email_lower.
var ErrEmailTaken = errors.New("email already taken")

// ErrIdentityTaken is returned by AuthIdentityRepository.Create and
// CreateAccountWithIdentity when (provider, subject) is already linked to an account.
var ErrIdentityTaken = errors.New("identity already linked to an account")

// ErrProviderAlreadyLinked is returned by AuthIdentityRepository.Create and
// CreateAccountWithIdentity when the account already has an identity for the provider.
var ErrProviderAlreadyLinked = errors.New("account already has an identity for this provider")

// ErrLastLoginMethod is returned by AuthIdentityRepository.DeleteGuarded when the
// delete would leave a password-less account without a usable login method.
var ErrLastLoginMethod = errors.New("last login method")

// ErrIdentityNotFound is returned by AuthIdentityRepository.DeleteGuarded when the
// account has no identity for the provider.
var ErrIdentityNotFound = errors.New("identity not found")

var ErrSharedTenantOwned = errors.New("account owns a tenant with other members")

// TransferNameConflictError reports that moving a tenant's triggers to its owner
// collides with triggers the owner already has under the same names
// (uq_triggers_owner_name). Names lists the colliding trigger names.
type TransferNameConflictError struct {
	Names []string
}

func (e *TransferNameConflictError) Error() string {
	return "trigger names already used by the owner: " + strings.Join(e.Names, ", ")
}

// AccountRepository defines the interface for account persistence
type AccountRepository interface {
	Create(ctx context.Context, account *domain.Account) error
	// CreateBootstrap is Create for a registration: when no account exists yet
	// the account is stored with the admin plan (account.Plan is updated to
	// match), so the first account of an empty instance is its admin. Concurrent
	// calls on an empty instance yield exactly one admin.
	CreateBootstrap(ctx context.Context, account *domain.Account) error
	// HasAccountOnPlans reports whether at least one account is on one of the
	// given plans. The reserved system account (nil UUID) never counts.
	HasAccountOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Account, error)
	GetByUsername(ctx context.Context, username string) (*domain.Account, error)
	GetByEmail(ctx context.Context, email string) (*domain.Account, error)
	GetAll(ctx context.Context) ([]*domain.Account, error)
	UpdatePlan(ctx context.Context, id uuid.UUID, plan domain.PlanTier) error
	UpdatePasswordHash(ctx context.Context, id uuid.UUID, hash string) error
	// SetFirstPasswordHash sets the hash only while the account has none. It reports
	// false, and changes nothing, when a password is already set.
	SetFirstPasswordHash(ctx context.Context, id uuid.UUID, hash string) (bool, error)
	SetCredentials(ctx context.Context, id uuid.UUID, username, email, passwordHash string) error
	// UpdateDisplayName sets the display name of an account, nil clears it.
	UpdateDisplayName(ctx context.Context, id uuid.UUID, name *string) error
	// GetDisplayNames returns the display name of each given account that has
	// one. Accounts without a name are absent from the map.
	GetDisplayNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	// UpdateUsername sets the username of an account. It returns ErrUsernameTaken when
	// another account has it (case-insensitive).
	UpdateUsername(ctx context.Context, id uuid.UUID, username string) error
	// EmailExists reports whether an account has the email (case-insensitive).
	EmailExists(ctx context.Context, email string) (bool, error)
	// UsernameExists reports whether an account has the username (case-insensitive).
	UsernameExists(ctx context.Context, username string) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
	// RequestDeletion marks the account as being deleted and cuts its access (refresh
	// tokens, sessions, API keys) in one short transaction. It returns
	// ErrSharedTenantOwned, changing nothing, when the account owns a tenant that
	// still has other members. Calling it again is harmless.
	RequestDeletion(ctx context.Context, id uuid.UUID) error
	// ListPendingDeletion returns the accounts awaiting their purge, oldest first.
	ListPendingDeletion(ctx context.Context, limit int) ([]uuid.UUID, error)
	// PurgeAccount erases the data of an account pending deletion in short,
	// resumable transactions, then the account itself. It reports false, nil when
	// another instance holds the purge, or when the account is not pending deletion.
	PurgeAccount(ctx context.Context, id uuid.UUID) (bool, error)
}

// AuthIdentityRepository defines the interface for external (OIDC) identity persistence
type AuthIdentityRepository interface {
	// GetByProviderSubject returns nil, nil when the identity is unknown.
	GetByProviderSubject(ctx context.Context, provider, subject string) (*domain.AuthIdentity, error)
	ListByAccount(ctx context.Context, accountID uuid.UUID) ([]domain.AuthIdentity, error)
	// Create returns ErrIdentityTaken or ErrProviderAlreadyLinked on a unique violation.
	Create(ctx context.Context, identity *domain.AuthIdentity) error
	// CreateAccountWithIdentity inserts both rows in one transaction. Besides the
	// identity sentinels it returns ErrUsernameTaken and ErrEmailTaken.
	CreateAccountWithIdentity(ctx context.Context, account *domain.Account, identity *domain.AuthIdentity) error
	// DeleteGuarded locks the account row, counts the account's other identities whose
	// provider is in usableProviders, and deletes the identity only if the account has a
	// password or that count is at least 1. It returns ErrLastLoginMethod otherwise and
	// ErrIdentityNotFound when the account has no identity for the provider.
	DeleteGuarded(ctx context.Context, accountID uuid.UUID, provider string, usableProviders []string) error
}

// RefreshTokenRepository defines the interface for refresh token persistence
type RefreshTokenRepository interface {
	Create(ctx context.Context, token *domain.RefreshToken) error
	GetByHash(ctx context.Context, hash string) (*domain.RefreshToken, error)
	// GetByFamilyGeneration returns the token of a family at a given generation, or
	// nil. Used to find the direct child of a rotated token.
	GetByFamilyGeneration(ctx context.Context, familyID uuid.UUID, generation int) (*domain.RefreshToken, error)
	DeleteByID(ctx context.Context, id uuid.UUID) error
	// DeleteByAccountID deletes every refresh token of the account and returns the
	// families they belonged to, so the access tokens of those families can be
	// denied even when no session row tracks them.
	DeleteByAccountID(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error)
	DeleteExpired(ctx context.Context) (int64, error)

	// Rotation support methods
	// Rotate atomically marks the token rotated and stores its child. It reports
	// false, with nothing stored, when the token was already rotated or revoked:
	// the caller lost a concurrent refresh and must not issue a refresh token.
	Rotate(ctx context.Context, id uuid.UUID, child *domain.RefreshToken) (bool, error)
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	DeleteOldRotated(ctx context.Context) (int64, error)
}

// SessionRepository defines the interface for active session persistence
type SessionRepository interface {
	Create(ctx context.Context, session *domain.Session) error
	// GetByFamilyID returns the session of a refresh token family, or nil. The
	// family is stable across rotations, so this finds a session even when the
	// presented token hash has already moved on.
	GetByFamilyID(ctx context.Context, familyID uuid.UUID) (*domain.Session, error)
	// ListActiveByAccountID returns non-revoked, non-expired sessions, most
	// recently seen first.
	ListActiveByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Session, error)
	// RotateRefreshToken moves the active session owning oldHash onto newHash
	// and refreshes its last_seen_at and expires_at. It reports whether a
	// session matched.
	RotateRefreshToken(ctx context.Context, oldHash, newHash string, expiresAt, lastSeenAt time.Time) (bool, error)
	// Revoke revokes a session owned by accountID and deletes its refresh token
	// in the same transaction, so a revoked device cannot keep rotating. It
	// returns the session, or nil when it does not exist or belongs to another
	// account.
	Revoke(ctx context.Context, id, accountID uuid.UUID) (*domain.Session, error)
	// RevokeByRefreshTokenHash and RevokeByAccountID return the refresh token
	// families of the sessions they revoked, so the access tokens bound to those
	// families (the sid claim) can be denied too.
	RevokeByRefreshTokenHash(ctx context.Context, hash string) ([]uuid.UUID, error)
	RevokeByFamilyID(ctx context.Context, familyID uuid.UUID) error
	RevokeByAccountID(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error)
	// DeleteExpired removes expired sessions and sessions revoked more than a
	// grace period ago, returning the number of deleted rows.
	DeleteExpired(ctx context.Context) (int64, error)
}

// LoginEventRepository defines the interface for the authentication audit log
type LoginEventRepository interface {
	Create(ctx context.Context, event *domain.LoginEvent) error
	// ListByAccountID returns events newest first. A non-nil cursor restricts
	// the result to events strictly before it in (created_at, id) order.
	ListByAccountID(ctx context.Context, accountID uuid.UUID, limit int, cursor *domain.LoginEventCursor) ([]*domain.LoginEvent, error)
	// PruneByAccountID deletes all but the newest keep events for an account
	// and returns the number of deleted rows.
	PruneByAccountID(ctx context.Context, accountID uuid.UUID, keep int) (int64, error)
}

// PublicTriggerFilters for advanced filtering of public triggers
type PublicTriggerFilters struct {
	Tags              []string // Filter by tags (overlap - at least one match)
	AllowPublicEvents *bool    // Filter by allow_public_events
	Search            string   // Search by name (ILIKE %search%)
	Limit             int
	Offset            int
}

// TriggerRepository defines the interface for trigger persistence
type TriggerRepository interface {
	Create(ctx context.Context, trigger *domain.Trigger) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error)
	GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Trigger, error)
	GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, error)
	GetByAccountIDWithQuotas(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, map[uuid.UUID]*domain.PublicEventQuota, error)
	GetByAccountIDWithTags(ctx context.Context, accountID uuid.UUID, tags []string) ([]*domain.Trigger, error)
	GetByAccountIDAndName(ctx context.Context, accountID uuid.UUID, name string) (*domain.Trigger, error)
	GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Trigger, error)
	CountByAccountID(ctx context.Context, accountID uuid.UUID) (int, error)
	// CountByOwner counts triggers owned by the given owner scope (account,
	// tenant, or system). Used for the tenant plan trigger quota.
	CountByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) (int, error)
	Update(ctx context.Context, trigger *domain.Trigger) error
	// UpdateIfUnmodified is Update guarded by optimistic locking: the write only
	// lands when the stored updated_at equals version, otherwise ErrTriggerStale.
	// On success trigger.UpdatedAt holds the new version.
	UpdateIfUnmodified(ctx context.Context, trigger *domain.Trigger, version time.Time) error
	Delete(ctx context.Context, id uuid.UUID) error
	// Owner methods (for account or tenant owned triggers)
	GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Trigger, error)
	GetByOwnerAndGroup(ctx context.Context, ownerType string, ownerID uuid.UUID, groupID uuid.UUID) ([]*domain.Trigger, error)
	// GetByAccessSet returns, in one query, the triggers owned by the account, owned by
	// one of the tenants, or listed in ids, ordered by (created_at, id).
	GetByAccessSet(ctx context.Context, accountID uuid.UUID, tenantIDs []uuid.UUID, ids []uuid.UUID) ([]*domain.Trigger, error)
	// Public trigger methods
	GetPublicByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error)
	ListPublic(ctx context.Context, limit, offset int) ([]*domain.Trigger, error)
	ListPublicFiltered(ctx context.Context, filters PublicTriggerFilters) ([]*domain.Trigger, error)
	CountPublic(ctx context.Context) (int, error)
	CountPublicFiltered(ctx context.Context, filters PublicTriggerFilters) (int, error)
	// ListPublicWithCount returns triggers and total count in a single query (optimized)
	ListPublicWithCount(ctx context.Context, limit, offset int) ([]*domain.Trigger, int, error)
	// ListPublicFilteredWithCount returns filtered triggers and total count in a single query
	ListPublicFilteredWithCount(ctx context.Context, filters PublicTriggerFilters) ([]*domain.Trigger, int, error)
	// Slug-based methods for public trigger access
	// GetPublicBySlug returns a public trigger by its slug (global triggers take precedence)
	GetPublicBySlug(ctx context.Context, slug string) (*domain.Trigger, error)
	// SlugExists checks if a slug exists within the given owner scope
	SlugExists(ctx context.Context, slug string, ownerType string, ownerID uuid.UUID) (bool, error)
}

// PublicEventQuotaRepository defines the interface for public event quota persistence
type PublicEventQuotaRepository interface {
	GetByTriggerID(ctx context.Context, triggerID uuid.UUID) (*domain.PublicEventQuota, error)
	GetByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]*domain.PublicEventQuota, error)
	Upsert(ctx context.Context, quota *domain.PublicEventQuota) error
	// IncrementAndCheck atomically increments counters and checks if quota allows the event
	// Returns true if the event can be accepted, false if quota exceeded
	IncrementAndCheck(ctx context.Context, triggerID uuid.UUID) (bool, error)
	// IncrementByNAndCheck atomically increments counters by n and returns how many were allowed
	// Returns the number of events that fit within quota limits (0 to n)
	IncrementByNAndCheck(ctx context.Context, triggerID uuid.UUID, n int) (int, error)
	Delete(ctx context.Context, triggerID uuid.UUID) error
}

// APIKeyRepository defines the interface for API key persistence
type APIKeyRepository interface {
	Create(ctx context.Context, key *domain.APIKey) error
	GetByID(ctx context.Context, id string) (*domain.APIKey, error)
	GetByHash(ctx context.Context, hash string) (*domain.APIKey, error)
	GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.APIKey, error)
	UpdateLastUsed(ctx context.Context, id string) error
	Delete(ctx context.Context, id string) error
}

// MetadataField represents a discovered metadata field with its inferred type
type MetadataField struct {
	Key  string // Field name
	Type string // Inferred type: "string", "number", "boolean", "array", "object", "null"
	// Present, Distinct and DistinctCapped are only filled by the schema with stats
	// (GetScopedMetadataSchema, GetMetadataSchemaWithStats), over their sampled events:
	// events holding the key, distinct values of the key (at most MaxScopedDistinct),
	// and whether it hit that cap.
	Present        int64
	Distinct       int64
	DistinctCapped bool
}

// EventRepository defines the interface for event persistence
type EventRepository interface {
	BulkInsert(ctx context.Context, events []*domain.Event) error
	GetStats(ctx context.Context, query StatsQuery) (*StatsResult, error)
	// GetEvents returns a paginated list of events for a trigger
	GetEvents(ctx context.Context, query EventsQuery) (*EventsResult, error)
	// ExportEvents streams all events matching the query (ascending time, no
	// limit/cursor) to fn without loading them in memory. A fn error stops the stream.
	ExportEvents(ctx context.Context, query EventsQuery, fn func(*domain.Event) error) error
	DeleteExpired(ctx context.Context) (int64, error)
	// CountByAccountIDInPeriod counts events for all triggers owned by an account within a time period
	CountByAccountIDInPeriod(ctx context.Context, accountID uuid.UUID, from, to time.Time) (int64, error)
	// CountByTriggerID returns the total event count for a trigger (all-time)
	CountByTriggerID(ctx context.Context, triggerID uuid.UUID) (int64, error)
	// CountByTriggerIDs returns total event counts for multiple triggers (all-time)
	CountByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]int64, error)
	// GetMetadataSchema returns discovered metadata fields and their types for a trigger's events
	GetMetadataSchema(ctx context.Context, triggerID uuid.UUID) ([]MetadataField, int64, error)
	// GetMetadataSchemaWithStats is GetMetadataSchema with Present, Distinct and
	// DistinctCapped filled per field, over the same sampled events
	GetMetadataSchemaWithStats(ctx context.Context, triggerID uuid.UUID) ([]MetadataField, int64, error)
	// GetGeoStats returns event counts grouped by country and by city for one or more triggers
	GetGeoStats(ctx context.Context, query GeoQuery) (*GeoStatsResult, error)
	// GetStatsByTriggerIDs returns aggregated stats across multiple triggers in a single query
	GetStatsByTriggerIDs(ctx context.Context, query GroupStatsQuery) (*GroupStatsResult, error)
	// GetMetadataFacets returns the top values, coverage and numeric range of one metadata key
	// over every event of a trigger within the time range and filter
	GetMetadataFacets(ctx context.Context, query FacetQuery) (*FacetResult, error)
}

// StatsQuery represents parameters for stats aggregation
type StatsQuery struct {
	TriggerID uuid.UUID
	From      string // ISO date or relative (now-1h)
	To        string // ISO date or relative (now)
	Interval  string // 1m, 1h, 1d
	Filter    map[string]interface{}
	// SumKey, when set, sums that numeric metadata key instead of counting every
	// event: only the events whose value is a JSON number are read.
	SumKey string
}

// StatsResult represents aggregated stats
type StatsResult struct {
	TriggerID uuid.UUID `json:"trigger_id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Total     int64     `json:"total"`
	// TotalValue is the sum over the window; nil unless the query set SumKey.
	TotalValue *float64      `json:"total_value,omitempty"`
	Buckets    []StatsBucket `json:"buckets"`
}

// StatsBucket represents a single time bucket in stats
type StatsBucket struct {
	Time  string `json:"time"`
	Count int64  `json:"count"`
	// Value is the sum of the key over the bucket; nil unless the query set SumKey.
	Value *float64 `json:"value,omitempty"`
}

// EventsQuery represents parameters for listing events
type EventsQuery struct {
	TriggerID uuid.UUID
	// TriggerIDs, when non-empty, takes precedence over TriggerID and lists
	// events of several triggers in one (time, id) ordered stream.
	TriggerIDs []uuid.UUID
	From       string                 // ISO date or relative (now-1h)
	To         string                 // ISO date or relative (now)
	Filter     map[string]interface{} // JSONB filter
	SortOrder  string                 // "asc" or "desc" (default: "desc")
	Limit      int                    // Max events (default: 100, max: 1000)
	Cursor     *domain.EventCursor    // Keyset pagination position (time, id)
	// BoundedTriggerIDs are the triggers of the query whose events older than
	// BoundedSince are left out; the others keep the whole window. GetEvents only.
	BoundedTriggerIDs []uuid.UUID
	BoundedSince      time.Time
}

// EventsResult represents a paginated list of events
type EventsResult struct {
	TriggerID  uuid.UUID           `json:"trigger_id"`
	Events     []*domain.Event     `json:"events"`
	NextCursor *domain.EventCursor `json:"next_cursor,omitempty"`
	HasMore    bool                `json:"has_more"`
}

// GeoQuery represents parameters for geo aggregation
type GeoQuery struct {
	TriggerIDs []uuid.UUID
	From       string                 // ISO date or relative (now-1h)
	To         string                 // ISO date or relative (now)
	Filter     map[string]interface{} // JSONB filter
}

// GeoStatsResult represents event counts grouped by country and by city.
// Countries is keyed by ISO country code so it serializes as the
// {"countries": {"FR": 12}} shape the map consumes.
type GeoStatsResult struct {
	Countries map[string]int64 `json:"countries"`
	Cities    []GeoCityCount   `json:"cities"`
}

// GeoCityCount is a single city aggregation bucket.
type GeoCityCount struct {
	Name  string  `json:"name"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	Count int64   `json:"count"`
}

// FacetQuery represents parameters for the facets of one metadata field
type FacetQuery struct {
	TriggerID uuid.UUID
	Field     string                 // metadata key
	From      string                 // ISO date or relative (now-1h)
	To        string                 // ISO date or relative (now)
	Filter    map[string]interface{} // JSONB filter
	Limit     int                    // Top values, already bounded by the service; 0 skips them
}

// FacetResult holds the facets of one metadata field. From and To are the
// effective bounds, after the lookback clamp.
type FacetResult struct {
	From        time.Time
	To          time.Time
	TotalEvents int64
	Present     int64
	Top         []FacetValue
	Min         *float64 // nil unless at least one event holds a number
	Max         *float64
}

// FacetValue is one top value of a field. Value is the raw JSON scalar
// (string, number or boolean) so it can be sent back as an exact filter.
type FacetValue struct {
	Value json.RawMessage
	Count int64
}

// APIKeyCache defines the interface for API key caching
type APIKeyCache interface {
	InvalidateAPIKey(ctx context.Context, keyHash string) error
}

// TriggerAccessRepository defines the interface for trigger access persistence
type TriggerAccessRepository interface {
	// Grant creates or updates an access grant
	Grant(ctx context.Context, access *domain.TriggerAccess) error
	// Revoke removes an access grant
	Revoke(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) error
	// RevokeByID removes an access grant by its ID
	RevokeByID(ctx context.Context, id uuid.UUID) error
	// GetByID returns an access grant by ID
	GetByID(ctx context.Context, id uuid.UUID) (*domain.TriggerAccess, error)
	// GetByTrigger returns all access grants for a trigger
	GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerAccess, error)
	// GetBySubject returns all access grants for a subject (account or API key)
	GetBySubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]*domain.TriggerAccess, error)
	// CheckPermission checks if a subject has a specific permission on a trigger
	CheckPermission(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID, permission string) (bool, error)
	// GetAccess returns the access grant for a specific subject on a trigger (if any)
	GetAccess(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) (*domain.TriggerAccess, error)
}

// TriggerInvitationRepository defines the interface for trigger invitation persistence
type TriggerInvitationRepository interface {
	// Create creates a new invitation
	Create(ctx context.Context, invitation *domain.TriggerInvitation) error
	// GetByToken returns an invitation by its token
	GetByToken(ctx context.Context, token string) (*domain.TriggerInvitation, error)
	// GetByTrigger returns all invitations for a trigger
	GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerInvitation, error)
	// MarkUsed atomically claims an unused, unexpired invitation. It returns
	// ErrInvitationUnavailable when the invitation was already used or has expired,
	// so exactly one concurrent caller wins.
	MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error
	// Delete deletes an invitation of the given trigger. It returns
	// ErrInvitationNotFound when the invitation does not exist on that trigger.
	Delete(ctx context.Context, triggerID, id uuid.UUID) error
	// DeleteExpired removes all expired unused invitations
	DeleteExpired(ctx context.Context) (int64, error)
}

// TenantRepository defines the interface for tenant persistence
type TenantRepository interface {
	// Create creates a new tenant
	Create(ctx context.Context, tenant *domain.Tenant) error
	// GetByID returns a tenant by ID
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error)
	// GetBySlug returns a tenant by slug
	GetBySlug(ctx context.Context, slug string) (*domain.Tenant, error)
	// GetByOwnerID returns all tenants owned by an account
	GetByOwnerID(ctx context.Context, ownerID uuid.UUID) ([]*domain.Tenant, error)
	// GetByAccountID returns all tenants where account is a member
	GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Tenant, error)
	// CountByOwnerID returns the number of tenants owned by an account
	CountByOwnerID(ctx context.Context, ownerID uuid.UUID) (int, error)
	// HasTenantOnPlans reports whether at least one tenant is on one of the
	// given plans, whoever its owner is.
	HasTenantOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error)
	// Update updates a tenant
	Update(ctx context.Context, tenant *domain.Tenant) error
	// Delete deletes a tenant
	Delete(ctx context.Context, id uuid.UUID) error
	// DeleteWithTriggers deletes the tenant and everything it owns in a single
	// transaction. With transferTriggers the tenant's triggers move to the
	// tenant owner's personal account; without it they are deleted along with
	// their events, panes, access grants and invitations. Groups owned by the
	// tenant are deleted in both modes. Any failure rolls the whole deletion
	// back, and a transfer colliding with a trigger name the owner already
	// uses fails with *TransferNameConflictError. An unknown tenant is a no-op
	// returning an empty result. The result lists the members and transferred triggers as they were at commit, for
	// the stream notifications the caller emits afterwards.
	DeleteWithTriggers(ctx context.Context, id uuid.UUID, transferTriggers bool) (*TenantDeletion, error)
}

// TenantDeletion reports what a committed tenant deletion changed.
type TenantDeletion struct {
	// OwnerID is the tenant owner, the new owner of transferred triggers.
	OwnerID uuid.UUID
	// MemberIDs are the accounts that were members when the tenant was deleted.
	MemberIDs []uuid.UUID
	// TransferredTriggerIDs are the triggers moved to OwnerID; empty when the
	// triggers were deleted instead.
	TransferredTriggerIDs []uuid.UUID
	// DeletedTriggerIDs are the triggers deleted with the tenant, including any
	// created concurrently and swept up just before the tenant row went.
	DeletedTriggerIDs []uuid.UUID
}

// TenantMemberRepository defines the interface for tenant member persistence
type TenantMemberRepository interface {
	// Create creates a new tenant member
	Create(ctx context.Context, member *domain.TenantMember) error
	// GetByID returns a member by ID
	GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantMember, error)
	// GetByTenantID returns all members of a tenant
	GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantMember, error)
	// GetByAccountID returns all memberships for an account
	GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.TenantMember, error)
	// GetMembership returns the membership for a specific account in a tenant
	GetMembership(ctx context.Context, tenantID, accountID uuid.UUID) (*domain.TenantMember, error)
	// IsMember checks if an account is a member of a tenant
	IsMember(ctx context.Context, tenantID, accountID uuid.UUID) (bool, error)
	// UpdateRole updates a member's role
	UpdateRole(ctx context.Context, id uuid.UUID, role domain.TenantRole) error
	// Delete removes a member from a tenant
	Delete(ctx context.Context, id uuid.UUID) error
	// DeleteByTenantAndAccount removes a member by tenant and account IDs
	DeleteByTenantAndAccount(ctx context.Context, tenantID, accountID uuid.UUID) error
}

// TenantInvitationRepository defines the interface for tenant invitation persistence
type TenantInvitationRepository interface {
	// Create creates a new invitation
	Create(ctx context.Context, invitation *domain.TenantInvitation) error
	// GetByID returns an invitation by ID
	GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantInvitation, error)
	// GetByToken returns an invitation by its token
	GetByToken(ctx context.Context, token string) (*domain.TenantInvitation, error)
	// GetByTenantID returns all invitations for a tenant
	GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantInvitation, error)
	// MarkUsed atomically claims an unused, unexpired invitation. It returns
	// ErrInvitationUnavailable when the invitation was already used or has expired,
	// so exactly one concurrent caller wins.
	MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error
	// Delete deletes an invitation scoped to its tenant
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	// DeleteExpired removes all expired unused invitations
	DeleteExpired(ctx context.Context) (int64, error)
}

// GroupRepository defines the interface for group persistence
type GroupRepository interface {
	Create(ctx context.Context, group *domain.Group) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Group, error)
	GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Group, error)
	GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Group, error)
	Update(ctx context.Context, group *domain.Group) error
	Delete(ctx context.Context, id uuid.UUID) error
}

// PaneUpdate carries the pane fields to update. A nil field is left unchanged.
type PaneUpdate struct {
	Name   *string
	Config *domain.PaneConfig
	Width  *domain.PaneWidth
	Public *bool
}

// PaneRepository defines the interface for Explore pane persistence
type PaneRepository interface {
	Create(ctx context.Context, pane *domain.Pane) error
	ListByScope(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) ([]*domain.Pane, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.Pane, error)
	// Update applies only the provided fields and returns the updated pane, or
	// nil when the pane does not exist or is not owned by accountID.
	Update(ctx context.Context, id uuid.UUID, accountID uuid.UUID, update PaneUpdate) (*domain.Pane, error)
	// MakePrivate turns off the public flag of a public trigger pane, whatever its
	// account, and returns the updated pane. It returns nil and writes nothing when
	// the pane does not exist, is already private or is not a trigger pane. The
	// caller checks the manage right on the trigger.
	MakePrivate(ctx context.Context, id uuid.UUID) (*domain.Pane, error)
	// ListPublicByTrigger returns the public panes of a trigger, whatever their
	// account, in display order (position, then creation).
	ListPublicByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.Pane, error)
	// Delete removes a pane owned by accountID.
	Delete(ctx context.Context, id uuid.UUID, accountID uuid.UUID) error
	// ListByAccount returns every pane of the account, most recently updated first.
	ListByAccount(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error)
	// Reorder gives the panes of a scope the positions 0..n-1 in the order of ids,
	// in one transaction. It returns false and changes nothing when an id is not a
	// pane of accountID in that scope.
	Reorder(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, ids []uuid.UUID) (bool, error)
	// HasDefaultsApplied reports whether the account already received the
	// default panes of a scope (even if it deleted them since).
	HasDefaultsApplied(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) (bool, error)
	// ApplyDefaults records the once-only application of the default panes and
	// inserts them, in one transaction. The trace insert is the arbiter: when it
	// already exists (or a concurrent call won) nothing is inserted and false is
	// returned.
	ApplyDefaults(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, panes []*domain.Pane) (bool, error)
}

// GroupStatsQuery represents parameters for aggregated group stats
type GroupStatsQuery struct {
	TriggerIDs []uuid.UUID
	From       string
	To         string
	Interval   string
	Filter     map[string]interface{}
}

// GroupStatsResult represents aggregated stats across multiple triggers
type GroupStatsResult struct {
	From    string        `json:"from"`
	To      string        `json:"to"`
	Total   int64         `json:"total"`
	Buckets []StatsBucket `json:"buckets"`
}

// SystemInfoRepository reads deployment facts from the database and the
// embedded migrations.
type SystemInfoRepository interface {
	// MigrationStatus returns the applied schema version and its dirty flag
	// (0, false when no migration was applied yet).
	MigrationStatus(ctx context.Context) (applied uint, dirty bool, err error)
	// ExpectedMigration returns the highest migration version embedded in the binary.
	ExpectedMigration() (uint, error)
	// TimescaleDBVersion returns the installed timescaledb extension version,
	// or "" when the extension is not installed.
	TimescaleDBVersion(ctx context.Context) (string, error)
}

// MetricsRepository serves the read-only queries behind the Prometheus
// business and dependency gauges.
type MetricsRepository interface {
	// BusinessCounts returns the platform size aggregates.
	BusinessCounts(ctx context.Context) (*domain.BusinessCounts, error)
	// EventsHourlyRefreshLag returns the time since the last successful refresh
	// of the events_hourly continuous aggregate policy. ok is false (with a nil
	// error) when there is nothing to measure: the job does not exist, has never
	// run successfully, or the TimescaleDB views are absent.
	EventsHourlyRefreshLag(ctx context.Context) (lag time.Duration, ok bool, err error)
}
