package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// SessionResponse represents one active session of the authenticated account.
// Device is the user agent string reported by the client.
type SessionResponse struct {
	ID         uuid.UUID `json:"id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	Device     string    `json:"device" example:"Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0"`
	IP         string    `json:"ip" example:"203.0.113.7"`
	Current    bool      `json:"current" example:"true"`
	CreatedAt  time.Time `json:"created_at" example:"2026-11-15T10:30:00Z" format:"date-time"`
	LastSeenAt time.Time `json:"last_seen_at" example:"2026-11-15T11:02:00Z" format:"date-time"`
	ExpiresAt  time.Time `json:"expires_at" example:"2026-11-22T10:30:00Z" format:"date-time"`
}

// NewSessionResponse creates a session response. currentRefreshTokenHash is the
// hash of the refresh token presented by the caller; the matching session is
// flagged as current.
func NewSessionResponse(session *domain.Session, currentRefreshTokenHash string) *SessionResponse {
	return &SessionResponse{
		ID:         session.ID,
		Device:     session.UserAgent,
		IP:         session.IP,
		Current:    session.IsCurrent(currentRefreshTokenHash),
		CreatedAt:  session.CreatedAt,
		LastSeenAt: session.LastSeenAt,
		ExpiresAt:  session.ExpiresAt,
	}
}

// NewSessionResponses maps sessions to responses.
func NewSessionResponses(sessions []*domain.Session, currentRefreshTokenHash string) []*SessionResponse {
	response := make([]*SessionResponse, len(sessions))
	for i, session := range sessions {
		response[i] = NewSessionResponse(session, currentRefreshTokenHash)
	}
	return response
}
