package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

var (
	ErrGroupNotFound      = errors.New("group not found")
	ErrGroupNameExists    = errors.New("group name already exists")
	ErrGroupForbidden     = errors.New("group does not belong to account")
	ErrGroupInvalidColor  = errors.New("invalid hex color format")
	ErrGroupInvalidIcon   = errors.New("icon is required")
	ErrGroupOwnerMismatch = errors.New("trigger and group must have the same owner")
)

var hexColorRegex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type GroupService struct {
	groupRepo        port.GroupRepository
	triggerRepo      port.TriggerRepository
	eventRepo        port.EventRepository
	tenantMemberRepo port.TenantMemberRepository
	tenantRepo       port.TenantRepository
	statsTimeout     time.Duration
}

// WithStatsTimeout sets the bound of one GetStats query. Zero or negative keeps
// DefaultStatsTimeout.
func (s *GroupService) WithStatsTimeout(d time.Duration) *GroupService {
	s.statsTimeout = d
	return s
}

// WithTenantRepo sets the tenant repository that names the organizations of an owner=all list.
func (s *GroupService) WithTenantRepo(repo port.TenantRepository) *GroupService {
	s.tenantRepo = repo
	return s
}

func NewGroupService(groupRepo port.GroupRepository, triggerRepo port.TriggerRepository, eventRepo port.EventRepository) *GroupService {
	return &GroupService{groupRepo: groupRepo, triggerRepo: triggerRepo, eventRepo: eventRepo}
}

// WithTenantMemberRepo sets the tenant member repository for owner-scoped lists.
func (s *GroupService) WithTenantMemberRepo(repo port.TenantMemberRepository) *GroupService {
	s.tenantMemberRepo = repo
	return s
}

// Create creates a new group. A nil owner (or an account owner) keeps the
// legacy personal behavior; a tenant owner creates a tenant-owned group after
// verifying the caller may manage that tenant's groups (not a viewer).
func (s *GroupService) Create(ctx context.Context, accountID uuid.UUID, owner *OwnerFilter, name, color, icon string) (*domain.Group, error) {
	if !hexColorRegex.MatchString(color) {
		return nil, ErrGroupInvalidColor
	}
	if icon == "" {
		return nil, ErrGroupInvalidIcon
	}

	ownerType := domain.OwnerTypeAccount
	ownerID := accountID

	if owner != nil && owner.OwnerType == domain.OwnerTypeTenant {
		if err := requireTenantManager(ctx, s.tenantMemberRepo, accountID, owner.OwnerID); err != nil {
			return nil, err
		}
		ownerType = domain.OwnerTypeTenant
		ownerID = owner.OwnerID
	}

	existing, err := s.groupRepo.GetByOwnerAndName(ctx, string(ownerType), ownerID, name)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing group: %w", err)
	}
	if existing != nil {
		return nil, ErrGroupNameExists
	}

	var group *domain.Group
	if ownerType == domain.OwnerTypeTenant {
		group = domain.NewTenantGroup(ownerID, name, color, icon)
	} else {
		group = domain.NewGroup(accountID, name, color, icon)
	}

	if err := s.groupRepo.Create(ctx, group); err != nil {
		return nil, fmt.Errorf("failed to create group: %w", err)
	}

	return group, nil
}

// GetByID returns a group by ID
func (s *GroupService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Group, error) {
	group, err := s.groupRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get group: %w", err)
	}
	if group == nil {
		return nil, ErrGroupNotFound
	}
	return group, nil
}

// GetByIDForAccount returns a group the account can read: its own personal
// group, or a tenant group when the account is a member of that tenant.
// Returns ErrGroupNotFound for missing and inaccessible groups (404-on-403).
func (s *GroupService) GetByIDForAccount(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Group, error) {
	return s.getForAction(ctx, id, accountID, domain.ActionRead)
}

// GetManageableByID returns a group the account may modify: its own personal
// group, or a tenant group when the account holds a role allowed to manage the
// tenant's groups (owner, admin, member; not viewer). Returns ErrGroupNotFound
// for missing and refused groups (404-on-403).
func (s *GroupService) GetManageableByID(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Group, error) {
	return s.getForAction(ctx, id, accountID, domain.ActionManage)
}

