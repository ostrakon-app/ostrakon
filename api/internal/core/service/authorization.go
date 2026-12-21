package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden: insufficient permissions")
	ErrResourceNotFound  = errors.New("resource not found")
	ErrInvalidPermission = errors.New("invalid permission")
)

// AuthSubject represents the entity requesting access
type AuthSubject struct {
	Type      string    // "account", "api_key", "public"
	AccountID uuid.UUID // Set if authenticated
	APIKeyID  *string   // Set if using API key
	Scopes    []string  // Set if using API key
	Plan      domain.PlanTier
}

// NewAuthSubjectFromContext creates an AuthSubject from an AuthContext
func NewAuthSubjectFromContext(auth *domain.AuthContext) *AuthSubject {
	subject := &AuthSubject{
		AccountID: auth.AccountID,
		Plan:      auth.Plan,
		Scopes:    auth.Scopes,
	}

	if auth.AuthType == domain.AuthTypeJWT {
		subject.Type = "account"
	} else {
		subject.Type = "api_key"
	}

	return subject
}

type authSubjectCtxKey struct{}

// WithAuthSubject returns a context carrying the authenticated subject, so services that
// take a bare accountID (TriggerService) still apply API key scopes in the service layer
// instead of relying only on the RequireScopeForTrigger middleware.
func WithAuthSubject(ctx context.Context, auth *domain.AuthContext) context.Context {
	return context.WithValue(ctx, authSubjectCtxKey{}, NewAuthSubjectFromContext(auth))
}

// subjectFromContext returns the subject set by WithAuthSubject when it matches
// accountID, otherwise a plain account subject (full access, as before).
func subjectFromContext(ctx context.Context, accountID uuid.UUID) *AuthSubject {
	if s, ok := ctx.Value(authSubjectCtxKey{}).(*AuthSubject); ok && s.AccountID == accountID {
		return s
	}
	return &AuthSubject{Type: "account", AccountID: accountID}
}

// NewPublicSubject creates an AuthSubject for public/anonymous access
func NewPublicSubject() *AuthSubject {
	return &AuthSubject{
		Type: "public",
	}
}

// IsAuthenticated returns true if the subject is authenticated
func (s *AuthSubject) IsAuthenticated() bool {
	return s.Type != "public"
}

// HasFullAccess returns true if the subject has unrestricted access (JWT auth)
func (s *AuthSubject) HasFullAccess() bool {
	return s.Type == "account"
}

// AuthorizationService handles all authorization logic
type AuthorizationService struct {
	triggerRepo       port.TriggerRepository
	triggerAccessRepo port.TriggerAccessRepository
	tenantMemberRepo  port.TenantMemberRepository
	// publicTriggersDisabled makes the public visibility grant nothing
	// (public_triggers.enabled=false): a public trigger reads as a private one.
	publicTriggersDisabled bool
}

// NewAuthorizationService creates a new AuthorizationService
func NewAuthorizationService(
	triggerRepo port.TriggerRepository,
	triggerAccessRepo port.TriggerAccessRepository,
) *AuthorizationService {
	return &AuthorizationService{
		triggerRepo:       triggerRepo,
		triggerAccessRepo: triggerAccessRepo,
	}
}

// WithTenantMemberRepo sets the tenant member repository for tenant-based authorization
func (s *AuthorizationService) WithTenantMemberRepo(repo port.TenantMemberRepository) *AuthorizationService {
	s.tenantMemberRepo = repo
	return s
}

// WithPublicTriggersDisabled stops the public visibility of a trigger from
// granting access to anyone but its owner, tenant members and grantees
// (public_triggers.enabled=false). The triggers stay public in the database.
func (s *AuthorizationService) WithPublicTriggersDisabled() *AuthorizationService {
	s.publicTriggersDisabled = true
	return s
}

