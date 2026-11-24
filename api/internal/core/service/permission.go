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
)

var (
	ErrAccessNotFound        = errors.New("access not found")
	ErrInvalidPermissions    = errors.New("invalid permissions")
	ErrInvitationNotFound    = errors.New("invitation not found")
	ErrInvitationExpired     = errors.New("invitation has expired")
	ErrInvitationAlreadyUsed = errors.New("invitation has already been used")
	ErrCannotShareWithSelf   = errors.New("cannot share trigger with yourself")
)

// PermissionService handles permission checks and trigger access management
type PermissionService struct {
	triggerRepo    port.TriggerRepository
	accessRepo     port.TriggerAccessRepository
	invitationRepo port.TriggerInvitationRepository
	authzService   *AuthorizationService
	streams        port.StreamRegistry
}

// NewPermissionService creates a new permission service
func NewPermissionService(
	triggerRepo port.TriggerRepository,
	accessRepo port.TriggerAccessRepository,
	invitationRepo port.TriggerInvitationRepository,
) *PermissionService {
	return &PermissionService{
		triggerRepo:    triggerRepo,
		accessRepo:     accessRepo,
		invitationRepo: invitationRepo,
	}
}

// WithAuthorizationService sets the authorization service for centralized permission checks
func (s *PermissionService) WithAuthorizationService(authz *AuthorizationService) *PermissionService {
	s.authzService = authz
	return s
}

// WithStreamRegistry re-evaluates the open SSE streams of a trigger when one of
// its access grants is revoked: a stream whose account lost all access drops the
// trigger, one that only keeps the public visibility switches to the sanitized
// payload.
func (s *PermissionService) WithStreamRegistry(streams port.StreamRegistry) *PermissionService {
	s.streams = streams
	return s
}

// CanAccessTrigger checks if a subject can perform an action on a trigger
// Returns true if:
// 1. The subject is the owner of the trigger
// 2. The subject has been granted the required permission
func (s *PermissionService) CanAccessTrigger(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, permission string) (bool, error) {
	// Delegate to AuthorizationService when available (handles tenant membership, access grants, etc.)
	if s.authzService != nil {
		subject := &AuthSubject{
			Type:      "account",
			AccountID: accountID,
		}
		action := permissionToAction(permission)
		return s.authzService.CanAccessTrigger(ctx, subject, triggerID, action)
	}

	// Fallback: direct ownership + manual access grant check (backward compat)
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return false, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return false, ErrTriggerNotFound
	}

	// Owner has all permissions
	if trigger.IsDirectOwner(accountID) {
		return true, nil
	}

	// Check if account has been granted access
	return s.accessRepo.CheckPermission(ctx, triggerID, domain.SubjectTypeAccount, accountID, permission)
}

// IsOwner checks if an account owns a trigger
func (s *PermissionService) IsOwner(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID) (bool, error) {
	// Delegate to AuthorizationService when available (handles tenant ownership)
	if s.authzService != nil {
		subject := &AuthSubject{
			Type:      "account",
			AccountID: accountID,
		}
		return s.authzService.CheckTriggerOwnership(ctx, subject, triggerID)
	}

	// Fallback: direct ownership check only (backward compat)
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return false, fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return false, nil
	}
	return trigger.IsDirectOwner(accountID), nil
}

// GrantAccess grants access to a trigger for another account
func (s *PermissionService) GrantAccess(ctx context.Context, triggerID uuid.UUID, grantedBy uuid.UUID, targetAccountID uuid.UUID, permissions []string) (*domain.TriggerAccess, error) {
	// Validate permissions
	if !domain.ValidatePermissions(permissions) {
		return nil, ErrInvalidPermissions
	}

	// Verify granter owns the trigger
	isOwner, err := s.IsOwner(ctx, grantedBy, triggerID)
	if err != nil {
		return nil, err
	}
	if !isOwner {
		return nil, ErrTriggerForbidden
	}

	// Cannot share with self
	if grantedBy == targetAccountID {
		return nil, ErrCannotShareWithSelf
	}

	// Create access grant
	access := domain.NewTriggerAccess(triggerID, domain.SubjectTypeAccount, targetAccountID, permissions, grantedBy)

	if err := s.accessRepo.Grant(ctx, access); err != nil {
		return nil, fmt.Errorf("failed to grant access: %w", err)
	}

	return access, nil
}

// RevokeAccess revokes access to a trigger
func (s *PermissionService) RevokeAccess(ctx context.Context, triggerID uuid.UUID, revokedBy uuid.UUID, accessID uuid.UUID) error {
	// Verify revoker owns the trigger
	isOwner, err := s.IsOwner(ctx, revokedBy, triggerID)
	if err != nil {
		return err
	}
	if !isOwner {
		return ErrTriggerForbidden
	}

	// Get access to verify it's for this trigger
	access, err := s.accessRepo.GetByID(ctx, accessID)
	if err != nil {
		return fmt.Errorf("failed to get access: %w", err)
	}
	if access == nil || access.TriggerID != triggerID {
		return ErrAccessNotFound
	}

	if err := s.accessRepo.RevokeByID(ctx, accessID); err != nil {
		return err
	}

	s.revokeTriggerStreams(ctx, triggerID)
	return nil
}

// revokeTriggerStreams makes the open streams of the trigger re-evaluate their
// access after a grant revocation, on every instance. The revocation is
// committed, so this is best-effort: a lookup failure is only logged.
func (s *PermissionService) revokeTriggerStreams(ctx context.Context, triggerID uuid.UUID) {
	if s.streams == nil {
		return
	}

	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil || trigger == nil {
		slog.Warn("failed to reload trigger after access revocation, streams not re-evaluated",
			"trigger_id", triggerID, "error", err)
		return
	}
	s.streams.RevokeTriggerAccess(trigger.ID, trigger.OwnerType, trigger.OwnerID)
}

