package service

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

var (
	ErrPaneNotFound         = errors.New("pane not found")
	ErrPaneForbidden        = errors.New("pane access forbidden")
	ErrPaneInvalidScopeType = errors.New("invalid pane scope type")
	ErrPaneInvalidName      = errors.New("invalid pane name")
	ErrPaneInvalidConfig    = errors.New("invalid pane config")
	ErrPaneInvalidWidth     = errors.New("invalid pane width")
	ErrPaneInvalidOrder     = errors.New("invalid pane order")
	// ErrPanePublicScope rejects a public pane that is not attached to a trigger.
	ErrPanePublicScope = errors.New("only a pane of a trigger can be public")
	// ErrPanePublicSystemKey rejects a public pane that reads a server-generated ("_") key.
	ErrPanePublicSystemKey = errors.New("a public pane cannot use a server-generated key")
)

// PaneService handles Explore pane CRUD and scope authorization.
type PaneService struct {
	paneRepo  port.PaneRepository
	authz     *AuthorizationService
	groupRepo port.GroupRepository

	tenantMemberRepo port.TenantMemberRepository

	// Optional, set by WithDefaultPanes: sources of the default Overview panes.
	eventRepo   port.EventRepository
	triggerRepo port.TriggerRepository
}

// NewPaneService creates a new PaneService.
func NewPaneService(paneRepo port.PaneRepository, authz *AuthorizationService, groupRepo port.GroupRepository) *PaneService {
	return &PaneService{
		paneRepo:  paneRepo,
		authz:     authz,
		groupRepo: groupRepo,
	}
}

// WithTenantMemberRepo sets the tenant member repository so tenant members can
// attach panes to their tenant's groups.
func (s *PaneService) WithTenantMemberRepo(repo port.TenantMemberRepository) *PaneService {
	s.tenantMemberRepo = repo
	return s
}

// WithDefaultPanes enables the default Overview panes: the metadata schema of the
// scope (read from the event repository, group triggers from the trigger
// repository) picks the fields of the default bars and heatmap panes.
func (s *PaneService) WithDefaultPanes(eventRepo port.EventRepository, triggerRepo port.TriggerRepository) *PaneService {
	s.eventRepo = eventRepo
	s.triggerRepo = triggerRepo
	return s
}

// Create creates a pane on a trigger or group the account can access.
func (s *PaneService) Create(
	ctx context.Context,
	accountID uuid.UUID,
	scopeType domain.PaneScopeType,
	scopeID uuid.UUID,
	name string,
	config domain.PaneConfig,
) (*domain.Pane, error) {
	if err := s.authorizeScope(ctx, accountID, scopeType, scopeID); err != nil {
		return nil, err
	}
	if err := validatePaneName(name); err != nil {
		return nil, err
	}
	if err := validatePaneConfig(config); err != nil {
		return nil, err
	}

	pane := domain.NewPane(accountID, scopeType, scopeID, name, config)
	if err := s.paneRepo.Create(ctx, pane); err != nil {
		return nil, fmt.Errorf("pane.Create: %w", err)
	}
	return pane, nil
}

// ListByScope returns the account's panes attached to a trigger or group.
func (s *PaneService) ListByScope(
	ctx context.Context,
	accountID uuid.UUID,
	scopeType domain.PaneScopeType,
	scopeID uuid.UUID,
) ([]*domain.Pane, error) {
	if err := s.authorizeScope(ctx, accountID, scopeType, scopeID); err != nil {
		return nil, err
	}

	if err := s.ensureDefaultPanes(ctx, accountID, scopeType, scopeID); err != nil {
		return nil, err
	}

	panes, err := s.paneRepo.ListByScope(ctx, accountID, string(scopeType), scopeID)
	if err != nil {
		return nil, fmt.Errorf("pane.ListByScope: %w", err)
	}
	if panes == nil {
		return []*domain.Pane{}, nil
	}
	return panes, nil
}

// Get returns a pane owned by the account.
func (s *PaneService) Get(ctx context.Context, accountID uuid.UUID, paneID uuid.UUID) (*domain.Pane, error) {
	pane, err := s.paneRepo.Get(ctx, paneID)
	if err != nil {
		return nil, fmt.Errorf("pane.Get: %w", err)
	}
	if pane == nil || pane.AccountID != accountID {
		return nil, ErrPaneNotFound
	}
	return pane, nil
}