// CanAccessTrigger checks if the subject can perform the given action on the trigger
func (s *AuthorizationService) CanAccessTrigger(
	ctx context.Context,
	subject *AuthSubject,
	triggerID uuid.UUID,
	action domain.Action,
) (bool, error) {
	// Get the trigger
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return false, fmt.Errorf("authorization.CanAccessTrigger: %w", ErrResourceNotFound)
	}
	if trigger == nil {
		return false, fmt.Errorf("authorization.CanAccessTrigger: %w", ErrResourceNotFound)
	}

	return s.canAccessTriggerInternal(ctx, subject, trigger, action)
}

// canAccessTriggerInternal checks access with an already loaded trigger
func (s *AuthorizationService) canAccessTriggerInternal(
	ctx context.Context,
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
) (bool, error) {
	allowed, _ := s.evalAccess(ctx, subject, trigger, action)
	return allowed, nil
}

// IsPublicOnlyAccess reports whether the subject may perform the action on the
// already loaded trigger ONLY because the trigger is public: it is neither the
// owner, nor a tenant member allowed to do it, nor a grantee. It is false when
// access is denied, so it is not an authorization check on its own.
//
// This is the one rule for "reads like an anonymous visitor": such a reader must
// not see server-generated metadata (_source_ip, _user_agent, _geo_*) nor filter
// on it. Services (events, export, schema, facets, quotas) call it instead of
// deciding again.
func (s *AuthorizationService) IsPublicOnlyAccess(
	ctx context.Context,
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
) bool {
	allowed, publicOnly := s.evalAccess(ctx, subject, trigger, action)
	return allowed && publicOnly
}

// HasPrivilegedAccess reports whether the subject may perform the action on the
// already loaded trigger through something other than its public visibility:
// ownership, tenant membership or a grant. It is the fail-closed counterpart of
// IsPublicOnlyAccess for payload decisions: a denied or failed lookup yields
// false, so a caller that sanitizes unless this is true never leaks the raw
// payload on a transient error.
func (s *AuthorizationService) HasPrivilegedAccess(
	ctx context.Context,
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
) bool {
	allowed, publicOnly := s.evalAccess(ctx, subject, trigger, action)
	return allowed && !publicOnly
}

// evalAccess runs evalTriggerAccessVia with repository-backed lookups.
func (s *AuthorizationService) evalAccess(
	ctx context.Context,
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
) (allowed, publicOnly bool) {
	lookups := accessLookups{
		tenantsAvailable: s.tenantMemberRepo != nil,
		publicDisabled:   s.publicTriggersDisabled,
		member: func() *domain.TenantMember {
			member, err := s.tenantMemberRepo.GetMembership(ctx, trigger.OwnerID, subject.AccountID)
			if err != nil {
				return nil
			}
			return member
		},
		grant: func() (*domain.TriggerAccess, bool) {
			access, err := s.triggerAccessRepo.GetAccess(ctx, trigger.ID, getSubjectType(subject), subject.AccountID)
			// No access grant found
			return access, err == nil
		},
	}
	return evalTriggerAccessVia(subject, trigger, action, lookups)
}

// accessLookups gives evalTriggerAccess the two facts it may need beyond the
// trigger itself, lazily: the caller's membership of the trigger's tenant and
// the caller's grant on the trigger. AuthorizationService backs them with
// repository reads, ScopeResolver with maps loaded once for a whole scope, so
// both apply the exact same rules.
type accessLookups struct {
	// tenantsAvailable is false when no tenant repository is wired.
	tenantsAvailable bool
	// publicDisabled ignores the public visibility of the trigger
	// (public_triggers.enabled=false).
	publicDisabled bool
	// member returns the caller's membership of the trigger's tenant, or nil.
	member func() *domain.TenantMember
	// grant returns the caller's grant on the trigger (nil when none); false
	// means the lookup failed and access is denied.
	grant func() (*domain.TriggerAccess, bool)
}

// evalTriggerAccess is the one place that decides whether a subject may perform
// an action on an already loaded trigger.
func evalTriggerAccess(
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
	lookups accessLookups,
) bool {
	allowed, _ := evalTriggerAccessVia(subject, trigger, action, lookups)
	return allowed
}

