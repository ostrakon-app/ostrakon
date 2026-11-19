package factory

import (
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// TriggerAccessBuilder provides a fluent interface for building TriggerAccess test data
type TriggerAccessBuilder struct {
	access *domain.TriggerAccess
}

// NewTriggerAccessBuilder creates a new TriggerAccessBuilder with sensible defaults
func NewTriggerAccessBuilder() *TriggerAccessBuilder {
	return &TriggerAccessBuilder{
		access: &domain.TriggerAccess{
			ID:          uuid.New(),
			TriggerID:   uuid.New(),
			SubjectType: domain.SubjectTypeAccount,
			SubjectID:   uuid.New(),
			Permissions: []string{domain.PermissionRead},
			GrantedBy:   uuid.New(),
			CreatedAt:   time.Now(),
		},
	}
}

func (b *TriggerAccessBuilder) WithID(id uuid.UUID) *TriggerAccessBuilder {
	b.access.ID = id
	return b
}

func (b *TriggerAccessBuilder) WithTriggerID(id uuid.UUID) *TriggerAccessBuilder {
	b.access.TriggerID = id
	return b
}

func (b *TriggerAccessBuilder) WithSubjectType(subjectType string) *TriggerAccessBuilder {
	b.access.SubjectType = subjectType
	return b
}

func (b *TriggerAccessBuilder) WithSubjectID(id uuid.UUID) *TriggerAccessBuilder {
	b.access.SubjectID = id
	return b
}

func (b *TriggerAccessBuilder) WithPermissions(permissions []string) *TriggerAccessBuilder {
	b.access.Permissions = permissions
	return b
}

func (b *TriggerAccessBuilder) WithGrantedBy(id uuid.UUID) *TriggerAccessBuilder {
	b.access.GrantedBy = id
	return b
}

func (b *TriggerAccessBuilder) ForAccount(accountID uuid.UUID) *TriggerAccessBuilder {
	b.access.SubjectType = domain.SubjectTypeAccount
	b.access.SubjectID = accountID
	return b
}

func (b *TriggerAccessBuilder) ForAPIKey(apiKeyID uuid.UUID) *TriggerAccessBuilder {
	b.access.SubjectType = domain.SubjectTypeAPIKey
	b.access.SubjectID = apiKeyID
	return b
}

func (b *TriggerAccessBuilder) WithReadPermission() *TriggerAccessBuilder {
	b.access.Permissions = []string{domain.PermissionRead}
	return b
}

func (b *TriggerAccessBuilder) WithHitPermission() *TriggerAccessBuilder {
	b.access.Permissions = []string{domain.PermissionRead, domain.PermissionHit}
	return b
}

func (b *TriggerAccessBuilder) WithFullPermissions() *TriggerAccessBuilder {
	b.access.Permissions = []string{domain.PermissionRead, domain.PermissionHit, domain.PermissionManage}
	return b
}

func (b *TriggerAccessBuilder) Build() *domain.TriggerAccess {
	return b.access
}

// TriggerInvitationBuilder provides a fluent interface for building TriggerInvitation test data
type TriggerInvitationBuilder struct {
	invitation *domain.TriggerInvitation
}

// NewTriggerInvitationBuilder creates a new TriggerInvitationBuilder with sensible defaults
func NewTriggerInvitationBuilder() *TriggerInvitationBuilder {
	now := time.Now()
	return &TriggerInvitationBuilder{
		invitation: &domain.TriggerInvitation{
			ID:          uuid.New(),
			TriggerID:   uuid.New(),
			Token:       "trigger-invite-" + uuid.New().String()[:8],
			Permissions: []string{domain.PermissionRead},
			CreatedBy:   uuid.New(),
			ExpiresAt:   now.Add(24 * time.Hour),
			CreatedAt:   now,
		},
	}
}

func (b *TriggerInvitationBuilder) WithID(id uuid.UUID) *TriggerInvitationBuilder {
	b.invitation.ID = id
	return b
}

func (b *TriggerInvitationBuilder) WithTriggerID(id uuid.UUID) *TriggerInvitationBuilder {
	b.invitation.TriggerID = id
	return b
}

func (b *TriggerInvitationBuilder) WithToken(token string) *TriggerInvitationBuilder {
	b.invitation.Token = token
	return b
}

func (b *TriggerInvitationBuilder) WithPermissions(permissions []string) *TriggerInvitationBuilder {
	b.invitation.Permissions = permissions
	return b
}

func (b *TriggerInvitationBuilder) WithCreatedBy(id uuid.UUID) *TriggerInvitationBuilder {
	b.invitation.CreatedBy = id
	return b
}

func (b *TriggerInvitationBuilder) WithExpiresAt(t time.Time) *TriggerInvitationBuilder {
	b.invitation.ExpiresAt = t
	return b
}

func (b *TriggerInvitationBuilder) AsExpired() *TriggerInvitationBuilder {
	b.invitation.ExpiresAt = time.Now().Add(-1 * time.Hour)
	return b
}

func (b *TriggerInvitationBuilder) AsUsed(usedBy uuid.UUID) *TriggerInvitationBuilder {
	now := time.Now()
	b.invitation.UsedBy = &usedBy
	b.invitation.UsedAt = &now
	return b
}

func (b *TriggerInvitationBuilder) WithReadPermission() *TriggerInvitationBuilder {
	b.invitation.Permissions = []string{domain.PermissionRead}
	return b
}

func (b *TriggerInvitationBuilder) WithHitPermission() *TriggerInvitationBuilder {
	b.invitation.Permissions = []string{domain.PermissionRead, domain.PermissionHit}
	return b
}

func (b *TriggerInvitationBuilder) WithFullPermissions() *TriggerInvitationBuilder {
	b.invitation.Permissions = []string{domain.PermissionRead, domain.PermissionHit, domain.PermissionManage}
	return b
}

func (b *TriggerInvitationBuilder) Build() *domain.TriggerInvitation {
	return b.invitation
}

// Convenience functions

// ValidTriggerAccess creates a valid trigger access grant for an account
func ValidTriggerAccess(triggerID, accountID, grantedBy uuid.UUID, permissions []string) *domain.TriggerAccess {
	return NewTriggerAccessBuilder().
		WithTriggerID(triggerID).
		ForAccount(accountID).
		WithPermissions(permissions).
		WithGrantedBy(grantedBy).
		Build()
}

// ReadOnlyTriggerAccess creates a read-only trigger access grant
func ReadOnlyTriggerAccess(triggerID, accountID, grantedBy uuid.UUID) *domain.TriggerAccess {
	return NewTriggerAccessBuilder().
		WithTriggerID(triggerID).
		ForAccount(accountID).
		WithReadPermission().
		WithGrantedBy(grantedBy).
		Build()
}

// FullTriggerAccess creates a full-permission trigger access grant
func FullTriggerAccess(triggerID, accountID, grantedBy uuid.UUID) *domain.TriggerAccess {
	return NewTriggerAccessBuilder().
		WithTriggerID(triggerID).
		ForAccount(accountID).
		WithFullPermissions().
		WithGrantedBy(grantedBy).
		Build()
}

// ValidTriggerInvitation creates a valid trigger invitation
func ValidTriggerInvitation(triggerID, createdBy uuid.UUID) *domain.TriggerInvitation {
	return NewTriggerInvitationBuilder().
		WithTriggerID(triggerID).
		WithCreatedBy(createdBy).
		Build()
}
