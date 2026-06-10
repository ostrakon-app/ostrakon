package domain

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// TriggerInvitation represents an invitation to access a trigger
type TriggerInvitation struct {
	ID          uuid.UUID
	TriggerID   uuid.UUID
	Token       string
	Permissions []string
	CreatedBy   uuid.UUID
	ExpiresAt   time.Time
	UsedBy      *uuid.UUID
	UsedAt      *time.Time
	CreatedAt   time.Time
}

// NewTriggerInvitation creates a new trigger invitation
func NewTriggerInvitation(triggerID uuid.UUID, permissions []string, createdBy uuid.UUID, expiresIn time.Duration) (*TriggerInvitation, error) {
	token, err := generateInvitationToken()
	if err != nil {
		return nil, err
	}

	return &TriggerInvitation{
		ID:          uuid.New(),
		TriggerID:   triggerID,
		Token:       token,
		Permissions: permissions,
		CreatedBy:   createdBy,
		ExpiresAt:   time.Now().Add(expiresIn),
		CreatedAt:   time.Now(),
	}, nil
}

// generateInvitationToken generates a secure random token
func generateInvitationToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

// IsExpired checks if the invitation has expired
func (ti *TriggerInvitation) IsExpired() bool {
	return time.Now().After(ti.ExpiresAt)
}

// IsUsed checks if the invitation has been used
func (ti *TriggerInvitation) IsUsed() bool {
	return ti.UsedBy != nil
}

// IsValid checks if the invitation can still be used
func (ti *TriggerInvitation) IsValid() bool {
	return !ti.IsExpired() && !ti.IsUsed()
}

// MarkUsed marks the invitation as used by a specific account
func (ti *TriggerInvitation) MarkUsed(accountID uuid.UUID) {
	now := time.Now()
	ti.UsedBy = &accountID
	ti.UsedAt = &now
}
