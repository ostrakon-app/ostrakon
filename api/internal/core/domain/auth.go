package domain

import (
	"time"

	"github.com/google/uuid"
)

// AuthType represents the type of authentication used
type AuthType string

const (
	AuthTypeJWT    AuthType = "jwt"
	AuthTypeAPIKey AuthType = "api_key"
)

// AuthContext holds authentication information for a request
type AuthContext struct {
	AccountID uuid.UUID
	Plan      PlanTier
	AuthType  AuthType
	Scopes    []string // Empty for JWT (full access), populated for API Keys
	// SessionID is the refresh token family id of the session (JWT only). It is
	// the zero UUID for API keys and for tokens issued without a session.
	SessionID uuid.UUID
}

// HasFullAccess returns true if auth context has unrestricted access (JWT)
func (a *AuthContext) HasFullAccess() bool {
	return a.AuthType == AuthTypeJWT
}

// HasScope checks if the auth context has a specific scope
// For JWT auth, always returns true (full access)
// For API Keys, checks against the scopes list
func (a *AuthContext) HasScope(required string) bool {
	if a.HasFullAccess() {
		return true
	}
	return MatchScope(a.Scopes, required)
}

// RefreshToken represents a refresh token for JWT renewal
type RefreshToken struct {
	ID         uuid.UUID
	AccountID  uuid.UUID
	TokenHash  string    // SHA256 hash of the token
	FamilyID   uuid.UUID // Groups tokens from same login session
	Generation int       // Version in family chain (0, 1, 2...)
	ExpiresAt  time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time // Soft-delete timestamp (family revocation)
	RotatedAt  *time.Time // When this token was rotated to a new one
}

// NewRefreshToken creates a new refresh token (first in family)
func NewRefreshToken(accountID uuid.UUID, tokenHash string, expiresAt time.Time) *RefreshToken {
	return &RefreshToken{
		ID:         uuid.New(),
		AccountID:  accountID,
		TokenHash:  tokenHash,
		FamilyID:   uuid.New(), // Start a new family
		Generation: 0,          // First generation
		ExpiresAt:  expiresAt,
		CreatedAt:  time.Now(),
	}
}

// NewRotatedRefreshToken creates a new token that inherits family from parent
func NewRotatedRefreshToken(parent *RefreshToken, tokenHash string, expiresAt time.Time) *RefreshToken {
	return &RefreshToken{
		ID:         uuid.New(),
		AccountID:  parent.AccountID,
		TokenHash:  tokenHash,
		FamilyID:   parent.FamilyID,       // Inherit family
		Generation: parent.Generation + 1, // Increment generation
		ExpiresAt:  expiresAt,
		CreatedAt:  time.Now(),
	}
}

func (r *RefreshToken) IsExpired() bool {
	return time.Now().After(r.ExpiresAt)
}

// IsRevoked returns true if the token family was revoked
func (r *RefreshToken) IsRevoked() bool {
	return r.RevokedAt != nil
}

// IsRotated returns true if this token was already rotated to a new one
func (r *RefreshToken) IsRotated() bool {
	return r.RotatedAt != nil
}

// IsValid returns true if the token can be used (not expired, revoked, or rotated)
func (r *RefreshToken) IsValid() bool {
	return !r.IsExpired() && !r.IsRevoked() && !r.IsRotated()
}
