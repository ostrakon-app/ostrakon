package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

var (
	ErrTriggerNotFound            = errors.New("trigger not found")
	ErrTriggerLimitReached        = errors.New("trigger limit reached for plan")
	ErrTriggerNameExists          = errors.New("trigger name already exists")
	ErrTriggerForbidden           = errors.New("trigger does not belong to account")
	ErrTriggerNotPublic           = errors.New("trigger is not public")
	ErrPublicEventsNotAllowed     = errors.New("public events not allowed for this trigger")
	ErrPublicEventsRequiresPublic = errors.New("cannot enable public events on private trigger")
	ErrInvalidEventMode           = errors.New("invalid event mode")
	ErrInvalidVisibility          = errors.New("invalid visibility")
	ErrPublicTriggersDisabled     = errors.New("public triggers are disabled on this instance")
	ErrMaxBatchSizeInvalid        = errors.New("max_batch_size must be positive and <= 100")
	ErrSlugExists                 = errors.New("slug already exists")
	ErrTriggerStale               = errors.New("trigger was modified since it was read")
)

// MaxGlobalBatchSize is the maximum allowed batch size
const MaxGlobalBatchSize = 100

// Default color pointer helper
func Ptr(s string) *string {
	return &s
}

// PublicQuotaParams contains public event quota settings for a trigger
type PublicQuotaParams struct {
	HourlyLimit *int
	DailyLimit  *int
}

// TriggerService handles trigger operations
type TriggerService struct {
	triggerRepo       port.TriggerRepository
	accountRepo       port.AccountRepository
	triggerAccessRepo port.TriggerAccessRepository
	quotaRepo         port.PublicEventQuotaRepository
	authzService      *AuthorizationService
	groupRepo         port.GroupRepository
	tenantMemberRepo  port.TenantMemberRepository
	tenantRepo        port.TenantRepository
	streams           port.StreamRegistry
	scopeResolver     *ScopeResolver
	plansDisabled     bool
	// publicTriggersDisabled refuses visibility=public (public_triggers.enabled=false).
	publicTriggersDisabled bool
}

// NewTriggerService creates a new trigger service
func NewTriggerService(triggerRepo port.TriggerRepository, accountRepo port.AccountRepository) *TriggerService {
	return &TriggerService{
		triggerRepo: triggerRepo,
		accountRepo: accountRepo,
	}
}

// ValidateGroupAssignment checks that a trigger and group share the same owner
func ValidateGroupAssignment(trigger *domain.Trigger, group *domain.Group) error {
	if group == nil {
		return ErrGroupNotFound
	}
	if trigger.OwnerType != group.OwnerType || trigger.OwnerID != group.OwnerID {
		return ErrGroupOwnerMismatch
	}
	return nil
}

