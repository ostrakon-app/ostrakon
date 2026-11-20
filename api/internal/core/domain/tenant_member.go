package domain

import (
	"time"

	"github.com/google/uuid"
)

// TenantRole represents the role of a member within a tenant
type TenantRole string

const (
	TenantRoleOwner  TenantRole = "owner"  // Full control including deletion
	TenantRoleAdmin  TenantRole = "admin"  // Manage members and triggers
	TenantRoleMember TenantRole = "member" // Create triggers, use them
	TenantRoleViewer TenantRole = "viewer" // Read-only access
)

// TenantMember represents a user's membership in a tenant
type TenantMember struct {
	ID        uuid.UUID  `json:"id"`
	TenantID  uuid.UUID  `json:"tenant_id"`
	AccountID uuid.UUID  `json:"account_id"`
	Role      TenantRole `json:"role"`
	InvitedBy *uuid.UUID `json:"invited_by,omitempty"`
	JoinedAt  time.Time  `json:"joined_at"`
	// DisplayName is the account display name, filled when listing the members of
	// a tenant. Never persisted here.
	DisplayName *string `json:"-"`
}

// NewTenantMember creates a new tenant member
func NewTenantMember(tenantID, accountID uuid.UUID, role TenantRole, invitedBy *uuid.UUID) *TenantMember {
	return &TenantMember{
		ID:        uuid.New(),
		TenantID:  tenantID,
		AccountID: accountID,
		Role:      role,
		InvitedBy: invitedBy,
		JoinedAt:  time.Now(),
	}
}

// IsOwner returns true if the member is the owner
func (m *TenantMember) IsOwner() bool {
	return m.Role == TenantRoleOwner
}

// IsAdmin returns true if the member is an admin or owner
func (m *TenantMember) IsAdmin() bool {
	return m.Role == TenantRoleOwner || m.Role == TenantRoleAdmin
}

// CanManageMembers returns true if the member can invite/remove other members
func (m *TenantMember) CanManageMembers() bool {
	return m.IsAdmin()
}

// CanManageTriggers returns true if the member can create/update/delete triggers
func (m *TenantMember) CanManageTriggers() bool {
	return m.Role == TenantRoleOwner || m.Role == TenantRoleAdmin || m.Role == TenantRoleMember
}

// CanTransferTriggers returns true if the member can transfer trigger ownership
// into or out of the tenant. Transfers change ownership, so they are restricted
// to admins and owners; plain members keep CanManageTriggers for CRUD only.
func (m *TenantMember) CanTransferTriggers() bool {
	return m.IsAdmin()
}

// CanCreateTriggers returns true if the member can create triggers
func (m *TenantMember) CanCreateTriggers() bool {
	return m.CanManageTriggers()
}

// CanReadTriggers returns true if the member can view triggers
func (m *TenantMember) CanReadTriggers() bool {
	return true // All members can read
}

// CanHitTriggers returns true if the member can submit events
func (m *TenantMember) CanHitTriggers() bool {
	return m.Role != TenantRoleViewer
}

// CanDeleteTenant returns true if the member can delete the tenant
func (m *TenantMember) CanDeleteTenant() bool {
	return m.Role == TenantRoleOwner
}

// CanViewMembers returns true if the member can view the member list
func (m *TenantMember) CanViewMembers() bool {
	return true // All members can view the member list
}

// CanInviteMembers returns true if the member can create invitations
func (m *TenantMember) CanInviteMembers() bool {
	return m.IsAdmin()
}

// CanManageTenant returns true if the member can update tenant settings
func (m *TenantMember) CanManageTenant() bool {
	return m.IsAdmin()
}

// ValidateTenantRole checks if a role value is valid
func ValidateTenantRole(role string) bool {
	switch TenantRole(role) {
	case TenantRoleOwner, TenantRoleAdmin, TenantRoleMember, TenantRoleViewer:
		return true
	default:
		return false
	}
}

// IsValid checks if a TenantRole value is valid
func (r TenantRole) IsValid() bool {
	switch r {
	case TenantRoleOwner, TenantRoleAdmin, TenantRoleMember, TenantRoleViewer:
		return true
	default:
		return false
	}
}

// RoleHierarchy returns roles that a given role can manage
// Owner can manage all, Admin can manage Member and Viewer
var RoleHierarchy = map[TenantRole][]TenantRole{
	TenantRoleOwner:  {TenantRoleAdmin, TenantRoleMember, TenantRoleViewer},
	TenantRoleAdmin:  {TenantRoleMember, TenantRoleViewer},
	TenantRoleMember: {},
	TenantRoleViewer: {},
}

// CanManageRole checks if a role can manage another role
func CanManageRole(manager TenantRole, target TenantRole) bool {
	manageable, exists := RoleHierarchy[manager]
	if !exists {
		return false
	}
	for _, r := range manageable {
		if r == target {
			return true
		}
	}
	return false
}
