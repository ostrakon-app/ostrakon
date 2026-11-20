package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

var (
	ErrTenantNotFound           = errors.New("tenant not found")
	ErrTenantSlugExists         = errors.New("tenant slug already exists")
	ErrTenantLimitReached       = errors.New("tenant limit reached for plan")
	ErrTenantForbidden          = errors.New("not authorized to access this tenant")
	ErrTransferNameConflict     = errors.New("trigger names conflict with the owner's triggers")
	ErrMemberNotFound           = errors.New("member not found")
	ErrAlreadyMember            = errors.New("account is already a member")
	ErrCannotRemoveOwner        = errors.New("cannot remove owner from tenant")
	ErrCannotChangeOwnerRole    = errors.New("cannot change owner role")
	ErrInvalidSlug              = errors.New("invalid slug format")
	ErrInvalidColor             = errors.New("invalid color format")
	ErrTriggerTransferForbidden = errors.New("not authorized to transfer trigger")
)

var slugRegex = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// colorRegex matches the hex colours the web feeds into style={{backgroundColor}}.
// Stored as data, not as a bc-* theme token.
var colorRegex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// validateColor accepts an empty colour (unset) or a #rrggbb hex value.
func validateColor(color string) error {
	if color == "" {
		return nil
	}
	if !colorRegex.MatchString(color) {
		return ErrInvalidColor
	}
	return nil
}

// TenantService handles tenant operations
type TenantService struct {
	tenantRepo     port.TenantRepository
	memberRepo     port.TenantMemberRepository
	invitationRepo port.TenantInvitationRepository
	accountRepo    port.AccountRepository
	triggerRepo    port.TriggerRepository
	streams        port.StreamRegistry
}

// NewTenantService creates a new tenant service
func NewTenantService(
	tenantRepo port.TenantRepository,
	memberRepo port.TenantMemberRepository,
	invitationRepo port.TenantInvitationRepository,
	accountRepo port.AccountRepository,
) *TenantService {
	return &TenantService{
		tenantRepo:     tenantRepo,
		memberRepo:     memberRepo,
		invitationRepo: invitationRepo,
		accountRepo:    accountRepo,
	}
}

// WithTriggerRepo sets the trigger repository for transfer operations
func (s *TenantService) WithTriggerRepo(repo port.TriggerRepository) *TenantService {
	s.triggerRepo = repo
	return s
}

// WithStreamRegistry enables closing a member's tenant-scoped SSE streams when
// their membership ends (removed or left), and dropping a transferred trigger
// from the streams that lose access to it.
func (s *TenantService) WithStreamRegistry(streams port.StreamRegistry) *TenantService {
	s.streams = streams
	return s
}

// revokeTriggerStreams drops a transferred trigger from the open streams whose
// account no longer has access under the new owner. The transfer is committed,
// so this is best-effort: streams are not closed, a member keeps every other
// trigger.
func (s *TenantService) revokeTriggerStreams(trigger *domain.Trigger) {
	if s.streams == nil {
		return
	}

	s.streams.RevokeTriggerAccess(trigger.ID, trigger.OwnerType, trigger.OwnerID)
}

// validateSlug validates the slug format
func validateSlug(slug string) error {
	if len(slug) < 3 || len(slug) > 50 {
		return ErrInvalidSlug
	}
	if !slugRegex.MatchString(slug) {
		return ErrInvalidSlug
	}
	return nil
}

// generateSlug creates a URL-friendly slug from a name
func generateSlug(name string) string {
	slug := strings.ToLower(name)
	slug = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "tenant"
	}
	return slug
}