// evalTriggerAccessVia is evalTriggerAccess that also says whether the access
// comes from the trigger's public visibility alone (publicOnly): the subject is
// neither its owner, nor a tenant member allowed to read it, nor a grantee. Such
// a reader must not see server-generated metadata (_source_ip, _user_agent,
// _geo_*), exactly like an anonymous one.
func evalTriggerAccessVia(
	subject *AuthSubject,
	trigger *domain.Trigger,
	action domain.Action,
	lookups accessLookups,
) (allowed, publicOnly bool) {
	// 1. Check public access for public triggers
	if subject.Type == "public" {
		if lookups.publicDisabled {
			return false, false
		}
		ok := checkPublicAccess(trigger, action)
		return ok, ok
	}

	// 2. API keys: the scope must match BEFORE any ownership/membership/grant
	// short-circuit. A key scoped to one trigger never reaches another one.
	if subject.Type == "api_key" {
		requiredScope := domain.BuildScope(string(domain.ResourceTrigger), string(action), trigger.ID.String())
		if !domain.MatchScope(subject.Scopes, requiredScope) {
			return false, false
		}
		// Managing an org-owned trigger also needs write access on the tenant.
		if action == domain.ActionManage && trigger.OwnerType == domain.OwnerTypeTenant {
			tenantScope := domain.ScopeTenantWrite(trigger.OwnerID.String())
			if !domain.MatchScope(subject.Scopes, tenantScope) {
				return false, false
			}
		}
	}

	// 3. Check direct ownership for account-owned triggers
	if trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == subject.AccountID {
		return true, false
	}

	// 4. Check tenant membership for tenant-owned triggers
	if trigger.OwnerType == domain.OwnerTypeTenant {
		if !lookups.tenantsAvailable {
			// SECURITY: Tenant repo not initialized for tenant-owned trigger
			// This indicates misconfiguration - deny access for safety
			return false, false
		}
		if member := lookups.member(); member != nil {
			hasPermission := false
			switch actionToPermission(action) {
			case domain.PermissionRead, domain.PermissionStats:
				hasPermission = member.CanReadTriggers()
			case domain.PermissionHit:
				hasPermission = member.CanHitTriggers()
			case domain.PermissionManage:
				hasPermission = member.CanManageTriggers()
			}
			if hasPermission {
				return true, false
			}
		}
	}

	// 5. Check TriggerAccess grants
	access, ok := lookups.grant()
	if !ok {
		return false, false
	}
	if access != nil {
		// Map domain.Action to permission string
		if access.HasPermission(actionToPermission(action)) {
			return true, false
		}

		// Check permission hierarchy (manage implies all)
		if access.CanManage() {
			return true, false
		}
	}

	// 6. Check public trigger visibility for authenticated users
	if trigger.IsPublic() && !lookups.publicDisabled {
		ok := checkPublicAccess(trigger, action)
		return ok, ok
	}

	return false, false
}

// checkPublicAccess checks if the action is allowed for public triggers
func checkPublicAccess(trigger *domain.Trigger, action domain.Action) bool {
	if !trigger.IsPublic() {
		return false
	}

	switch action {
	case domain.ActionRead, domain.ActionStats:
		return true
	case domain.ActionHit:
		return trigger.AllowPublicEvents
	default:
		return false
	}
}

// CheckTriggerOwnership checks if the subject owns the trigger (directly or through tenant)
func (s *AuthorizationService) CheckTriggerOwnership(
	ctx context.Context,
	subject *AuthSubject,
	triggerID uuid.UUID,
) (bool, error) {
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return false, fmt.Errorf("authorization.CheckTriggerOwnership: %w", ErrResourceNotFound)
	}
	if trigger == nil {
		return false, fmt.Errorf("authorization.CheckTriggerOwnership: %w", ErrResourceNotFound)
	}

	// Direct ownership check for account-owned triggers
	if trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == subject.AccountID {
		return true, nil
	}

	// Check tenant ownership if trigger is tenant-owned
	if trigger.OwnerType == domain.OwnerTypeTenant && s.tenantMemberRepo != nil {
		member, err := s.tenantMemberRepo.GetMembership(ctx, trigger.OwnerID, subject.AccountID)
		if err == nil && member != nil {
			// Only admin or owner can "own" tenant triggers
			if member.CanManageTriggers() {
				return true, nil
			}
		}
	}

	return false, nil
}