// validateGroupOwnership fetches the group and verifies it is owned by the trigger owner.
// It requires groupRepo to be configured; callers that want to skip validation (e.g. Update
// on a legacy wiring) must guard the call themselves.
func (s *TriggerService) validateGroupOwnership(ctx context.Context, trigger *domain.Trigger, groupID uuid.UUID) error {
	if s.groupRepo == nil {
		return fmt.Errorf("group repository not configured")
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil {
		return fmt.Errorf("failed to get group: %w", err)
	}
	if group == nil {
		return ErrGroupNotFound
	}
	return ValidateGroupAssignment(trigger, group)
}

// WithPlansDisabled lifts the per-plan trigger count limit (community edition).
func (s *TriggerService) WithPlansDisabled() *TriggerService {
	s.plansDisabled = true
	return s
}

// WithPublicTriggersDisabled refuses visibility=public on create and update
// (public_triggers.enabled=false).
func (s *TriggerService) WithPublicTriggersDisabled() *TriggerService {
	s.publicTriggersDisabled = true
	return s
}

// WithTriggerAccessRepo sets the trigger access repository for collaboration features
func (s *TriggerService) WithTriggerAccessRepo(repo port.TriggerAccessRepository) *TriggerService {
	s.triggerAccessRepo = repo
	return s
}

// WithQuotaRepo sets the quota repository for public event limits
func (s *TriggerService) WithQuotaRepo(repo port.PublicEventQuotaRepository) *TriggerService {
	s.quotaRepo = repo
	return s
}

// WithAuthorizationService sets the authorization service for enhanced permission checks
func (s *TriggerService) WithAuthorizationService(authz *AuthorizationService) *TriggerService {
	s.authzService = authz
	return s
}

// WithGroupRepo sets the group repository for group assignment validation
func (s *TriggerService) WithGroupRepo(repo port.GroupRepository) *TriggerService {
	s.groupRepo = repo
	return s
}

// WithTenantMemberRepo sets the tenant member repository for owner-scoped lists.
func (s *TriggerService) WithTenantMemberRepo(repo port.TenantMemberRepository) *TriggerService {
	s.tenantMemberRepo = repo
	return s
}

// WithScopeResolver sets the resolver behind GET /triggers?owner=all.
func (s *TriggerService) WithScopeResolver(resolver *ScopeResolver) *TriggerService {
	s.scopeResolver = resolver
	return s
}

// WithTenantRepo sets the tenant repository for the tenant-owner trigger quota.
func (s *TriggerService) WithTenantRepo(repo port.TenantRepository) *TriggerService {
	s.tenantRepo = repo
	return s
}

// WithStreamRegistry sets the stream registry used to cut the anonymous public
// streams of a trigger that goes from public back to private.
func (s *TriggerService) WithStreamRegistry(streams port.StreamRegistry) *TriggerService {
	s.streams = streams
	return s
}

// Create creates a new trigger. A nil owner (or an account owner) keeps the
// legacy personal behavior; a tenant owner creates a tenant-owned trigger after
// verifying the caller may manage that tenant's triggers (not a viewer).
func (s *TriggerService) Create(ctx context.Context, accountID uuid.UUID, owner *OwnerFilter, name string, slug *string, tags []string, color *string, description *string, visibility *string, allowPublicEvents bool, publicQuota *PublicQuotaParams, eventMode *string, maxBatchSize *int, groupID *uuid.UUID) (*domain.Trigger, error) {
	ownerType := domain.OwnerTypeAccount
	ownerID := accountID

	if owner != nil && owner.OwnerType == domain.OwnerTypeTenant {
		if err := requireTenantManager(ctx, s.tenantMemberRepo, accountID, owner.OwnerID); err != nil {
			return nil, err
		}
		ownerType = domain.OwnerTypeTenant
		ownerID = owner.OwnerID
	}

	if ownerType == domain.OwnerTypeAccount {
		// Get account to check plan limits
		account, err := s.accountRepo.GetByID(ctx, accountID)
		if err != nil {
			return nil, fmt.Errorf("failed to get account: %w", err)
		}
		if account == nil {
			return nil, ErrAccountNotFound
		}

		// Check trigger count limit
		count, err := s.triggerRepo.CountByAccountID(ctx, accountID)
		if err != nil {
			return nil, fmt.Errorf("failed to count triggers: %w", err)
		}

		if !s.plansDisabled && !account.CanCreateTrigger(count) {
			telemetry.RecordQuotaRejection(account.Plan, telemetry.QuotaKindTriggers, 1)
			return nil, ErrTriggerLimitReached
		}
	} else if ownerType == domain.OwnerTypeTenant {
		// Tenant-owned creation is bounded by the tenant's own plan, not the
		// caller's account plan.
		if s.tenantRepo == nil {
			return nil, fmt.Errorf("tenant repository not configured")
		}

		tenant, err := s.tenantRepo.GetByID(ctx, ownerID)
		if err != nil {
			return nil, fmt.Errorf("failed to get tenant: %w", err)
		}
		if tenant == nil {
			return nil, ErrTenantNotFound
		}

		count, err := s.triggerRepo.CountByOwner(ctx, string(ownerType), ownerID)
		if err != nil {
			return nil, fmt.Errorf("failed to count triggers: %w", err)
		}

		if !s.plansDisabled && !tenant.CanCreateTrigger(count) {
			telemetry.RecordQuotaRejection(tenant.Plan, telemetry.QuotaKindTriggers, 1)
			return nil, ErrTriggerLimitReached
		}
	}

	// Check if name already exists within the owner scope
	existing, err := s.triggerRepo.GetByOwnerAndName(ctx, string(ownerType), ownerID, name)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing trigger: %w", err)
	}
	if existing != nil {
		return nil, ErrTriggerNameExists
	}

	// Validate eventMode if provided
	mode := domain.EventModeBoth // default
	if eventMode != nil {
		if !domain.ValidateEventMode(*eventMode) {
			return nil, ErrInvalidEventMode
		}
		mode = domain.EventMode(*eventMode)
	}

	// Validate maxBatchSize if provided
	if maxBatchSize != nil {
		if *maxBatchSize <= 0 || *maxBatchSize > MaxGlobalBatchSize {
			return nil, ErrMaxBatchSizeInvalid
		}
	}

	// Validate visibility if provided; a new trigger is private by default
	vis := domain.VisibilityPrivate
	if visibility != nil {
		if !domain.ValidateTriggerVisibility(*visibility) {
			return nil, ErrInvalidVisibility
		}
		vis = domain.TriggerVisibility(*visibility)
	}
	if vis == domain.VisibilityPublic && s.publicTriggersDisabled {
		return nil, ErrPublicTriggersDisabled
	}

	// Public events are part of the public surface: refused when it is off
	if allowPublicEvents && s.publicTriggersDisabled {
		return nil, ErrPublicTriggersDisabled
	}

	// Public events only make sense on a public trigger
	if allowPublicEvents && vis != domain.VisibilityPublic {
		return nil, ErrPublicEventsRequiresPublic
	}

	// Create trigger
	var trigger *domain.Trigger
	if ownerType == domain.OwnerTypeTenant {
		trigger = domain.NewTenantTrigger(ownerID, accountID, name, tags, color, description)
	} else {
		trigger = domain.NewTrigger(accountID, name, tags, color, description)
	}
	trigger.Visibility = vis
	trigger.EventMode = mode
	trigger.MaxBatchSize = maxBatchSize

	// Handle slug if provided
	if slug != nil && *slug != "" {
		if err := validateSlug(*slug); err != nil {
			return nil, err
		}
		// Check slug uniqueness within owner scope
		exists, err := s.triggerRepo.SlugExists(ctx, *slug, string(ownerType), ownerID)
		if err != nil {
			return nil, fmt.Errorf("failed to check slug: %w", err)
		}
		if exists {
			return nil, ErrSlugExists
		}
		trigger.Slug = slug
	}

	trigger.AllowPublicEvents = allowPublicEvents

	// Assign to a group if requested, validating existence and ownership
	if groupID != nil {
		if err := s.validateGroupOwnership(ctx, trigger, *groupID); err != nil {
			return nil, err
		}
		trigger.GroupID = groupID
	}

	if err := s.triggerRepo.Create(ctx, trigger); err != nil {
		// The pre-check is owner-scoped but the index is global: another owner's
		// slug, or a concurrent create, only surfaces as the constraint violation.
		if errors.Is(err, port.ErrTriggerSlugTaken) {
			return nil, ErrSlugExists
		}
		if errors.Is(err, port.ErrTriggerNameTaken) {
			return nil, ErrTriggerNameExists
		}
		return nil, fmt.Errorf("failed to create trigger: %w", err)
	}

	// Create quota if public events are enabled and quota params provided
	if trigger.AllowPublicEvents && publicQuota != nil && s.quotaRepo != nil {
		hourlyLimit := 0
		dailyLimit := 0
		if publicQuota.HourlyLimit != nil {
			hourlyLimit = *publicQuota.HourlyLimit
		}
		if publicQuota.DailyLimit != nil {
			dailyLimit = *publicQuota.DailyLimit
		}
		quota := domain.NewPublicEventQuota(trigger.ID, hourlyLimit, dailyLimit)
		if err := s.quotaRepo.Upsert(ctx, quota); err != nil {
			// Log but don't fail - quota is optional
			slog.Error("failed to create quota for trigger", "trigger_id", trigger.ID, "error", err)
		}
	}

	return trigger, nil
}