// getForAction returns a group by ID if the account may perform the action on it.
// Mutations must go through here with ActionManage: tenant membership alone
// (a viewer) is not enough to modify or delete a tenant group.
func (s *GroupService) getForAction(ctx context.Context, id uuid.UUID, accountID uuid.UUID, action domain.Action) (*domain.Group, error) {
	group, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	switch group.OwnerType {
	case domain.OwnerTypeAccount:
		if group.OwnerID != accountID {
			return nil, ErrGroupNotFound
		}
	case domain.OwnerTypeTenant:
		check := requireTenantMembership
		if action == domain.ActionManage {
			check = requireTenantManager
		}
		if err := check(ctx, s.tenantMemberRepo, accountID, group.OwnerID); err != nil {
			if errors.Is(err, ErrTenantForbidden) {
				return nil, ErrGroupNotFound
			}
			return nil, err
		}
	default:
		return nil, ErrGroupNotFound
	}

	return group, nil
}

// List returns all groups owned by an account
func (s *GroupService) List(ctx context.Context, accountID uuid.UUID) ([]*domain.Group, error) {
	groups, err := s.groupRepo.GetByOwner(ctx, string(domain.OwnerTypeAccount), accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to list groups: %w", err)
	}
	if groups == nil {
		return []*domain.Group{}, nil
	}
	return groups, nil
}

// ListByOwner returns the groups owned by a single workspace. A tenant filter
// requires the caller to be a member of that tenant.
func (s *GroupService) ListByOwner(ctx context.Context, accountID uuid.UUID, filter *OwnerFilter) ([]*domain.Group, error) {
	if filter == nil {
		return nil, fmt.Errorf("list groups by owner: %w", ErrInvalidOwnerFilter)
	}

	if filter.OwnerType == domain.OwnerTypeTenant {
		if err := requireTenantMembership(ctx, s.tenantMemberRepo, accountID, filter.OwnerID); err != nil {
			return nil, err
		}
	}

	groups, err := s.groupRepo.GetByOwner(ctx, string(filter.OwnerType), filter.OwnerID)
	if err != nil {
		return nil, fmt.Errorf("failed to list groups by owner: %w", err)
	}
	if groups == nil {
		return []*domain.Group{}, nil
	}
	return groups, nil
}

// Update partially updates a group's name, color, and/or icon
func (s *GroupService) Update(ctx context.Context, accountID uuid.UUID, groupID uuid.UUID, name *string, color *string, icon *string) (*domain.Group, error) {
	group, err := s.GetManageableByID(ctx, groupID, accountID)
	if err != nil {
		return nil, err
	}

	if name != nil && *name != "" && group.Name != *name {
		existing, err := s.groupRepo.GetByOwnerAndName(ctx, string(group.OwnerType), group.OwnerID, *name)
		if err != nil {
			return nil, fmt.Errorf("failed to check existing group name: %w", err)
		}
		if existing != nil && existing.ID != group.ID {
			return nil, ErrGroupNameExists
		}
		group.Name = *name
	}

	if color != nil {
		if !hexColorRegex.MatchString(*color) {
			return nil, ErrGroupInvalidColor
		}
		group.Color = *color
	}

	if icon != nil {
		if *icon == "" {
			return nil, ErrGroupInvalidIcon
		}
		group.Icon = *icon
	}

	group.UpdatedAt = time.Now()

	if err := s.groupRepo.Update(ctx, group); err != nil {
		return nil, fmt.Errorf("failed to update group: %w", err)
	}

	return group, nil
}

// Delete deletes a group after verifying the account may manage it
func (s *GroupService) Delete(ctx context.Context, accountID uuid.UUID, groupID uuid.UUID) error {
	_, err := s.GetManageableByID(ctx, groupID, accountID)
	if err != nil {
		return err
	}

	if err := s.groupRepo.Delete(ctx, groupID); err != nil {
		return fmt.Errorf("failed to delete group: %w", err)
	}

	return nil
}