// ListAccess lists all access grants for a trigger
func (s *PermissionService) ListAccess(ctx context.Context, triggerID uuid.UUID, requesterID uuid.UUID) ([]*domain.TriggerAccess, error) {
	// Verify requester owns the trigger
	isOwner, err := s.IsOwner(ctx, requesterID, triggerID)
	if err != nil {
		return nil, err
	}
	if !isOwner {
		return nil, ErrTriggerForbidden
	}

	return s.accessRepo.GetByTrigger(ctx, triggerID)
}

// GetSharedTriggerIDs returns all trigger IDs that have been shared with an account
func (s *PermissionService) GetSharedTriggerIDs(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	accesses, err := s.accessRepo.GetBySubject(ctx, domain.SubjectTypeAccount, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get shared triggers: %w", err)
	}

	triggerIDs := make([]uuid.UUID, len(accesses))
	for i, access := range accesses {
		triggerIDs[i] = access.TriggerID
	}

	return triggerIDs, nil
}

// CreateInvitation creates a new invitation to share a trigger
func (s *PermissionService) CreateInvitation(ctx context.Context, triggerID uuid.UUID, createdBy uuid.UUID, permissions []string, expiresInHours int) (*domain.TriggerInvitation, error) {
	// Validate permissions
	if !domain.ValidatePermissions(permissions) {
		return nil, ErrInvalidPermissions
	}

	// Verify creator owns the trigger
	isOwner, err := s.IsOwner(ctx, createdBy, triggerID)
	if err != nil {
		return nil, err
	}
	if !isOwner {
		return nil, ErrTriggerForbidden
	}

	// Create invitation
	invitation, err := domain.NewTriggerInvitation(triggerID, permissions, createdBy, time.Duration(expiresInHours)*time.Hour)
	if err != nil {
		return nil, fmt.Errorf("failed to create invitation: %w", err)
	}

	if err := s.invitationRepo.Create(ctx, invitation); err != nil {
		return nil, fmt.Errorf("failed to save invitation: %w", err)
	}

	return invitation, nil
}

// AcceptInvitation accepts an invitation and grants access to the accepting account
func (s *PermissionService) AcceptInvitation(ctx context.Context, token string, acceptingAccountID uuid.UUID) (*domain.TriggerAccess, error) {
	// Get invitation
	invitation, err := s.invitationRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get invitation: %w", err)
	}
	if invitation == nil {
		return nil, ErrInvitationNotFound
	}

	// Check if invitation is valid
	if invitation.IsExpired() {
		return nil, ErrInvitationExpired
	}
	if invitation.IsUsed() {
		return nil, ErrInvitationAlreadyUsed
	}

	// Cannot accept own invitation
	if invitation.CreatedBy == acceptingAccountID {
		return nil, ErrCannotShareWithSelf
	}

	// Claim the invitation first: MarkUsed is an atomic compare-and-set, so of N
	// concurrent accepts exactly one proceeds to the grant. If the grant then
	// fails the invitation stays consumed (fail closed) and must be re-issued.
	if err := s.invitationRepo.MarkUsed(ctx, invitation.ID, acceptingAccountID); err != nil {
		if errors.Is(err, port.ErrInvitationUnavailable) {
			return nil, ErrInvitationAlreadyUsed
		}
		return nil, fmt.Errorf("failed to claim invitation: %w", err)
	}

	// Create access grant
	access := domain.NewTriggerAccess(
		invitation.TriggerID,
		domain.SubjectTypeAccount,
		acceptingAccountID,
		invitation.Permissions,
		invitation.CreatedBy,
	)

	if err := s.accessRepo.Grant(ctx, access); err != nil {
		return nil, fmt.Errorf("failed to grant access: %w", err)
	}

	return access, nil
}

// ListInvitations lists all invitations for a trigger
func (s *PermissionService) ListInvitations(ctx context.Context, triggerID uuid.UUID, requesterID uuid.UUID) ([]*domain.TriggerInvitation, error) {
	// Verify requester owns the trigger
	isOwner, err := s.IsOwner(ctx, requesterID, triggerID)
	if err != nil {
		return nil, err
	}
	if !isOwner {
		return nil, ErrTriggerForbidden
	}

	return s.invitationRepo.GetByTrigger(ctx, triggerID)
}

// DeleteInvitation deletes an invitation of a trigger the requester owns
func (s *PermissionService) DeleteInvitation(ctx context.Context, triggerID uuid.UUID, requesterID uuid.UUID, invitationID uuid.UUID) error {
	// Verify requester owns the trigger
	isOwner, err := s.IsOwner(ctx, requesterID, triggerID)
	if err != nil {
		return err
	}
	if !isOwner {
		return ErrTriggerForbidden
	}

	if err := s.invitationRepo.Delete(ctx, triggerID, invitationID); err != nil {
		if errors.Is(err, port.ErrInvitationNotFound) {
			return ErrInvitationNotFound
		}
		return fmt.Errorf("failed to delete invitation: %w", err)
	}
	return nil
}

// permissionToAction maps a permission string to a domain Action.
// This is used when delegating to AuthorizationService from the legacy permission-based API.
func permissionToAction(permission string) domain.Action {
	switch permission {
	case domain.PermissionHit:
		return domain.ActionHit
	case domain.PermissionStats:
		return domain.ActionStats
	case domain.PermissionManage:
		return domain.ActionManage
	case domain.PermissionRead:
		return domain.ActionRead
	default:
		return domain.ActionRead
	}
}