// Update partially updates a pane's name, config, width, or public flag. Only the
// provided fields are written, so concurrent PATCHes do not clobber each other.
//
// Making a pane public needs a trigger-scoped pane and the manage right on that
// trigger, and a config free of server-generated keys (see validatePublicPane); the
// same config rule applies to a config change on a pane that is already public.
// Any change to a pane that is public (name, config, width) asks for the manage right
// too, not only the flip. Making it private again asks the owner for nothing.
//
// Another account can do one thing to a pane it does not own: take it down (see
// takeDown), with a request whose only field is public=false.
func (s *PaneService) Update(
	ctx context.Context,
	accountID uuid.UUID,
	paneID uuid.UUID,
	name *string,
	config *domain.PaneConfig,
	width *domain.PaneWidth,
	public *bool,
) (*domain.Pane, error) {
	if width != nil && !domain.ValidatePaneWidth(string(*width)) {
		return nil, fmt.Errorf("%w: %q", ErrPaneInvalidWidth, *width)
	}
	if name != nil {
		if err := validatePaneName(*name); err != nil {
			return nil, err
		}
	}
	if config != nil {
		if err := validatePaneConfig(*config); err != nil {
			return nil, err
		}
	}

	if name == nil && config == nil && width == nil && public == nil {
		return s.Get(ctx, accountID, paneID)
	}

	// Everything but a request that only makes the pane private is checked: the name,
	// the config and the width are all published by a public pane.
	if public == nil || *public {
		current, err := s.Get(ctx, accountID, paneID)
		if err != nil {
			return nil, err
		}
		if err := s.checkPublicChange(ctx, accountID, current, config, public); err != nil {
			return nil, err
		}
	}

	pane, err := s.paneRepo.Update(ctx, paneID, accountID, port.PaneUpdate{
		Name:   name,
		Config: config,
		Width:  width,
		Public: public,
	})
	if err != nil {
		return nil, fmt.Errorf("pane.Update: %w", err)
	}
	if pane == nil {
		if name == nil && config == nil && width == nil && public != nil && !*public {
			return s.takeDown(ctx, accountID, paneID)
		}
		return nil, ErrPaneNotFound
	}
	return pane, nil
}

// takeDown makes private a public pane of a trigger the account can manage,
// whoever owns it. Every other case is ErrPaneNotFound, so a private pane of
// another account is never revealed.
func (s *PaneService) takeDown(ctx context.Context, accountID uuid.UUID, paneID uuid.UUID) (*domain.Pane, error) {
	current, err := s.paneRepo.Get(ctx, paneID)
	if err != nil {
		return nil, fmt.Errorf("pane.takeDown: %w", err)
	}
	if current == nil || !current.Public || current.ScopeType != domain.PaneScopeTrigger {
		return nil, ErrPaneNotFound
	}
	trigger, err := s.authz.triggerRepo.GetByID(ctx, current.ScopeID)
	if err != nil {
		return nil, fmt.Errorf("pane.takeDown: %w", err)
	}
	if trigger == nil {
		return nil, ErrPaneNotFound
	}
	can, err := canManageTrigger(ctx, s.authz, accountID, trigger)
	if err != nil {
		return nil, fmt.Errorf("pane.takeDown: %w", err)
	}
	if !can {
		return nil, ErrPaneNotFound
	}
	// Conditional write: nil when the owner made it private in the meantime.
	pane, err := s.paneRepo.MakePrivate(ctx, paneID)
	if err != nil {
		return nil, fmt.Errorf("pane.takeDown: %w", err)
	}
	if pane == nil {
		return nil, ErrPaneNotFound
	}
	return pane, nil
}

// canManageTrigger reports whether the account has the manage right on the
// trigger. A canceled context is returned as an error.
func canManageTrigger(ctx context.Context, authz *AuthorizationService, accountID uuid.UUID, trigger *domain.Trigger) (bool, error) {
	subject := &AuthSubject{Type: "account", AccountID: accountID}
	// Public visibility never grants manage, so this is the whole right.
	can := authz.HasPrivilegedAccess(ctx, subject, trigger, domain.ActionManage)
	// The membership and grant lookups deny on error: tell a timeout apart.
	if !can && ctx.Err() != nil {
		return false, ctx.Err()
	}
	return can, nil
}

// checkPublicChange applies the public rules to an update of the pane current: the
// pane as it will be after the update must be allowed to be public if it is.
func (s *PaneService) checkPublicChange(ctx context.Context, accountID uuid.UUID, current *domain.Pane, config *domain.PaneConfig, public *bool) error {
	willBePublic := current.Public
	if public != nil {
		willBePublic = *public
	}
	if !willBePublic {
		return nil
	}
	if current.ScopeType != domain.PaneScopeTrigger {
		return ErrPanePublicScope
	}
	subject := &AuthSubject{Type: "account", AccountID: accountID}
	can, err := s.authz.CanAccessTrigger(ctx, subject, current.ScopeID, domain.ActionManage)
	if err != nil {
		if errors.Is(err, ErrResourceNotFound) {
			return ErrPaneForbidden
		}
		return fmt.Errorf("pane.checkPublicChange: %w", err)
	}
	if !can {
		return ErrPaneForbidden
	}
	effective := current.Config
	if config != nil {
		effective = *config
	}
	return validatePublicPane(effective)
}