// List returns all triggers for an account (owned + shared)
func (s *TriggerService) List(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, error) {
	// Get owned triggers
	owned, err := s.triggerRepo.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to list triggers: %w", err)
	}

	// Get shared triggers if collaboration is enabled
	if s.triggerAccessRepo != nil {
		accesses, err := s.triggerAccessRepo.GetBySubject(ctx, domain.SubjectTypeAccount, accountID)
		if err != nil {
			return nil, fmt.Errorf("failed to get shared triggers: %w", err)
		}

		if len(accesses) > 0 {
			// Extract trigger IDs from accesses
			sharedIDs := make([]uuid.UUID, len(accesses))
			for i, access := range accesses {
				sharedIDs[i] = access.TriggerID
			}

			// Fetch shared triggers
			shared, err := s.triggerRepo.GetByIDs(ctx, sharedIDs)
			if err != nil {
				return nil, fmt.Errorf("failed to get shared triggers: %w", err)
			}

			// Combine owned and shared (owned first)
			owned = append(owned, shared...)
		}
	}

	return owned, nil
}

// ListWithQuotas returns all triggers for an account with their quotas in a single query
func (s *TriggerService) ListWithQuotas(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, map[uuid.UUID]*domain.PublicEventQuota, error) {
	// Get owned triggers with quotas in a single JOIN query
	owned, quotas, err := s.triggerRepo.GetByAccountIDWithQuotas(ctx, accountID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list triggers with quotas: %w", err)
	}

	// Get shared triggers if collaboration is enabled
	if s.triggerAccessRepo != nil {
		accesses, err := s.triggerAccessRepo.GetBySubject(ctx, domain.SubjectTypeAccount, accountID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get shared triggers: %w", err)
		}

		if len(accesses) > 0 {
			sharedIDs := make([]uuid.UUID, len(accesses))
			for i, access := range accesses {
				sharedIDs[i] = access.TriggerID
			}

			shared, err := s.triggerRepo.GetByIDs(ctx, sharedIDs)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to get shared triggers: %w", err)
			}

			// Fetch quotas for shared triggers
			if s.quotaRepo != nil && len(sharedIDs) > 0 {
				sharedQuotas, err := s.quotaRepo.GetByTriggerIDs(ctx, sharedIDs)
				if err == nil {
					for id, q := range sharedQuotas {
						quotas[id] = q
					}
				}
			}

			owned = append(owned, shared...)
		}
	}

	return owned, quotas, nil
}