// MaxAccessibleTriggers is the limit for GetAccessibleTriggerIDs to prevent memory exhaustion
const MaxAccessibleTriggers = 10000

// GetAccessibleTriggerIDs returns all trigger IDs the subject can access with the given action
// Limited to MaxAccessibleTriggers to prevent memory exhaustion
func (s *AuthorizationService) GetAccessibleTriggerIDs(
	ctx context.Context,
	subject *AuthSubject,
	action domain.Action,
) ([]uuid.UUID, error) {
	// Pre-allocate with reasonable capacity
	ids := make([]uuid.UUID, 0, 100)

	// 1. Get triggers owned by the account
	if subject.IsAuthenticated() {
		ownedTriggers, err := s.triggerRepo.GetByAccountID(ctx, subject.AccountID)
		if err != nil {
			return nil, fmt.Errorf("authorization.GetAccessibleTriggerIDs: %w", err)
		}
		for _, t := range ownedTriggers {
			ids = append(ids, t.ID)
			if len(ids) >= MaxAccessibleTriggers {
				return uniqueUUIDs(ids), nil
			}
		}
	}

	// 2. Get triggers with access grants
	if subject.IsAuthenticated() {
		subjectType := getSubjectType(subject)
		accesses, err := s.triggerAccessRepo.GetBySubject(ctx, subjectType, subject.AccountID)
		if err != nil {
			return nil, fmt.Errorf("authorization.GetAccessibleTriggerIDs: %w", err)
		}
		for _, access := range accesses {
			permissionNeeded := actionToPermission(action)
			if access.HasPermission(permissionNeeded) || access.CanManage() {
				ids = append(ids, access.TriggerID)
				if len(ids) >= MaxAccessibleTriggers {
					return uniqueUUIDs(ids), nil
				}
			}
		}
	}

	// 3. Get triggers from tenants the user is a member of
	if subject.IsAuthenticated() && s.tenantMemberRepo != nil {
		memberships, err := s.tenantMemberRepo.GetByAccountID(ctx, subject.AccountID)
		if err == nil {
			for _, membership := range memberships {
				// Check if the membership grants the required action
				permissionNeeded := actionToPermission(action)
				hasPermission := false
				switch permissionNeeded {
				case domain.PermissionRead, domain.PermissionStats:
					hasPermission = membership.CanReadTriggers()
				case domain.PermissionHit:
					hasPermission = membership.CanHitTriggers()
				case domain.PermissionManage:
					hasPermission = membership.CanManageTriggers()
				}

				if hasPermission {
					tenantTriggers, err := s.triggerRepo.GetByOwner(ctx, string(domain.OwnerTypeTenant), membership.TenantID)
					if err == nil {
						for _, t := range tenantTriggers {
							ids = append(ids, t.ID)
							if len(ids) >= MaxAccessibleTriggers {
								return uniqueUUIDs(ids), nil
							}
						}
					}
				}
			}
		}
	}

	// Remove duplicates
	return uniqueUUIDs(ids), nil
}