// validatePublicPane refuses a config a visitor must not read: an axis, the cross
// axis, a filter or the measure on a server-generated key (_source_ip, _user_agent,
// _geo_*), the rule GetScopedBreakdown applies to a public trigger. The list publishes
// the whole config, so every pane type is checked. @country is such a key (it reads
// _geo_country), except as an axis of the map, whose data comes from the geo endpoint.
func validatePublicPane(config domain.PaneConfig) error {
	if err := validatePublicFilter(config.Filters); err != nil {
		return fmt.Errorf("%w: filter", ErrPanePublicSystemKey)
	}
	for _, axis := range []string{config.Dimension, config.Cross} {
		if config.Viz == domain.PaneVizMap && axis == CountryDimension {
			continue
		}
		if domain.IsSystemMetadataKey(breakdownAxis(axis)) {
			return fmt.Errorf("%w: %q", ErrPanePublicSystemKey, axis)
		}
	}
	sumKey, err := ParseMeasure(config.Measure)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPaneInvalidConfig, err)
	}
	if domain.IsSystemMetadataKey(sumKey) {
		return fmt.Errorf("%w: %q", ErrPanePublicSystemKey, config.Measure)
	}
	return nil
}

// Reorder sets the display order of the account's panes of a scope: ids are the
// panes in their new order. Duplicate ids are rejected, and so is any id that is
// not a pane of the account in that scope (nothing is written then). Returns the
// scope's panes in their new order.
func (s *PaneService) Reorder(
	ctx context.Context,
	accountID uuid.UUID,
	scopeType domain.PaneScopeType,
	scopeID uuid.UUID,
	ids []uuid.UUID,
) ([]*domain.Pane, error) {
	if err := s.authorizeScope(ctx, accountID, scopeType, scopeID); err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > domain.PaneMaxReorderIDs {
		return nil, fmt.Errorf("%w: between 1 and %d pane ids expected", ErrPaneInvalidOrder, domain.PaneMaxReorderIDs)
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("%w: duplicate pane id %s", ErrPaneInvalidOrder, id)
		}
		seen[id] = struct{}{}
	}

	ok, err := s.paneRepo.Reorder(ctx, accountID, string(scopeType), scopeID, ids)
	if err != nil {
		return nil, fmt.Errorf("pane.Reorder: %w", err)
	}
	if !ok {
		return nil, ErrPaneNotFound
	}

	panes, err := s.paneRepo.ListByScope(ctx, accountID, string(scopeType), scopeID)
	if err != nil {
		return nil, fmt.Errorf("pane.Reorder: %w", err)
	}
	if panes == nil {
		return []*domain.Pane{}, nil
	}
	return panes, nil
}

// Delete removes a pane owned by the account.
func (s *PaneService) Delete(ctx context.Context, accountID uuid.UUID, paneID uuid.UUID) error {
	if _, err := s.Get(ctx, accountID, paneID); err != nil {
		return err
	}
	if err := s.paneRepo.Delete(ctx, paneID, accountID); err != nil {
		return fmt.Errorf("pane.Delete: %w", err)
	}
	return nil
}

// ListByAccount returns all panes of an account, most recently updated first.
func (s *PaneService) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error) {
	panes, err := s.paneRepo.ListByAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("pane.ListByAccount: %w", err)
	}
	if panes == nil {
		return []*domain.Pane{}, nil
	}
	return panes, nil
}

// authorizeScope checks that the account can read the trigger or the group.
//
// Panes are the account's own view configuration, so attaching one is a read
// action, like for triggers: the owner of a personal group or any member of the
// tenant owning a tenant group (viewers included) may do it.
func (s *PaneService) authorizeScope(ctx context.Context, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID) error {
	switch scopeType {
	case domain.PaneScopeTrigger:
		subject := &AuthSubject{Type: "account", AccountID: accountID}
		can, err := s.authz.CanAccessTrigger(ctx, subject, scopeID, domain.ActionRead)
		if err != nil {
			if errors.Is(err, ErrResourceNotFound) {
				return ErrPaneForbidden
			}
			return fmt.Errorf("pane.authorizeScope: %w", err)
		}
		if !can {
			return ErrPaneForbidden
		}
		return nil
	case domain.PaneScopeGroup:
		group, err := s.groupRepo.GetByID(ctx, scopeID)
		if err != nil {
			return fmt.Errorf("pane.authorizeScope: %w", err)
		}
		if group == nil {
			return ErrPaneForbidden
		}
		switch group.OwnerType {
		case domain.OwnerTypeAccount:
			if group.OwnerID != accountID {
				return ErrPaneForbidden
			}
		case domain.OwnerTypeTenant:
			if err := requireTenantMembership(ctx, s.tenantMemberRepo, accountID, group.OwnerID); err != nil {
				if errors.Is(err, ErrTenantForbidden) {
					return ErrPaneForbidden
				}
				return fmt.Errorf("pane.authorizeScope: %w", err)
			}
		default:
			return ErrPaneForbidden
		}
		return nil
	default:
		return ErrPaneInvalidScopeType
	}
}

func validatePaneName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: required", ErrPaneInvalidName)
	}
	if utf8.RuneCountInString(name) > domain.PaneMaxNameLen {
		return fmt.Errorf("%w: max %d characters", ErrPaneInvalidName, domain.PaneMaxNameLen)
	}
	return nil
}

func validatePaneConfig(config domain.PaneConfig) error {
	if err := config.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrPaneInvalidConfig, err)
	}
	return nil
}