// Create creates a new tenant
func (s *TenantService) Create(ctx context.Context, ownerID uuid.UUID, name string, slug string, description *string, color string) (*domain.Tenant, error) {
	// Validate color before touching the database
	if err := validateColor(color); err != nil {
		return nil, err
	}

	// Get account to check plan limits
	account, err := s.accountRepo.GetByID(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil {
		return nil, ErrAccountNotFound
	}

	// Check tenant count limit
	count, err := s.tenantRepo.CountByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to count tenants: %w", err)
	}

	if !account.CanCreateTenant(count) {
		telemetry.RecordQuotaRejection(account.Plan, telemetry.QuotaKindTenants, 1)
		return nil, ErrTenantLimitReached
	}

	// Generate slug if not provided
	if slug == "" {
		slug = generateSlug(name)
	}

	// Validate slug
	if err := validateSlug(slug); err != nil {
		return nil, err
	}

	// Check if slug already exists
	existing, err := s.tenantRepo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing tenant: %w", err)
	}
	if existing != nil {
		return nil, ErrTenantSlugExists
	}

	// Create tenant
	tenant := domain.NewTenant(ownerID, name, slug, description)
	tenant.Color = color
	if err := s.tenantRepo.Create(ctx, tenant); err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}

	// Add owner as a member with owner role
	member := domain.NewTenantMember(tenant.ID, ownerID, domain.TenantRoleOwner, nil)
	if err := s.memberRepo.Create(ctx, member); err != nil {
		// Rollback tenant creation on failure
		_ = s.tenantRepo.Delete(ctx, tenant.ID)
		return nil, fmt.Errorf("failed to create owner membership: %w", err)
	}

	return tenant, nil
}

// GetByID returns a tenant by ID
func (s *TenantService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	tenant, err := s.tenantRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}
	return tenant, nil
}

// GetBySlug returns a tenant by slug
func (s *TenantService) GetBySlug(ctx context.Context, slug string) (*domain.Tenant, error) {
	tenant, err := s.tenantRepo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}
	return tenant, nil
}

// GetByIDForAccount returns a tenant if the account is a member
func (s *TenantService) GetByIDForAccount(ctx context.Context, id uuid.UUID, accountID uuid.UUID) (*domain.Tenant, *domain.TenantMember, error) {
	tenant, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	member, err := s.memberRepo.GetMembership(ctx, id, accountID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to check membership: %w", err)
	}
	if member == nil {
		return nil, nil, ErrTenantForbidden
	}

	return tenant, member, nil
}

// TenantWithRole pairs a tenant with the calling account's role in it.
type TenantWithRole struct {
	Tenant *domain.Tenant
	Role   domain.TenantRole
}

// List returns all tenants where account is a member, with the account's role
// in each. Roles come from one batch read of the account's memberships, not
// one lookup per tenant.
func (s *TenantService) List(ctx context.Context, accountID uuid.UUID) ([]TenantWithRole, error) {
	tenants, err := s.tenantRepo.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenants: %w", err)
	}

	memberships, err := s.memberRepo.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to list memberships: %w", err)
	}
	roles := make(map[uuid.UUID]domain.TenantRole, len(memberships))
	for _, m := range memberships {
		roles[m.TenantID] = m.Role
	}

	result := make([]TenantWithRole, 0, len(tenants))
	for _, tenant := range tenants {
		role, ok := roles[tenant.ID]
		if !ok {
			// Membership removed between the two reads: the account no
			// longer has access.
			continue
		}
		result = append(result, TenantWithRole{Tenant: tenant, Role: role})
	}
	return result, nil
}

// Update updates a tenant's details
func (s *TenantService) Update(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, name *string, description **string, color *string) (*domain.Tenant, error) {
	tenant, member, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	// Only admin or owner can update tenant
	if !member.CanManageTenant() {
		return nil, ErrTenantForbidden
	}

	if name != nil && *name != "" {
		tenant.Name = *name
	}

	if description != nil {
		tenant.Description = *description
	}

	if color != nil {
		if err := validateColor(*color); err != nil {
			return nil, err
		}
		tenant.Color = *color
	}

	tenant.UpdatedAt = time.Now()

	if err := s.tenantRepo.Update(ctx, tenant); err != nil {
		return nil, fmt.Errorf("failed to update tenant: %w", err)
	}

	return tenant, nil
}