// ListWithTags returns triggers for an account filtered by tags
func (s *TriggerService) ListWithTags(ctx context.Context, accountID uuid.UUID, tags []string) ([]*domain.Trigger, error) {
	triggers, err := s.triggerRepo.GetByAccountIDWithTags(ctx, accountID, tags)
	if err != nil {
		return nil, fmt.Errorf("failed to list triggers by tags: %w", err)
	}
	return triggers, nil
}

// ListByOwner returns the triggers owned by a single workspace, without shared
// triggers. A tenant filter requires the caller to be a member of that tenant.
func (s *TriggerService) ListByOwner(ctx context.Context, accountID uuid.UUID, filter *OwnerFilter) ([]*domain.Trigger, error) {
	if filter == nil {
		return nil, fmt.Errorf("list triggers by owner: %w", ErrInvalidOwnerFilter)
	}

	if filter.OwnerType == domain.OwnerTypeTenant {
		if err := requireTenantMembership(ctx, s.tenantMemberRepo, accountID, filter.OwnerID); err != nil {
			return nil, err
		}
	}

	triggers, err := s.triggerRepo.GetByOwner(ctx, string(filter.OwnerType), filter.OwnerID)
	if err != nil {
		return nil, fmt.Errorf("failed to list triggers by owner: %w", err)
	}
	if triggers == nil {
		return []*domain.Trigger{}, nil
	}
	return triggers, nil
}

