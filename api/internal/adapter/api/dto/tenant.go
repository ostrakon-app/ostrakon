package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// --- Request DTOs ---

// CreateTenantRequest represents the create tenant request body
type CreateTenantRequest struct {
	Name        string  `json:"name" example:"My Organization"`
	Slug        string  `json:"slug,omitempty" example:"my-org"`
	Description *string `json:"description,omitempty" example:"My organization description"`
	// Color is a user-chosen hex value, stored as-is. The web remaps it to an
	// os-* chart token for display; it is data, not an os-* theme token.
	Color string `json:"color,omitempty" example:"#6366f1"`
}

// UpdateTenantRequest represents the update tenant request body
type UpdateTenantRequest struct {
	Name        *string  `json:"name,omitempty" example:"Updated Name"`
	Description **string `json:"description,omitempty" example:"Updated description"`
	// Color follows the same hex rule as CreateTenantRequest. An empty string
	// clears the colour; nil leaves it untouched.
	Color *string `json:"color,omitempty" example:"#6366f1"`
}

// DeleteTenantRequest represents the delete tenant request body
type DeleteTenantRequest struct {
	// TransferTriggers moves the tenant's triggers to the owner's personal account
	// (private, out of any group) instead of deleting them with their events.
	// Defaults to false.
	TransferTriggers bool `json:"transfer_triggers" example:"true"`
}

// UpdateMemberRoleRequest represents the update member role request body
type UpdateMemberRoleRequest struct {
	Role string `json:"role" example:"admin"`
}

// CreateTenantInvitationRequest represents the create tenant invitation request body
type CreateTenantInvitationRequest struct {
	Role      string `json:"role" example:"member"`
	ExpiresIn int    `json:"expires_in,omitempty" validate:"omitempty,min=1,max=720" minimum:"1" maximum:"720" example:"168"` // in hours (not seconds), 1 to 720 (30 days), default 168 (7 days)
}

// TransferTriggerRequest represents the transfer trigger request body
type TransferTriggerRequest struct {
	TargetType string    `json:"target_type" example:"tenant"` // "account" or "tenant"
	TargetID   uuid.UUID `json:"target_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
}

// --- Response DTOs ---

// TenantResponse represents a tenant response
type TenantResponse struct {
	ID          uuid.UUID `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Name        string    `json:"name" example:"My Organization"`
	Slug        string    `json:"slug" example:"my-org"`
	Description *string   `json:"description,omitempty" example:"My organization description"`
	OwnerID     uuid.UUID `json:"owner_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Plan        string    `json:"plan" example:"free"`
	// Color is a user-chosen hex value (same data as groups.color and
	// triggers.color), not an os-* theme token. Empty when the tenant has none.
	Color        string    `json:"color" example:"#6366f1"`
	TriggerCount int       `json:"trigger_count" example:"3"`
	CreatedAt    time.Time `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
	UpdatedAt    time.Time `json:"updated_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
}

// NewTenantResponse creates a tenant response from domain
func NewTenantResponse(tenant *domain.Tenant) *TenantResponse {
	return &TenantResponse{
		ID:           tenant.ID,
		Name:         tenant.Name,
		Slug:         tenant.Slug,
		Description:  tenant.Description,
		OwnerID:      tenant.OwnerID,
		Plan:         string(tenant.Plan),
		Color:        tenant.Color,
		TriggerCount: tenant.TriggerCount,
		CreatedAt:    tenant.CreatedAt,
		UpdatedAt:    tenant.UpdatedAt,
	}
}

// TenantWithRoleResponse represents a tenant with the user's role
type TenantWithRoleResponse struct {
	TenantResponse
	Role string `json:"role" example:"admin"`
}

// NewTenantWithRoleResponse creates a tenant with role response
func NewTenantWithRoleResponse(tenant *domain.Tenant, member *domain.TenantMember) *TenantWithRoleResponse {
	return &TenantWithRoleResponse{
		TenantResponse: *NewTenantResponse(tenant),
		Role:           string(member.Role),
	}
}

// NewTenantWithRoleResponseFromRole creates a tenant with role response when
// only the role is at hand (list endpoint), not the membership row.
func NewTenantWithRoleResponseFromRole(tenant *domain.Tenant, role domain.TenantRole) *TenantWithRoleResponse {
	return &TenantWithRoleResponse{
		TenantResponse: *NewTenantResponse(tenant),
		Role:           string(role),
	}
}

// TenantMemberResponse represents a tenant member response
type TenantMemberResponse struct {
	ID        uuid.UUID  `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	TenantID  uuid.UUID  `json:"tenant_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	AccountID uuid.UUID  `json:"account_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Role      string     `json:"role" example:"member"`
	InvitedBy *uuid.UUID `json:"invited_by,omitempty" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	JoinedAt  time.Time  `json:"joined_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
	// DisplayName is the optional account display name; absent when unset.
	DisplayName *string `json:"display_name,omitempty" example:"Alice"`
}

