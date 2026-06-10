package domain

import (
	"time"

	"github.com/google/uuid"
)

type APIKey struct {
	ID         string    `json:"id"`         // Visible prefix (sk_xxx...)
	AccountID  uuid.UUID `json:"account_id"`
	KeyHash    string    `json:"-"`          // SHA256 hash of full key
	Name       string    `json:"name"`
	Scopes     []string  `json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func NewAPIKey(accountID uuid.UUID, name string, scopes []string, id string, keyHash string) *APIKey {
	return &APIKey{
		ID:        id,
		AccountID: accountID,
		KeyHash:   keyHash,
		Name:      name,
		Scopes:    scopes,
		CreatedAt: time.Now(),
	}
}

func (k *APIKey) UpdateLastUsed() {
	now := time.Now()
	k.LastUsedAt = &now
}
