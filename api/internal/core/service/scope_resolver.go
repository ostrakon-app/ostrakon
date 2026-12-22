package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// Caps on the number of triggers one resolved scope may hold, applied after the
// access filter. Beyond them the scope is truncated, never refused.
const (
	// MaxScopeTriggersAll caps scope=all (same bound as GetAccessibleTriggerIDs).
	MaxScopeTriggersAll = MaxAccessibleTriggers
	// MaxScopeTriggers caps the owner and group scopes.
	MaxScopeTriggers = 500
	// MaxScopeTriggerIDs is the longest explicit trigger_ids list.
	MaxScopeTriggerIDs = 50
)

var (
	// ErrScopeNotFound hides a missing group or owner workspace and one the caller
	// may not see behind the same answer (404, no existence oracle).
	ErrScopeNotFound = errors.New("scope not found")
	// ErrInvalidScope rejects a scope that is not exactly one of the four forms, or a
	// trigger_ids list that is too long.
	ErrInvalidScope = errors.New("invalid scope")
)

// ScopeSpec names the set of triggers a multi-trigger read covers. Exactly one
// field must be set.
type ScopeSpec struct {
	// All is everything the caller sees: personal, organizations, shared by grant.
	All bool
	// Owner is one workspace: personal, or a tenant the caller belongs to. Triggers
	// shared with the caller by grant are not part of it, like GET /triggers?owner=.
	Owner *OwnerFilter
	// GroupID is the triggers of one group.
	GroupID *uuid.UUID
	// TriggerIDs is an explicit list, at most MaxScopeTriggerIDs.
	TriggerIDs []uuid.UUID
}

// ResolvedScope is the part of a scope the caller may read the data of.
type ResolvedScope struct {
	// Triggers in (created_at, id) order, so a truncated scope keeps the same set
	// from one call to the next (new triggers sort last).
	Triggers []*domain.Trigger
	// SkippedTriggerIDs are the requested trigger_ids that are missing or denied,
	// in request order. Always empty for the other forms.
	SkippedTriggerIDs []uuid.UUID
	// Truncated is true when more triggers were accessible than the cap kept.
	Truncated bool
	// PublicOnly holds the kept triggers the caller reads through their public
	// visibility alone: not owner, not tenant member, not grantee. Their
	// server-generated metadata (_source_ip, _user_agent, _geo_*) stays hidden, as
	// for an anonymous reader. Computed from the same lookups as access, no query.
	PublicOnly map[uuid.UUID]bool
	// Limited holds the PublicOnly triggers that also read like an anonymous
	// visitor as to how much (event age, field stats): all of them, except those
	// the account behind an API key holds a stats grant on. Resolve only.
	Limited map[uuid.UUID]bool
}

// ScopeResolver turns a ScopeSpec into the triggers a subject may read the data
// ("stats") of, loading memberships, grants and triggers in a constant number of
// queries whatever the size of the scope. It applies evalTriggerAccess, the rule
// AuthorizationService.CanAccessTrigger uses, on loaded data, plus one rule of its
// own: an API key reaches an organization's trigger only with tenant:read on it.
type ScopeResolver struct {
	triggerRepo       port.TriggerRepository
	triggerAccessRepo port.TriggerAccessRepository
	tenantMemberRepo  port.TenantMemberRepository
	groupRepo         port.GroupRepository
	// publicTriggersDisabled ignores the public visibility of the triggers
	// (public_triggers.enabled=false).
	publicTriggersDisabled bool
}

// WithPublicTriggersDisabled makes a public trigger readable only through
// ownership, membership or a grant, like AuthorizationService does.
func (r *ScopeResolver) WithPublicTriggersDisabled() *ScopeResolver {
	r.publicTriggersDisabled = true
	return r
}

// NewScopeResolver creates a ScopeResolver. tenantMemberRepo and groupRepo may be
// nil: organization triggers and group scopes are then denied.
func NewScopeResolver(
	triggerRepo port.TriggerRepository,
	triggerAccessRepo port.TriggerAccessRepository,
	tenantMemberRepo port.TenantMemberRepository,
	groupRepo port.GroupRepository,
) *ScopeResolver {
	return &ScopeResolver{
		triggerRepo:       triggerRepo,
		triggerAccessRepo: triggerAccessRepo,
		tenantMemberRepo:  tenantMemberRepo,
		groupRepo:         groupRepo,
	}
}