// TransferNameConflictError is returned by Delete when transferring the tenant's
// triggers collides with trigger names the owner already uses. It matches
// ErrTransferNameConflict and carries the colliding names.
type TransferNameConflictError struct {
	Names []string
}

func (e *TransferNameConflictError) Error() string { return ErrTransferNameConflict.Error() }

func (e *TransferNameConflictError) Unwrap() error { return ErrTransferNameConflict }

// Delete deletes a tenant (owner only). The triggers are transferred to the
// owner or deleted, and the tenant removed, in one repository transaction; the
// stream notifications go out only once it has committed.
func (s *TenantService) Delete(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, transferTriggers bool) error {
	tenant, member, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return err
	}

	// Only owner can delete tenant
	if member.Role != domain.TenantRoleOwner {
		return ErrTenantForbidden
	}

	deletion, err := s.tenantRepo.DeleteWithTriggers(ctx, tenantID, transferTriggers)
	if err != nil {
		var conflict *port.TransferNameConflictError
		if errors.As(err, &conflict) {
			return &TransferNameConflictError{Names: conflict.Names}
		}
		return fmt.Errorf("failed to delete tenant: %w", err)
	}

	// Committed: everything below is best-effort and cannot fail the call.
	if s.streams == nil {
		return nil
	}

	// A transferred trigger leaves the streams that lose access to it.
	for _, triggerID := range deletion.TransferredTriggerIDs {
		s.streams.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, tenant.OwnerID)
	}

	// A deleted trigger leaves every stream: its tenant no longer grants access,
	// and the row is gone, so the access check drops it from unscoped streams.
	for _, triggerID := range deletion.DeletedTriggerIDs {
		s.streams.RevokeTriggerAccess(triggerID, domain.OwnerTypeTenant, tenantID)
	}

	// Every member's streams resolved their subscriptions at connect and would
	// keep receiving the tenant's events, whether its triggers were transferred
	// or deleted. The members come from the transaction, not from before it.
	for _, memberID := range deletion.MemberIDs {
		s.streams.CloseTenantStreams(memberID, tenantID)
	}

	return nil
}

// --- Member Management ---

// ListMembers returns all members of a tenant
func (s *TenantService) ListMembers(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID) ([]*domain.TenantMember, error) {
	_, member, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	// Any member can view member list
	if !member.CanViewMembers() {
		return nil, ErrTenantForbidden
	}

	members, err := s.memberRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to list members: %w", err)
	}

	ids := make([]uuid.UUID, len(members))
	for i, m := range members {
		ids[i] = m.AccountID
	}
	names, err := s.accountRepo.GetDisplayNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to load display names: %w", err)
	}
	for _, m := range members {
		if name, ok := names[m.AccountID]; ok {
			m.DisplayName = &name
		}
	}

	return members, nil
}

// GetMember returns a specific member
func (s *TenantService) GetMember(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, memberID uuid.UUID) (*domain.TenantMember, error) {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	if !requestor.CanViewMembers() {
		return nil, ErrTenantForbidden
	}

	member, err := s.memberRepo.GetByID(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("failed to get member: %w", err)
	}
	if member == nil || member.TenantID != tenantID {
		return nil, ErrMemberNotFound
	}

	return member, nil
}