// NewTenantMemberResponse creates a tenant member response from domain
func NewTenantMemberResponse(member *domain.TenantMember) *TenantMemberResponse {
	return &TenantMemberResponse{
		ID:          member.ID,
		TenantID:    member.TenantID,
		AccountID:   member.AccountID,
		Role:        string(member.Role),
		InvitedBy:   member.InvitedBy,
		JoinedAt:    member.JoinedAt,
		DisplayName: member.DisplayName,
	}
}

// TenantInvitationResponse represents a tenant invitation response
type TenantInvitationResponse struct {
	ID           uuid.UUID  `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	TenantID     uuid.UUID  `json:"tenant_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Token        string     `json:"token,omitempty" example:"abc123..."`
	TokenPreview string     `json:"token_preview,omitempty" example:"abc123..."`
	Role         string     `json:"role" example:"member"`
	CreatedBy    uuid.UUID  `json:"created_by" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	ExpiresAt    time.Time  `json:"expires_at" example:"2024-01-22T10:30:00Z" format:"date-time"`
	UsedBy       *uuid.UUID `json:"used_by,omitempty" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	UsedAt       *time.Time `json:"used_at,omitempty" example:"2024-01-16T10:30:00Z" format:"date-time"`
	CreatedAt    time.Time  `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
}

// NewTenantInvitationResponse creates a tenant invitation response from domain
func NewTenantInvitationResponse(invitation *domain.TenantInvitation) *TenantInvitationResponse {
	return &TenantInvitationResponse{
		ID:        invitation.ID,
		TenantID:  invitation.TenantID,
		Token:     invitation.Token,
		Role:      string(invitation.Role),
		CreatedBy: invitation.CreatedBy,
		ExpiresAt: invitation.ExpiresAt,
		UsedBy:    invitation.UsedBy,
		UsedAt:    invitation.UsedAt,
		CreatedAt: invitation.CreatedAt,
	}
}

// InvitationPreviewResponse represents invitation info for accept preview
type InvitationPreviewResponse struct {
	TenantID   uuid.UUID `json:"tenant_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	TenantName string    `json:"tenant_name" example:"My Organization"`
	TenantSlug string    `json:"tenant_slug" example:"my-org"`
	Role       string    `json:"role" example:"member"`
	ExpiresAt  time.Time `json:"expires_at" example:"2024-01-22T10:30:00Z" format:"date-time"`
	// InviterDisplayName is the inviter display name; absent when the inviter set none.
	InviterDisplayName *string `json:"inviter_display_name,omitempty" example:"Alice"`
}

// NewInvitationPreviewResponse creates an invitation preview response
func NewInvitationPreviewResponse(invitation *domain.TenantInvitation, tenant *domain.Tenant) *InvitationPreviewResponse {
	return &InvitationPreviewResponse{
		TenantID:           tenant.ID,
		TenantName:         tenant.Name,
		TenantSlug:         tenant.Slug,
		Role:               string(invitation.Role),
		ExpiresAt:          invitation.ExpiresAt,
		InviterDisplayName: invitation.InviterDisplayName,
	}
}