// Resolve returns the triggers of the scope the subject may read the data of.
// Inaccessible triggers are dropped. An inaccessible group or owner as a whole
// is ErrScopeNotFound. Queries issued: scope=all 3 (memberships, grants,
// triggers); owner 1 to 3; group 2 to 4; trigger_ids 1 to 3.
func (r *ScopeResolver) Resolve(ctx context.Context, subject *AuthSubject, spec ScopeSpec) (*ResolvedScope, error) {
	resolved, err := r.resolve(ctx, subject, spec, domain.ActionStats)
	if err != nil {
		return nil, err
	}
	resolved.Limited = r.limited(ctx, subject, resolved.PublicOnly)
	return resolved, nil
}

// limited returns the public-only triggers the account behind the subject has no
// grant on. An API key does not use the grants of its account to reach a trigger,
// but its account is still a grantee: on the single-trigger routes it keeps the
// whole history, so it does here too. A failed lookup keeps them all limited.
func (r *ScopeResolver) limited(ctx context.Context, subject *AuthSubject, publicOnly map[uuid.UUID]bool) map[uuid.UUID]bool {
	if subject.Type != "api_key" || len(publicOnly) == 0 {
		return publicOnly
	}
	accesses, err := r.triggerAccessRepo.GetBySubject(ctx, domain.SubjectTypeAccount, subject.AccountID)
	if err != nil {
		return publicOnly
	}
	limited := maps.Clone(publicOnly)
	for _, a := range accesses {
		if a.CanStats() || a.CanManage() {
			delete(limited, a.TriggerID)
		}
	}
	return limited
}

// ResolveAllReadable returns the triggers scope=all covers, filtered on read
// access instead of stats: the set a trigger list shows. Same candidates, same
// organization rule for API keys, same cap and order as Resolve.
func (r *ScopeResolver) ResolveAllReadable(ctx context.Context, subject *AuthSubject) (*ResolvedScope, error) {
	return r.resolve(ctx, subject, ScopeSpec{All: true}, domain.ActionRead)
}

func (r *ScopeResolver) resolve(ctx context.Context, subject *AuthSubject, spec ScopeSpec, action domain.Action) (*ResolvedScope, error) {
	if !subject.IsAuthenticated() {
		return nil, fmt.Errorf("scope.Resolve: %w", ErrUnauthorized)
	}
	if err := spec.validate(); err != nil {
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}

	st := &scopeState{r: r, subject: subject, action: action}
	var (
		candidates []*domain.Trigger
		limit      = MaxScopeTriggers
		requested  []uuid.UUID
	)
	switch {
	case spec.All:
		limit = MaxScopeTriggersAll
		members, err := st.loadMembers(ctx)
		if err != nil {
			return nil, err
		}
		tenantIDs := make([]uuid.UUID, 0, len(members))
		for id := range members {
			tenantIDs = append(tenantIDs, id)
		}
		grants, err := st.loadGrants(ctx)
		if err != nil {
			return nil, err
		}
		grantedIDs := make([]uuid.UUID, 0, len(grants))
		for id := range grants {
			grantedIDs = append(grantedIDs, id)
		}
		candidates, err = r.triggerRepo.GetByAccessSet(ctx, subject.AccountID, tenantIDs, grantedIDs)
		if err != nil {
			return nil, fmt.Errorf("scope.Resolve: %w", err)
		}

	case spec.Owner != nil:
		var err error
		if candidates, err = r.ownerTriggers(ctx, st, spec.Owner); err != nil {
			return nil, err
		}

	case spec.GroupID != nil:
		var err error
		if candidates, err = r.groupTriggers(ctx, st, *spec.GroupID); err != nil {
			return nil, err
		}

	default:
		requested = uniqueUUIDs(spec.TriggerIDs)
		var err error
		if candidates, err = r.triggerRepo.GetByIDs(ctx, requested); err != nil {
			return nil, fmt.Errorf("scope.Resolve: %w", err)
		}
	}

	if err := st.prepare(ctx, candidates); err != nil {
		return nil, err
	}
	allowed := make([]*domain.Trigger, 0, len(candidates))
	publicOnly := map[uuid.UUID]bool{}
	for _, t := range candidates {
		ok, viaPublic := st.allowed(t)
		if !ok {
			continue
		}
		allowed = append(allowed, t)
		if viaPublic {
			publicOnly[t.ID] = true
		}
	}

	sort.Slice(allowed, func(i, j int) bool {
		if !allowed[i].CreatedAt.Equal(allowed[j].CreatedAt) {
			return allowed[i].CreatedAt.Before(allowed[j].CreatedAt)
		}
		return bytes.Compare(allowed[i].ID[:], allowed[j].ID[:]) < 0
	})

	result := &ResolvedScope{Triggers: allowed, SkippedTriggerIDs: []uuid.UUID{}, PublicOnly: publicOnly}
	if len(allowed) > limit {
		result.Triggers = allowed[:limit]
		result.Truncated = true
		// Only the kept triggers count: a truncated one is never read.
		publicOnly = map[uuid.UUID]bool{}
		for _, t := range result.Triggers {
			if result.PublicOnly[t.ID] {
				publicOnly[t.ID] = true
			}
		}
		result.PublicOnly = publicOnly
	}

	if requested != nil {
		kept := make(map[uuid.UUID]bool, len(allowed))
		for _, t := range allowed {
			kept[t.ID] = true
		}
		for _, id := range requested {
			if !kept[id] {
				result.SkippedTriggerIDs = append(result.SkippedTriggerIDs, id)
			}
		}
	}
	return result, nil
}

