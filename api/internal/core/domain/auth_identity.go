package domain

import (
	"time"

	"github.com/google/uuid"
)

// AuthIdentity links an external identity provider (e.g. OIDC) to an Account.
type AuthIdentity struct {
	ID        uuid.UUID `json:"id"`
	AccountID uuid.UUID `json:"account_id"`
	Provider  string    `json:"provider"`
	Subject   string    `json:"subject"`
	Email     *string   `json:"email,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// NewAuthIdentity creates a new external identity link for an account.
func NewAuthIdentity(accountID uuid.UUID, provider, subject string, email *string) *AuthIdentity {
	return &AuthIdentity{
		ID:        uuid.New(),
		AccountID: accountID,
		Provider:  provider,
		Subject:   subject,
		Email:     email,
		CreatedAt: time.Now(),
	}
}
