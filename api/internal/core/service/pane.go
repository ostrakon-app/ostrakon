package service

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

var (
	ErrPaneNotFound         = errors.New("pane not found")
	ErrPaneForbidden        = errors.New("pane access forbidden")
	ErrPaneInvalidScopeType = errors.New("invalid pane scope type")
	ErrPaneInvalidName      = errors.New("invalid pane name")
	ErrPaneInvalidConfig    = errors.New("invalid pane config")
	ErrPaneInvalidWidth     = errors.New("invalid pane width")
	ErrPaneInvalidOrder     = errors.New("invalid pane order")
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
	pinned bool,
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

	pane := domain.NewPane(accountID, scopeType, scopeID, name, config, pinned)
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

// Update partially updates a pane's name, config, pinned state, or width. Only the
// provided fields are written, so concurrent PATCHes do not clobber each other.
func (s *PaneService) Update(
	ctx context.Context,
	accountID uuid.UUID,
	paneID uuid.UUID,
	name *string,
	config *domain.PaneConfig,
	pinned *bool,
	width *domain.PaneWidth,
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

	if name == nil && config == nil && pinned == nil && width == nil {
		return s.Get(ctx, accountID, paneID)
	}

	pane, err := s.paneRepo.Update(ctx, paneID, accountID, port.PaneUpdate{
		Name:   name,
		Config: config,
		Pinned: pinned,
		Width:  width,
	})
	if err != nil {
		return nil, fmt.Errorf("pane.Update: %w", err)
	}
	if pane == nil {
		return nil, ErrPaneNotFound
	}
	return pane, nil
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

// SetPinned pins or unpins a pane. A nil value toggles the current state
// atomically in the repository.
func (s *PaneService) SetPinned(ctx context.Context, accountID uuid.UUID, paneID uuid.UUID, pinned *bool) (*domain.Pane, error) {
	pane, err := s.paneRepo.SetPinned(ctx, paneID, accountID, pinned)
	if err != nil {
		return nil, fmt.Errorf("pane.SetPinned: %w", err)
	}
	if pane == nil {
		return nil, ErrPaneNotFound
	}
	return pane, nil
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

// ListPinned returns all pinned panes for an account.
func (s *PaneService) ListPinned(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error) {
	panes, err := s.paneRepo.ListPinnedByAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("pane.ListPinned: %w", err)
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