// GetEffectivePermissions returns all effective permissions the subject has on a trigger
func (s *AuthorizationService) GetEffectivePermissions(
	ctx context.Context,
	subject *AuthSubject,
	triggerID uuid.UUID,
) ([]domain.Action, error) {
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return nil, ErrResourceNotFound
	}

	var actions []domain.Action

	// Owner has all permissions
	if trigger.IsDirectOwner(subject.AccountID) {
		return []domain.Action{
			domain.ActionRead,
			domain.ActionWrite,
			domain.ActionDelete,
			domain.ActionHit,
			domain.ActionStats,
			domain.ActionShare,
			domain.ActionManage,
			domain.ActionTransfer,
		}, nil
	}

	// Tenant members with manage role get all permissions on tenant-owned triggers
	if trigger.OwnerType == domain.OwnerTypeTenant && s.tenantMemberRepo != nil && subject.IsAuthenticated() {
		member, err := s.tenantMemberRepo.GetMembership(ctx, trigger.OwnerID, subject.AccountID)
		if err == nil && member != nil && member.CanManageTriggers() {
			return []domain.Action{
				domain.ActionRead,
				domain.ActionWrite,
				domain.ActionDelete,
				domain.ActionHit,
				domain.ActionStats,
				domain.ActionShare,
				domain.ActionManage,
				domain.ActionTransfer,
			}, nil
		}
		// A member without the manage role (viewer) still reads the data of the
		// tenant's triggers, like canAccessTriggerInternal says (BEC-189).
		if err == nil && member != nil && member.CanReadTriggers() {
			actions = append(actions, domain.ActionRead, domain.ActionStats)
		}
	}

	// Check access grants
	if subject.IsAuthenticated() {
		access, err := s.triggerAccessRepo.GetAccess(ctx, trigger.ID, getSubjectType(subject), subject.AccountID)
		if err == nil && access != nil {
			if access.CanRead() || access.CanManage() {
				actions = appendMissingActions(actions, domain.ActionRead, domain.ActionStats)
			}
			if access.CanHit() || access.CanManage() {
				actions = appendMissingActions(actions, domain.ActionHit)
			}
			if access.CanManage() {
				actions = appendMissingActions(actions, domain.ActionWrite, domain.ActionDelete, domain.ActionShare)
			}
		}
	}

	// Public trigger permissions
	if trigger.IsPublic() && !s.publicTriggersDisabled {
		if !containsAction(actions, domain.ActionRead) {
			actions = append(actions, domain.ActionRead, domain.ActionStats)
		}
		if trigger.AllowPublicEvents && !containsAction(actions, domain.ActionHit) {
			actions = append(actions, domain.ActionHit)
		}
	}

	return actions, nil
}

// RequirePermission returns an error if the subject doesn't have the required permission
func (s *AuthorizationService) RequirePermission(
	ctx context.Context,
	subject *AuthSubject,
	triggerID uuid.UUID,
	action domain.Action,
) error {
	can, err := s.CanAccessTrigger(ctx, subject, triggerID, action)
	if err != nil {
		return fmt.Errorf("authorization.RequirePermission: %w", err)
	}
	if !can {
		return fmt.Errorf("authorization.RequirePermission: %w", ErrForbidden)
	}
	return nil
}

// RequireOwnership returns an error if the subject doesn't own the trigger
func (s *AuthorizationService) RequireOwnership(
	ctx context.Context,
	subject *AuthSubject,
	triggerID uuid.UUID,
) error {
	owns, err := s.CheckTriggerOwnership(ctx, subject, triggerID)
	if err != nil {
		return fmt.Errorf("authorization.RequireOwnership: %w", err)
	}
	if !owns {
		return fmt.Errorf("authorization.RequireOwnership: %w", ErrForbidden)
	}
	return nil
}

// Helper functions

func getSubjectType(subject *AuthSubject) string {
	if subject.Type == "api_key" {
		return domain.SubjectTypeAPIKey
	}
	return domain.SubjectTypeAccount
}

func actionToPermission(action domain.Action) string {
	switch action {
	case domain.ActionRead:
		return domain.PermissionRead
	case domain.ActionStats:
		return domain.PermissionStats
	case domain.ActionHit:
		return domain.PermissionHit
	case domain.ActionWrite, domain.ActionDelete, domain.ActionShare, domain.ActionManage, domain.ActionTransfer:
		return domain.PermissionManage
	default:
		return domain.PermissionRead
	}
}

func uniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool)
	result := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

// appendMissingActions appends the actions that are not in the list yet.
func appendMissingActions(actions []domain.Action, more ...domain.Action) []domain.Action {
	for _, a := range more {
		if !containsAction(actions, a) {
			actions = append(actions, a)
		}
	}
	return actions
}

func containsAction(actions []domain.Action, target domain.Action) bool {
	for _, a := range actions {
		if a == target {
			return true
		}
	}
	return false
}