// UpdateMemberRole updates a member's role
func (s *TenantService) UpdateMemberRole(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, memberID uuid.UUID, role domain.TenantRole) (*domain.TenantMember, error) {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	// Only admin or owner can change roles
	if !requestor.CanManageMembers() {
		return nil, ErrTenantForbidden
	}

	member, err := s.memberRepo.GetByID(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("failed to get member: %w", err)
	}
	if member == nil || member.TenantID != tenantID {
		return nil, ErrMemberNotFound
	}

	// Cannot change owner's role
	if member.Role == domain.TenantRoleOwner {
		return nil, ErrCannotChangeOwnerRole
	}

	// Cannot promote to owner (owner is unique)
	if role == domain.TenantRoleOwner {
		return nil, ErrCannotChangeOwnerRole
	}

	// Verify requestor can manage both the target's current role and the new
	// role based on hierarchy (an admin cannot demote a peer admin)
	if !domain.CanManageRole(requestor.Role, member.Role) || !domain.CanManageRole(requestor.Role, role) {
		return nil, ErrTenantForbidden
	}

	if err := s.memberRepo.UpdateRole(ctx, memberID, role); err != nil {
		return nil, fmt.Errorf("failed to update member role: %w", err)
	}

	member.Role = role
	return member, nil
}

// RemoveMember removes a member from the tenant
func (s *TenantService) RemoveMember(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, memberID uuid.UUID) error {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return err
	}

	// Only admin or owner can remove members
	if !requestor.CanManageMembers() {
		return ErrTenantForbidden
	}

	member, err := s.memberRepo.GetByID(ctx, memberID)
	if err != nil {
		return fmt.Errorf("failed to get member: %w", err)
	}
	if member == nil || member.TenantID != tenantID {
		return ErrMemberNotFound
	}

	// Cannot remove owner
	if member.Role == domain.TenantRoleOwner {
		return ErrCannotRemoveOwner
	}

	// Verify requestor can manage the target's role based on hierarchy
	// (an admin cannot remove a peer admin)
	if !domain.CanManageRole(requestor.Role, member.Role) {
		return ErrTenantForbidden
	}

	if err := s.memberRepo.Delete(ctx, memberID); err != nil {
		return fmt.Errorf("failed to remove member: %w", err)
	}

	// The removed member's tenant-scoped streams resolved their subscriptions at
	// connect and would otherwise keep receiving this tenant's events.
	if s.streams != nil {
		s.streams.CloseTenantStreams(member.AccountID, tenantID)
	}

	return nil
}

// LeaveTenant allows a member to leave the tenant
func (s *TenantService) LeaveTenant(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID) error {
	_, member, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return err
	}

	// Owner cannot leave (must transfer or delete tenant)
	if member.Role == domain.TenantRoleOwner {
		return ErrCannotRemoveOwner
	}

	if err := s.memberRepo.Delete(ctx, member.ID); err != nil {
		return fmt.Errorf("failed to leave tenant: %w", err)
	}

	// The leaver's tenant-scoped streams resolved their subscriptions at connect
	// and would otherwise keep receiving this tenant's events.
	if s.streams != nil {
		s.streams.CloseTenantStreams(accountID, tenantID)
	}

	return nil
}

// --- Invitation Management ---

// CreateInvitation creates a new invitation
func (s *TenantService) CreateInvitation(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, role domain.TenantRole, expiresIn time.Duration) (*domain.TenantInvitation, error) {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	// Only admin or owner can invite
	if !requestor.CanInviteMembers() {
		return nil, ErrTenantForbidden
	}

	// Cannot create invitation for owner role
	if role == domain.TenantRoleOwner {
		return nil, ErrCannotChangeOwnerRole
	}

	// Verify requestor can grant the invited role based on hierarchy
	// (an admin cannot invite another admin)
	if !domain.CanManageRole(requestor.Role, role) {
		return nil, ErrTenantForbidden
	}

	// Default expiration: 7 days
	if expiresIn == 0 {
		expiresIn = 7 * 24 * time.Hour
	}

	invitation, err := domain.NewTenantInvitation(tenantID, role, accountID, expiresIn)
	if err != nil {
		return nil, fmt.Errorf("failed to create invitation: %w", err)
	}

	if err := s.invitationRepo.Create(ctx, invitation); err != nil {
		return nil, fmt.Errorf("failed to create invitation: %w", err)
	}

	return invitation, nil
}