// CanSeeOwnerFields reports whether a caller who may read the trigger is tied to
// it (owner, tenant member or grantee) and may see who owns it: account, owner,
// group and public quota. A caller reading it through its public visibility alone
// sees no more than an anonymous visitor. A failed lookup hides them.
func (s *TriggerService) CanSeeOwnerFields(ctx context.Context, accountID uuid.UUID, trigger *domain.Trigger) bool {
	// Without an AuthorizationService there is no public path.
	if s.authzService == nil {
		return true
	}
	// The account's relationship is what counts, also through an API key: its
	// scopes were checked to read the trigger, and grants are held by accounts.
	subject := &AuthSubject{Type: "account", AccountID: accountID}
	// Any grant is a relationship: the trigger list already shows these callers
	// the whole trigger.
	for _, action := range []domain.Action{domain.ActionRead, domain.ActionStats, domain.ActionHit} {
		if s.authzService.HasPrivilegedAccess(ctx, subject, trigger, action) {
			return true
		}
	}
	return false
}

// GetByID returns a trigger by ID
func (s *TriggerService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	trigger, err := s.triggerRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}
	return trigger, nil
}

// GetByIDForAccount returns a trigger by ID, verifying it belongs to the account or is shared with them
func (s *TriggerService) GetByIDForAccount(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Trigger, error) {
	return s.getForAction(ctx, id, accountID, domain.ActionRead)
}

// getForAction returns a trigger by ID if the account may perform the action on it.
// Mutations must go through here with ActionManage: read access (public trigger,
// read grant, tenant viewer) is not enough to modify or delete a trigger.
func (s *TriggerService) getForAction(ctx context.Context, id uuid.UUID, accountID uuid.UUID, action domain.Action) (*domain.Trigger, error) {
	trigger, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Use centralized authorization service if available (handles tenant membership, access grants, etc.)
	if s.authzService != nil {
		subject := subjectFromContext(ctx, accountID)
		canAccess, err := s.authzService.CanAccessTrigger(ctx, subject, id, action)
		if err != nil {
			return nil, fmt.Errorf("failed to check access: %w", err)
		}
		if canAccess {
			return trigger, nil
		}
		return nil, ErrTriggerForbidden
	}

	// Fallback: direct ownership + manual access grant check (backward compat)
	if trigger.IsDirectOwner(accountID) {
		return trigger, nil
	}

	if s.triggerAccessRepo != nil {
		hasAccess, err := s.triggerAccessRepo.CheckPermission(ctx, id, domain.SubjectTypeAccount, accountID, actionToPermission(action))
		if err != nil {
			return nil, fmt.Errorf("failed to check permissions: %w", err)
		}
		if hasAccess {
			return trigger, nil
		}
	}

	return nil, ErrTriggerForbidden
}

// Update updates a trigger's name, slug, tags, color, description and public settings
func (s *TriggerService) Update(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, name *string, slug **string, tags *[]string, color **string, description **string, visibility *string, allowPublicEvents *bool, publicQuota *PublicQuotaParams, eventMode *string, maxBatchSize **int, groupID **uuid.UUID) (*domain.Trigger, error) {
	return s.UpdateIfUnmodified(ctx, accountID, triggerID, nil, name, slug, tags, color, description, visibility, allowPublicEvents, publicQuota, eventMode, maxBatchSize, groupID)
}