func (s ScopeSpec) validate() error {
	forms := 0
	if s.All {
		forms++
	}
	if s.Owner != nil {
		forms++
	}
	if s.GroupID != nil {
		forms++
	}
	if s.TriggerIDs != nil {
		forms++
	}
	if forms != 1 {
		return ErrInvalidScope
	}
	if s.TriggerIDs != nil && (len(s.TriggerIDs) == 0 || len(s.TriggerIDs) > MaxScopeTriggerIDs) {
		return ErrInvalidScope
	}
	return nil
}

// ownerTriggers returns the candidates of an owner scope after checking the
// caller may see the workspace at all.
func (r *ScopeResolver) ownerTriggers(ctx context.Context, st *scopeState, owner *OwnerFilter) ([]*domain.Trigger, error) {
	if err := st.requireWorkspace(ctx, owner.OwnerType, owner.OwnerID); err != nil {
		return nil, err
	}
	triggers, err := r.triggerRepo.GetByOwner(ctx, string(owner.OwnerType), owner.OwnerID)
	if err != nil {
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}
	return triggers, nil
}

// groupTriggers returns the candidates of a group scope. A missing group and a
// group of someone else's workspace both are ErrScopeNotFound.
func (r *ScopeResolver) groupTriggers(ctx context.Context, st *scopeState, groupID uuid.UUID) ([]*domain.Trigger, error) {
	if r.groupRepo == nil {
		return nil, ErrScopeNotFound
	}
	group, err := r.groupRepo.GetByID(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}
	if group == nil {
		return nil, ErrScopeNotFound
	}
	if err := st.requireWorkspace(ctx, group.OwnerType, group.OwnerID); err != nil {
		return nil, err
	}
	triggers, err := r.triggerRepo.GetByOwnerAndGroup(ctx, string(group.OwnerType), group.OwnerID, groupID)
	if err != nil {
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}
	return triggers, nil
}

// scopeState carries the memberships and grants of one Resolve call, each loaded
// at most once.
type scopeState struct {
	r       *ScopeResolver
	subject *AuthSubject
	// action is what the subject must be allowed on a trigger to keep it.
	action domain.Action

	members map[uuid.UUID]*domain.TenantMember
	grants  map[uuid.UUID]*domain.TriggerAccess
}