// ListInvitations returns all invitations for a tenant
func (s *TenantService) ListInvitations(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID) ([]*domain.TenantInvitation, error) {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, err
	}

	if !requestor.CanInviteMembers() {
		return nil, ErrTenantForbidden
	}

	invitations, err := s.invitationRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to list invitations: %w", err)
	}

	return invitations, nil
}

// GetInvitationByToken returns an invitation by token (for accept flow)
func (s *TenantService) GetInvitationByToken(ctx context.Context, token string) (*domain.TenantInvitation, *domain.Tenant, error) {
	invitation, err := s.invitationRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get invitation: %w", err)
	}
	if invitation == nil {
		return nil, nil, ErrInvitationNotFound
	}

	if invitation.IsExpired() {
		return nil, nil, ErrInvitationExpired
	}

	if invitation.IsUsed() {
		return nil, nil, ErrInvitationAlreadyUsed
	}

	tenant, err := s.tenantRepo.GetByID(ctx, invitation.TenantID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get tenant: %w", err)
	}

	// Public preview: the inviter's display name is the only thing exposed about
	// the account.
	inviter, err := s.accountRepo.GetByID(ctx, invitation.CreatedBy)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get inviter: %w", err)
	}
	if inviter != nil && !inviter.IsPendingDeletion() {
		invitation.InviterDisplayName = inviter.DisplayName
	}

	return invitation, tenant, nil
}

// AcceptInvitation accepts an invitation and adds the account as a member
func (s *TenantService) AcceptInvitation(ctx context.Context, accountID uuid.UUID, token string) (*domain.TenantMember, error) {
	invitation, _, err := s.GetInvitationByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	// Re-check the inviter's current role: an invitation created before the
	// hierarchy fix, or by an inviter since demoted or removed, must not grant
	// a role the inviter can no longer manage. Fail closed as not found.
	inviter, err := s.memberRepo.GetMembership(ctx, invitation.TenantID, invitation.CreatedBy)
	if err != nil {
		return nil, fmt.Errorf("failed to check inviter membership: %w", err)
	}
	if inviter == nil || !domain.CanManageRole(inviter.Role, invitation.Role) {
		return nil, ErrInvitationNotFound
	}

	// Check if already a member
	existing, err := s.memberRepo.GetMembership(ctx, invitation.TenantID, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to check membership: %w", err)
	}
	if existing != nil {
		return nil, ErrAlreadyMember
	}

	// Claim the invitation first: MarkUsed is an atomic compare-and-set, so of N
	// concurrent accepts exactly one creates a membership.
	if err := s.invitationRepo.MarkUsed(ctx, invitation.ID, accountID); err != nil {
		if errors.Is(err, port.ErrInvitationUnavailable) {
			return nil, ErrInvitationAlreadyUsed
		}
		return nil, fmt.Errorf("failed to claim invitation: %w", err)
	}

	// Create membership
	member := domain.NewTenantMember(invitation.TenantID, accountID, invitation.Role, &invitation.CreatedBy)
	if err := s.memberRepo.Create(ctx, member); err != nil {
		return nil, fmt.Errorf("failed to create membership: %w", err)
	}

	return member, nil
}

// RevokeInvitation revokes an invitation
func (s *TenantService) RevokeInvitation(ctx context.Context, accountID uuid.UUID, tenantID uuid.UUID, invitationID uuid.UUID) error {
	_, requestor, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return err
	}

	if !requestor.CanInviteMembers() {
		return ErrTenantForbidden
	}

	// Scope the lookup to the tenant: an admin of another tenant must not be
	// able to revoke an invitation by guessing its ID
	invitation, err := s.invitationRepo.GetByID(ctx, invitationID)
	if err != nil {
		return fmt.Errorf("failed to get invitation: %w", err)
	}
	if invitation == nil || invitation.TenantID != tenantID {
		return ErrInvitationNotFound
	}

	// Verify requestor can manage the invited role based on hierarchy
	// (an admin cannot revoke an admin invitation created by the owner)
	if !domain.CanManageRole(requestor.Role, invitation.Role) {
		return ErrTenantForbidden
	}

	if err := s.invitationRepo.Delete(ctx, tenantID, invitationID); err != nil {
		return fmt.Errorf("failed to revoke invitation: %w", err)
	}

	return nil
}