// UpdateIfUnmodified is Update with optimistic locking: when version is set, the write
// is refused with ErrTriggerStale unless it equals the trigger's current updated_at.
// A nil version keeps the unconditional behaviour.
func (s *TriggerService) UpdateIfUnmodified(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, version *time.Time, name *string, slug **string, tags *[]string, color **string, description **string, visibility *string, allowPublicEvents *bool, publicQuota *PublicQuotaParams, eventMode *string, maxBatchSize **int, groupID **uuid.UUID) (*domain.Trigger, error) {
	// Get and verify manage access
	trigger, err := s.getForAction(ctx, triggerID, accountID, domain.ActionManage)
	if err != nil {
		return nil, err
	}

	// Cheap pre-check; the repository write below is the race-proof guard.
	if version != nil && !version.Equal(trigger.UpdatedAt) {
		return nil, ErrTriggerStale
	}

	// Update name if provided
	if name != nil && *name != "" && trigger.Name != *name {
		// Uniqueness is per owner (uq_triggers_owner_name), not per caller: the caller
		// may be an org member or a manage grantee renaming a trigger they do not own.
		existing, err := s.triggerRepo.GetByOwnerAndName(ctx, string(trigger.OwnerType), trigger.OwnerID, *name)
		if err != nil {
			return nil, fmt.Errorf("failed to check existing trigger: %w", err)
		}
		if existing != nil {
			return nil, ErrTriggerNameExists
		}
		trigger.Name = *name
	}

	// Update slug if provided (double pointer: nil=no change, *nil=clear slug, *"value"=set slug)
	if slug != nil {
		if *slug != nil && **slug != "" {
			// Validate and set new slug
			if err := validateSlug(**slug); err != nil {
				return nil, err
			}
			// Check slug uniqueness if changing
			if trigger.Slug == nil || *trigger.Slug != **slug {
				exists, err := s.triggerRepo.SlugExists(ctx, **slug, string(trigger.OwnerType), trigger.OwnerID)
				if err != nil {
					return nil, fmt.Errorf("failed to check slug: %w", err)
				}
				if exists {
					return nil, ErrSlugExists
				}
			}
			trigger.Slug = *slug
		} else {
			// Clear slug
			trigger.Slug = nil
		}
	}

	// Update tags if provided
	if tags != nil {
		trigger.Tags = *tags
	}

	// Update visibility if provided. Going private resets allow_public_events in
	// the same write: the table check forbids public events on a private trigger.
	wasPublic := trigger.IsPublic()
	wasAllowPublicEvents := trigger.AllowPublicEvents
	if visibility != nil {
		if !domain.ValidateTriggerVisibility(*visibility) {
			return nil, ErrInvalidVisibility
		}
		// Only a switch to public is refused: a trigger already public in the
		// database can still be edited (it stays inert, see AuthorizationService).
		if !wasPublic && domain.TriggerVisibility(*visibility) == domain.VisibilityPublic && s.publicTriggersDisabled {
			return nil, ErrPublicTriggersDisabled
		}
		trigger.Visibility = domain.TriggerVisibility(*visibility)
		if !trigger.IsPublic() {
			trigger.AllowPublicEvents = false
		}
	}

	// Update color if provided (double pointer allows setting to nil)
	if color != nil {
		trigger.Color = *color
	}

	// Update description if provided (double pointer allows setting to nil)
	if description != nil {
		trigger.Description = *description
	}

	// Update allowPublicEvents if provided
	if allowPublicEvents != nil {
		// Turning public events on (from off) is refused when the public surface is
		// off. A trigger that already has them keeps them (the web form resends the
		// stored value), and disabling always passes.
		if *allowPublicEvents && !wasAllowPublicEvents && s.publicTriggersDisabled {
			return nil, ErrPublicTriggersDisabled
		}
		// Can only enable public events if trigger is public
		if *allowPublicEvents && !trigger.IsPublic() {
			return nil, ErrPublicEventsRequiresPublic
		}
		trigger.AllowPublicEvents = *allowPublicEvents
	}

	// Update eventMode if provided
	if eventMode != nil {
		if !domain.ValidateEventMode(*eventMode) {
			return nil, ErrInvalidEventMode
		}
		trigger.EventMode = domain.EventMode(*eventMode)
	}

	// Update maxBatchSize if provided (double pointer: nil=no change, *nil=reset to default)
	if maxBatchSize != nil {
		if *maxBatchSize != nil {
			if **maxBatchSize <= 0 || **maxBatchSize > MaxGlobalBatchSize {
				return nil, ErrMaxBatchSizeInvalid
			}
		}
		trigger.MaxBatchSize = *maxBatchSize
	}

	// Update groupID if provided (double pointer: nil=no change, *nil=clear group, *uuid=set group)
	if groupID != nil {
		if *groupID == nil {
			trigger.GroupID = nil
		} else {
			// Keep the legacy behavior: skip validation when groupRepo is not wired,
			// so an existing assignment is never silently dropped.
			if s.groupRepo != nil {
				if err := s.validateGroupOwnership(ctx, trigger, **groupID); err != nil {
					return nil, err
				}
			}
			trigger.GroupID = *groupID
		}
	}

	var persistErr error
	if version != nil {
		persistErr = s.triggerRepo.UpdateIfUnmodified(ctx, trigger, *version)
	} else {
		persistErr = s.triggerRepo.Update(ctx, trigger)
	}
	if err := persistErr; err != nil {
		if errors.Is(err, port.ErrTriggerStale) {
			return nil, ErrTriggerStale
		}
		if errors.Is(err, port.ErrTriggerSlugTaken) {
			return nil, ErrSlugExists
		}
		if errors.Is(err, port.ErrTriggerNameTaken) {
			return nil, ErrTriggerNameExists
		}
		return nil, fmt.Errorf("failed to update trigger: %w", err)
	}

	// The anonymous public streams of a trigger that is no longer public must go
	// on every instance. The update is committed, so this is best-effort.
	if wasPublic && !trigger.IsPublic() && s.streams != nil {
		s.streams.RevokeTriggerAccess(trigger.ID, trigger.OwnerType, trigger.OwnerID)
	}

	// Update quota if provided and quota repo is available
	if publicQuota != nil && s.quotaRepo != nil {
		hourlyLimit := 0
		dailyLimit := 0
		if publicQuota.HourlyLimit != nil {
			hourlyLimit = *publicQuota.HourlyLimit
		}
		if publicQuota.DailyLimit != nil {
			dailyLimit = *publicQuota.DailyLimit
		}
		quota := domain.NewPublicEventQuota(triggerID, hourlyLimit, dailyLimit)
		if err := s.quotaRepo.Upsert(ctx, quota); err != nil {
			// Log but don't fail - quota is optional
			slog.Error("failed to update quota for trigger", "trigger_id", triggerID, "error", err)
		}
	}

	return trigger, nil
}

