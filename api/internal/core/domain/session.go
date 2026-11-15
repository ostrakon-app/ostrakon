package domain

import (
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// SessionMaxUserAgentLen caps the stored user agent. Clients can send an
// arbitrarily long header and the value is only ever displayed back.
const SessionMaxUserAgentLen = 512

// ClientInfo carries request metadata describing where a session or a login
// event came from. Handlers extract it from the HTTP request; the service layer
// never imports the HTTP framework.
type ClientInfo struct {
	IP        string
	UserAgent string
}

// Session is a logged-in device. One row per login; the refresh token hash
// ties the session to its current token and is rotated on every refresh, while
// FamilyID stays stable for the whole login so a revoked session can be found
// even after rotation.
type Session struct {
	ID               uuid.UUID  `json:"id"`
	AccountID        uuid.UUID  `json:"account_id"`
	FamilyID         uuid.UUID  `json:"family_id"`
	RefreshTokenHash string     `json:"-"`
	UserAgent        string     `json:"user_agent"`
	IP               string     `json:"ip"`
	CreatedAt        time.Time  `json:"created_at"`
	LastSeenAt       time.Time  `json:"last_seen_at"`
	ExpiresAt        time.Time  `json:"expires_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
}

// NewSession creates a session for a freshly issued refresh token. familyID is
// the refresh token family of that login and never changes across rotations.
func NewSession(accountID, familyID uuid.UUID, refreshTokenHash string, client ClientInfo, expiresAt time.Time) *Session {
	now := time.Now()
	return &Session{
		ID:               uuid.New(),
		AccountID:        accountID,
		FamilyID:         familyID,
		RefreshTokenHash: refreshTokenHash,
		UserAgent:        truncateRunes(client.UserAgent, SessionMaxUserAgentLen),
		IP:               client.IP,
		CreatedAt:        now,
		LastSeenAt:       now,
		ExpiresAt:        expiresAt,
	}
}

// IsCurrent returns true when the session owns the given refresh token hash.
// An empty hash (no cookie on the request) never matches.
func (s *Session) IsCurrent(refreshTokenHash string) bool {
	return refreshTokenHash != "" && s.RefreshTokenHash == refreshTokenHash
}

// truncateRunes cuts s to at most max runes without splitting a rune.
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}