// CleanupExpiredInvitations removes expired invitations
func (s *TenantService) CleanupExpiredInvitations(ctx context.Context) (int64, error) {
	count, err := s.invitationRepo.DeleteExpired(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to cleanup invitations: %w", err)
	}
	return count, nil
}

// --- Trigger Transfer ---

// TransferTriggerToTenant transfers a trigger from an account to a tenant
func (s *TenantService) TransferTriggerToTenant(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, tenantID uuid.UUID) error {
	if s.triggerRepo == nil {
		return errors.New("trigger repository not configured")
	}

	// Verify account owns the trigger
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return ErrTriggerNotFound
	}

	// Must be current owner
	if trigger.OwnerType != domain.OwnerTypeAccount || trigger.OwnerID != accountID {
		return ErrTriggerTransferForbidden
	}

	// Verify membership with appropriate role
	_, member, err := s.GetByIDForAccount(ctx, tenantID, accountID)
	if err != nil {
		return err
	}

	// Only admin or owner can receive triggers
	if !member.CanTransferTriggers() {
		return ErrTenantForbidden
	}

	// Update trigger ownership
	trigger.OwnerType = domain.OwnerTypeTenant
	trigger.OwnerID = tenantID
	trigger.AccountID = uuid.Nil // No direct account ownership
	trigger.Visibility = domain.VisibilityPrivate
	trigger.AllowPublicEvents = false // the table check requires a public trigger
	trigger.GroupID = nil             // Clear account group assignment on transfer
	trigger.UpdatedAt = time.Now()

	if err := s.triggerRepo.Update(ctx, trigger); err != nil {
		return fmt.Errorf("failed to transfer trigger: %w", err)
	}

	s.revokeTriggerStreams(trigger)

	return nil
}

// TransferTriggerToAccount transfers a trigger from a tenant to an account
func (s *TenantService) TransferTriggerToAccount(ctx context.Context, accountID uuid.UUID, triggerID uuid.UUID, targetAccountID uuid.UUID) error {
	if s.triggerRepo == nil {
		return errors.New("trigger repository not configured")
	}

	// Get trigger
	trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %w", err)
	}
	if trigger == nil {
		return ErrTriggerNotFound
	}

	// Must be tenant-owned
	if trigger.OwnerType != domain.OwnerTypeTenant {
		return ErrTriggerTransferForbidden
	}

	// Verify requestor has permission on the tenant
	_, member, err := s.GetByIDForAccount(ctx, trigger.OwnerID, accountID)
	if err != nil {
		return err
	}

	// Only admin or owner can transfer out
	if !member.CanTransferTriggers() {
		return ErrTenantForbidden
	}

	// Verify the target account exists before moving ownership
	target, err := s.accountRepo.GetByID(ctx, targetAccountID)
	if err != nil {
		return fmt.Errorf("failed to get target account: %w", err)
	}
	if target == nil {
		return ErrAccountNotFound
	}

	// Update trigger ownership
	trigger.OwnerType = domain.OwnerTypeAccount
	trigger.OwnerID = targetAccountID
	trigger.AccountID = targetAccountID // Update legacy field
	trigger.Visibility = domain.VisibilityPrivate
	trigger.AllowPublicEvents = false // the table check requires a public trigger
	trigger.GroupID = nil             // Clear group assignment on transfer
	trigger.UpdatedAt = time.Now()

	if err := s.triggerRepo.Update(ctx, trigger); err != nil {
		return fmt.Errorf("failed to transfer trigger: %w", err)
	}

	s.revokeTriggerStreams(trigger)

	return nil
}
