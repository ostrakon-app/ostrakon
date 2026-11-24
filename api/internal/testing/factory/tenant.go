package factory

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// TenantBuilder provides a fluent interface for building Tenant test data
type TenantBuilder struct {
	tenant *domain.Tenant
}

// NewTenantBuilder creates a new TenantBuilder with sensible defaults
func NewTenantBuilder() *TenantBuilder {
	now := time.Now()
	return &TenantBuilder{
		tenant: &domain.Tenant{
			ID:        uuid.New(),
			Name:      "Test Tenant",
			Slug:      "test-tenant-" + uuid.New().String()[:8],
			OwnerID:   uuid.New(),
			Plan:      domain.PlanFree,
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
}

func (b *TenantBuilder) WithID(id uuid.UUID) *TenantBuilder {
	b.tenant.ID = id
	return b
}

func (b *TenantBuilder) WithName(name string) *TenantBuilder {
	b.tenant.Name = name
	return b
}

func (b *TenantBuilder) WithSlug(slug string) *TenantBuilder {
	b.tenant.Slug = slug
	return b
}

func (b *TenantBuilder) WithDescription(description string) *TenantBuilder {
	b.tenant.Description = &description
	return b
}

func (b *TenantBuilder) WithOwnerID(id uuid.UUID) *TenantBuilder {
	b.tenant.OwnerID = id
	return b
}

func (b *TenantBuilder) WithPlan(plan domain.PlanTier) *TenantBuilder {
	b.tenant.Plan = plan
	return b
}

func (b *TenantBuilder) WithColor(color string) *TenantBuilder {
	b.tenant.Color = color
	return b
}

func (b *TenantBuilder) WithTriggerCount(count int) *TenantBuilder {
	b.tenant.TriggerCount = count
	return b
}

func (b *TenantBuilder) Build() *domain.Tenant {
	return b.tenant
}

// TenantMemberBuilder provides a fluent interface for building TenantMember test data
type TenantMemberBuilder struct {
	member *domain.TenantMember
}

// NewTenantMemberBuilder creates a new TenantMemberBuilder with sensible defaults
func NewTenantMemberBuilder() *TenantMemberBuilder {
	return &TenantMemberBuilder{
		member: &domain.TenantMember{
			ID:        uuid.New(),
			TenantID:  uuid.New(),
			AccountID: uuid.New(),
			Role:      domain.TenantRoleMember,
			JoinedAt:  time.Now(),
		},
	}
}

func (b *TenantMemberBuilder) WithID(id uuid.UUID) *TenantMemberBuilder {
	b.member.ID = id
	return b
}

func (b *TenantMemberBuilder) WithTenantID(id uuid.UUID) *TenantMemberBuilder {
	b.member.TenantID = id
	return b
}

func (b *TenantMemberBuilder) WithAccountID(id uuid.UUID) *TenantMemberBuilder {
	b.member.AccountID = id
	return b
}

func (b *TenantMemberBuilder) WithRole(role domain.TenantRole) *TenantMemberBuilder {
	b.member.Role = role
	return b
}

func (b *TenantMemberBuilder) WithInvitedBy(id uuid.UUID) *TenantMemberBuilder {
	b.member.InvitedBy = &id
	return b
}

func (b *TenantMemberBuilder) AsOwner() *TenantMemberBuilder {
	b.member.Role = domain.TenantRoleOwner
	return b
}

func (b *TenantMemberBuilder) AsAdmin() *TenantMemberBuilder {
	b.member.Role = domain.TenantRoleAdmin
	return b
}

func (b *TenantMemberBuilder) AsMember() *TenantMemberBuilder {
	b.member.Role = domain.TenantRoleMember
	return b
}

func (b *TenantMemberBuilder) AsViewer() *TenantMemberBuilder {
	b.member.Role = domain.TenantRoleViewer
	return b
}

func (b *TenantMemberBuilder) Build() *domain.TenantMember {
	return b.member
}

// TenantInvitationBuilder provides a fluent interface for building TenantInvitation test data
type TenantInvitationBuilder struct {
	invitation *domain.TenantInvitation
}

// NewTenantInvitationBuilder creates a new TenantInvitationBuilder with sensible defaults
func NewTenantInvitationBuilder() *TenantInvitationBuilder {
	now := time.Now()
	return &TenantInvitationBuilder{
		invitation: &domain.TenantInvitation{
			ID:        uuid.New(),
			TenantID:  uuid.New(),
			Token:     "test-token-" + uuid.New().String()[:8],
			Role:      domain.TenantRoleMember,
			CreatedBy: uuid.New(),
			ExpiresAt: now.Add(7 * 24 * time.Hour),
			CreatedAt: now,
		},
	}
}

func (b *TenantInvitationBuilder) WithID(id uuid.UUID) *TenantInvitationBuilder {
	b.invitation.ID = id
	return b
}

func (b *TenantInvitationBuilder) WithTenantID(id uuid.UUID) *TenantInvitationBuilder {
	b.invitation.TenantID = id
	return b
}

func (b *TenantInvitationBuilder) WithToken(token string) *TenantInvitationBuilder {
	b.invitation.Token = token
	return b
}

func (b *TenantInvitationBuilder) WithRole(role domain.TenantRole) *TenantInvitationBuilder {
	b.invitation.Role = role
	return b
}

func (b *TenantInvitationBuilder) WithCreatedBy(id uuid.UUID) *TenantInvitationBuilder {
	b.invitation.CreatedBy = id
	return b
}

func (b *TenantInvitationBuilder) WithExpiresAt(t time.Time) *TenantInvitationBuilder {
	b.invitation.ExpiresAt = t
	return b
}

func (b *TenantInvitationBuilder) AsExpired() *TenantInvitationBuilder {
	b.invitation.ExpiresAt = time.Now().Add(-1 * time.Hour)
	return b
}

func (b *TenantInvitationBuilder) AsUsed(usedBy uuid.UUID) *TenantInvitationBuilder {
	now := time.Now()
	b.invitation.UsedBy = &usedBy
	b.invitation.UsedAt = &now
	return b
}

func (b *TenantInvitationBuilder) Build() *domain.TenantInvitation {
	return b.invitation
}

// Convenience functions

// ValidTenant creates a valid tenant owned by the specified account
func ValidTenant(ownerID uuid.UUID) *domain.Tenant {
	return NewTenantBuilder().WithOwnerID(ownerID).Build()
}

// ValidTenantMember creates a valid tenant member
func ValidTenantMember(tenantID, accountID uuid.UUID, role domain.TenantRole) *domain.TenantMember {
	return NewTenantMemberBuilder().
		WithTenantID(tenantID).
		WithAccountID(accountID).
		WithRole(role).
		Build()
}

// OwnerMember creates an owner member for a tenant
func OwnerMember(tenantID, accountID uuid.UUID) *domain.TenantMember {
	return ValidTenantMember(tenantID, accountID, domain.TenantRoleOwner)
}

// AdminMember creates an admin member for a tenant
func AdminMember(tenantID, accountID uuid.UUID) *domain.TenantMember {
	return ValidTenantMember(tenantID, accountID, domain.TenantRoleAdmin)
}

// ValidTenantInvitation creates a valid tenant invitation
func ValidTenantInvitation(tenantID, createdBy uuid.UUID) *domain.TenantInvitation {
	return NewTenantInvitationBuilder().
		WithTenantID(tenantID).
		WithCreatedBy(createdBy).
		Build()
}
