package domain

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// TenantInvitation represents an invitation to join a tenant
type TenantInvitation struct {
	ID        uuid.UUID  `json:"id"`
	TenantID  uuid.UUID  `json:"tenant_id"`
	Token     string     `json:"token"` // Unique secure random token
	Role      TenantRole `json:"role"`  // Role to assign when accepted
	CreatedBy uuid.UUID  `json:"created_by"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedBy    *uuid.UUID `json:"used_by,omitempty"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	// InviterDisplayName is the display name of CreatedBy, filled for the public
	// preview only. Never persisted.
	InviterDisplayName *string `json:"-"`
}

// NewTenantInvitation creates a new tenant invitation
func NewTenantInvitation(tenantID uuid.UUID, role TenantRole, createdBy uuid.UUID, expiresIn time.Duration) (*TenantInvitation, error) {
	token, err := generateSecureToken(32)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	return &TenantInvitation{
		ID:        uuid.New(),
		TenantID:  tenantID,
		Token:     token,
		Role:      role,
		CreatedBy: createdBy,
		ExpiresAt: now.Add(expiresIn),
		CreatedAt: now,
	}, nil
}

// generateSecureToken generates a secure random token
func generateSecureToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

// IsExpired returns true if the invitation has expired
func (i *TenantInvitation) IsExpired() bool {
	return time.Now().After(i.ExpiresAt)
}

// IsUsed returns true if the invitation has been used
func (i *TenantInvitation) IsUsed() bool {
	return i.UsedBy != nil
}

// IsValid returns true if the invitation can be used (not expired and not used)
func (i *TenantInvitation) IsValid() bool {
	return !i.IsExpired() && !i.IsUsed()
}

// MarkUsed marks the invitation as used by an account
func (i *TenantInvitation) MarkUsed(accountID uuid.UUID) {
	now := time.Now()
	i.UsedBy = &accountID
	i.UsedAt = &now
}

// DefaultTenantInvitationExpiry is the default expiration time for tenant invitations
const DefaultTenantInvitationExpiry = 7 * 24 * time.Hour // 7 days