// GetQuota returns the public event quota for a trigger
func (s *TriggerService) GetQuota(ctx context.Context, triggerID uuid.UUID) (*domain.PublicEventQuota, error) {
	if s.quotaRepo == nil {
		return nil, nil
	}
	return s.quotaRepo.GetByTriggerID(ctx, triggerID)
}

// GetQuotasBatch returns public event quotas for multiple triggers in a single query
func (s *TriggerService) GetQuotasBatch(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]*domain.PublicEventQuota, error) {
	if s.quotaRepo == nil {
		return make(map[uuid.UUID]*domain.PublicEventQuota), nil
	}
	return s.quotaRepo.GetByTriggerIDs(ctx, triggerIDs)
}

// Delete deletes a trigger
func (s *TriggerService) Delete(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID) error {
	// Verify manage access
	_, err := s.getForAction(ctx, triggerID, accountID, domain.ActionManage)
	if err != nil {
		return err
	}

	if err := s.triggerRepo.Delete(ctx, triggerID); err != nil {
		return fmt.Errorf("failed to delete trigger: %w", err)
	}

	return nil
}

// GetPublicByID returns a public trigger by ID (for anonymous access)
func (s *TriggerService) GetPublicByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	trigger, err := s.triggerRepo.GetPublicByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get public trigger: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}
	return trigger, nil
}

// ListPublic returns all public triggers with pagination
func (s *TriggerService) ListPublic(ctx context.Context, limit, offset int) ([]*domain.Trigger, int, error) {
	triggers, err := s.triggerRepo.ListPublic(ctx, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list public triggers: %w", err)
	}

	total, err := s.triggerRepo.CountPublic(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count public triggers: %w", err)
	}

	return triggers, total, nil
}

// ListPublicFiltered returns public triggers with advanced filtering
func (s *TriggerService) ListPublicFiltered(ctx context.Context, filters port.PublicTriggerFilters) ([]*domain.Trigger, int, error) {
	triggers, err := s.triggerRepo.ListPublicFiltered(ctx, filters)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list public triggers: %w", err)
	}

	total, err := s.triggerRepo.CountPublicFiltered(ctx, filters)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count public triggers: %w", err)
	}

	return triggers, total, nil
}

// GetPublicBySlug returns a public trigger by its slug (for anonymous access)
// Global triggers (owner_type = 'system') take precedence over per-owner triggers
func (s *TriggerService) GetPublicBySlug(ctx context.Context, slug string) (*domain.Trigger, error) {
	trigger, err := s.triggerRepo.GetPublicBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get public trigger by slug: %w", err)
	}
	if trigger == nil {
		return nil, ErrTriggerNotFound
	}
	return trigger, nil
}