// GetAccessibleByID returns a group the account can read. It is the read
// counterpart of GetManageableByID and shares its rules with GetByIDForAccount.
func (s *GroupService) GetAccessibleByID(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Group, error) {
	return s.getForAction(ctx, id, accountID, domain.ActionRead)
}

// GetTriggers returns all triggers that belong to the group. Personal groups
// resolve to the account's triggers, tenant groups to the tenant's triggers.
func (s *GroupService) GetTriggers(ctx context.Context, accountID uuid.UUID, groupID uuid.UUID) ([]*domain.Trigger, error) {
	group, err := s.GetAccessibleByID(ctx, groupID, accountID)
	if err != nil {
		return nil, err
	}

	triggers, err := s.triggerRepo.GetByOwnerAndGroup(ctx, string(group.OwnerType), group.OwnerID, groupID)
	if err != nil {
		return nil, fmt.Errorf("failed to get triggers for group: %w", err)
	}

	if triggers == nil {
		return []*domain.Trigger{}, nil
	}

	return triggers, nil
}

// GetTriggersForOwner returns the triggers belonging to a group owned by the
// given owner, without the account-only check of GetTriggers. It is used to
// compute trigger/event counts for owner-scoped group lists, where the owner
// has already been resolved and its membership validated.
func (s *GroupService) GetTriggersForOwner(ctx context.Context, groupID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) ([]*domain.Trigger, error) {
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("failed to get group: %w", err)
	}
	if group == nil || group.OwnerType != ownerType || group.OwnerID != ownerID {
		return nil, ErrGroupNotFound
	}

	triggers, err := s.triggerRepo.GetByOwnerAndGroup(ctx, string(ownerType), ownerID, groupID)
	if err != nil {
		return nil, fmt.Errorf("failed to get triggers for group: %w", err)
	}
	if triggers == nil {
		return []*domain.Trigger{}, nil
	}
	return triggers, nil
}

// GetStats returns aggregated event stats across all triggers in a group
func (s *GroupService) GetStats(ctx context.Context, accountID uuid.UUID, groupID uuid.UUID, from, to, interval string, filter map[string]interface{}) (*port.GroupStatsResult, error) {
	triggers, err := s.GetTriggers(ctx, accountID, groupID)
	if err != nil {
		return nil, err
	}

	triggerIDs := make([]uuid.UUID, 0, len(triggers))
	for _, t := range triggers {
		triggerIDs = append(triggerIDs, t.ID)
	}

	timeout := s.statsTimeout
	if timeout <= 0 {
		timeout = DefaultStatsTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result, err := s.eventRepo.GetStatsByTriggerIDs(ctx, port.GroupStatsQuery{
		TriggerIDs: triggerIDs,
		From:       from,
		To:         to,
		Interval:   interval,
		Filter:     filter,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, ErrScopedStatsTimeout
		}
		return nil, fmt.Errorf("failed to get group stats: %w", err)
	}

	return result, nil
}

// GetGeo returns event counts grouped by country and city across all triggers in a group
func (s *GroupService) GetGeo(ctx context.Context, accountID uuid.UUID, groupID uuid.UUID, from, to string, filter map[string]interface{}) (*port.GeoStatsResult, error) {
	triggers, err := s.GetTriggers(ctx, accountID, groupID)
	if err != nil {
		return nil, err
	}

	triggerIDs := make([]uuid.UUID, 0, len(triggers))
	for _, t := range triggers {
		triggerIDs = append(triggerIDs, t.ID)
	}

	result, err := s.eventRepo.GetGeoStats(ctx, port.GeoQuery{
		TriggerIDs: triggerIDs,
		From:       from,
		To:         to,
		Filter:     filter,
	})
	if err != nil {
		if errors.Is(err, port.ErrInvalidTimeRange) {
			return nil, ErrInvalidTimeRange
		}
		return nil, fmt.Errorf("failed to get group geo stats: %w", err)
	}

	return result, nil
}

// ValidateGroupAssignment checks that a trigger and group share the same owner
func (s *GroupService) ValidateGroupAssignment(trigger *domain.Trigger, group *domain.Group) error {
	if trigger.OwnerType != group.OwnerType || trigger.OwnerID != group.OwnerID {
		return ErrGroupOwnerMismatch
	}
	return nil
}