// loadMembers loads the caller's memberships, keyed by tenant. Without a tenant
// repository it returns an empty map.
func (st *scopeState) loadMembers(ctx context.Context) (map[uuid.UUID]*domain.TenantMember, error) {
	if st.members != nil {
		return st.members, nil
	}
	st.members = map[uuid.UUID]*domain.TenantMember{}
	if st.r.tenantMemberRepo == nil {
		return st.members, nil
	}
	memberships, err := st.r.tenantMemberRepo.GetByAccountID(ctx, st.subject.AccountID)
	if err != nil {
		st.members = nil
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}
	for _, m := range memberships {
		st.members[m.TenantID] = m
	}
	return st.members, nil
}

// loadGrants loads the caller's grants, keyed by trigger.
func (st *scopeState) loadGrants(ctx context.Context) (map[uuid.UUID]*domain.TriggerAccess, error) {
	if st.grants != nil {
		return st.grants, nil
	}
	accesses, err := st.r.triggerAccessRepo.GetBySubject(ctx, getSubjectType(st.subject), st.subject.AccountID)
	if err != nil {
		return nil, fmt.Errorf("scope.Resolve: %w", err)
	}
	st.grants = make(map[uuid.UUID]*domain.TriggerAccess, len(accesses))
	for _, a := range accesses {
		st.grants[a.TriggerID] = a
	}
	return st.grants, nil
}

// requireWorkspace checks the caller may see a whole workspace. Personal: it is
// theirs. Tenant: an API key needs tenant:read on it and the account must be a
// member. Everything else is ErrScopeNotFound.
func (st *scopeState) requireWorkspace(ctx context.Context, ownerType domain.OwnerType, ownerID uuid.UUID) error {
	switch ownerType {
	case domain.OwnerTypeAccount:
		if ownerID != st.subject.AccountID {
			return ErrScopeNotFound
		}
		return nil
	case domain.OwnerTypeTenant:
		if !st.hasTenantReadScope(ownerID) {
			return ErrScopeNotFound
		}
		members, err := st.loadMembers(ctx)
		if err != nil {
			return err
		}
		if members[ownerID] == nil {
			return ErrScopeNotFound
		}
		return nil
	default:
		return ErrScopeNotFound
	}
}

// hasTenantReadScope is always true for a JWT. An API key needs tenant:read on
// the organization to reach any of its triggers.
func (st *scopeState) hasTenantReadScope(tenantID uuid.UUID) bool {
	if st.subject.Type != "api_key" {
		return true
	}
	return domain.MatchScope(st.subject.Scopes, domain.ScopeTenantRead(tenantID.String()))
}

// prepare loads, once, what allowed needs for the candidates: memberships when
// one is organization-owned, grants when one is not the caller's own.
func (st *scopeState) prepare(ctx context.Context, candidates []*domain.Trigger) error {
	needMembers, needGrants := false, false
	for _, t := range candidates {
		if t.OwnerType == domain.OwnerTypeTenant {
			needMembers = true
		}
		if !(t.OwnerType == domain.OwnerTypeAccount && t.OwnerID == st.subject.AccountID) {
			needGrants = true
		}
	}
	if needMembers {
		if _, err := st.loadMembers(ctx); err != nil {
			return err
		}
	}
	if needGrants {
		if _, err := st.loadGrants(ctx); err != nil {
			return err
		}
	}
	return nil
}

// allowed reports whether the subject may read the data of the trigger, and
// whether that is through its public visibility alone (publicOnly).
//
// An API key is stricter than AuthorizationService.CanAccessTrigger(stats) on an
// organization's trigger: it also needs tenant:read on the organization (the
// same rule as the organization workspace scope), even when its trigger scope
// matches. Kept on purpose: documented in docs/api.md.
func (st *scopeState) allowed(t *domain.Trigger) (ok, publicOnly bool) {
	lookups := accessLookups{
		tenantsAvailable: st.r.tenantMemberRepo != nil,
		publicDisabled:   st.r.publicTriggersDisabled,
		member: func() *domain.TenantMember {
			return st.members[t.OwnerID]
		},
		grant: func() (*domain.TriggerAccess, bool) {
			return st.grants[t.ID], true
		},
	}
	ok, publicOnly = evalTriggerAccessVia(st.subject, t, st.action, lookups)
	if !ok {
		return false, false
	}
	if t.OwnerType == domain.OwnerTypeTenant && !st.hasTenantReadScope(t.OwnerID) {
		return false, false
	}
	return true, publicOnly
}
