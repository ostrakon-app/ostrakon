package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// ErrSessionNotFound is returned when a session does not exist or belongs to
// another account. The two cases are deliberately indistinguishable so the
// endpoint cannot be used to probe other accounts.
var ErrSessionNotFound = errors.New("session not found")

// SessionService lists and revokes the sessions of an authenticated account.
type SessionService struct {
	sessionRepo port.SessionRepository
	loginEvents *LoginEventService
}

// NewSessionService creates a new SessionService.
func NewSessionService(sessionRepo port.SessionRepository) *SessionService {
	return &SessionService{sessionRepo: sessionRepo}
}

// WithLoginEventService enables audit recording when a session is revoked.
func (s *SessionService) WithLoginEventService(events *LoginEventService) *SessionService {
	s.loginEvents = events
	return s
}

// TrackLogin creates the session for a freshly issued refresh token. familyID
// is the refresh token family of the login and stays stable across rotations.
func (s *SessionService) TrackLogin(
	ctx context.Context,
	accountID, familyID uuid.UUID,
	refreshTokenHash string,
	client domain.ClientInfo,
	expiresAt time.Time,
) error {
	session := domain.NewSession(accountID, familyID, refreshTokenHash, client, expiresAt)
	if err := s.sessionRepo.Create(ctx, session); err != nil {
		return fmt.Errorf("session.TrackLogin: %w", err)
	}
	return nil
}

// TrackRefresh rotates the session bound to the old refresh token hash onto the
// new one and refreshes its expiry. A missing session is not an error: tokens
// issued before session tracking existed have no row.
func (s *SessionService) TrackRefresh(ctx context.Context, oldHash, newHash string, expiresAt time.Time) error {
	if _, err := s.sessionRepo.RotateRefreshToken(ctx, oldHash, newHash, expiresAt, time.Now()); err != nil {
		return fmt.Errorf("session.TrackRefresh: %w", err)
	}
	return nil
}

// IsFamilyRevoked reports whether the session of a refresh token family was
// revoked. Refresh checks this before rotating so a revoked device cannot keep
// issuing tokens, even when its token row still exists.
func (s *SessionService) IsFamilyRevoked(ctx context.Context, familyID uuid.UUID) (bool, error) {
	if familyID == uuid.Nil {
		return false, nil
	}
	session, err := s.sessionRepo.GetByFamilyID(ctx, familyID)
	if err != nil {
		return false, fmt.Errorf("session.IsFamilyRevoked: %w", err)
	}
	return session != nil && session.RevokedAt != nil, nil
}

// RevokeByRefreshToken revokes the session owning a refresh token hash. Used on
// logout.
func (s *SessionService) RevokeByRefreshToken(ctx context.Context, hash string) error {
	if err := s.sessionRepo.RevokeByRefreshTokenHash(ctx, hash); err != nil {
		return fmt.Errorf("session.RevokeByRefreshToken: %w", err)
	}
	return nil
}

// RevokeByFamily revokes the session of a refresh token family. Used when
// refresh token reuse is detected: the replayed hash has already been rotated
// away, so only the stable family identifies the compromised session.
func (s *SessionService) RevokeByFamily(ctx context.Context, familyID uuid.UUID) error {
	if familyID == uuid.Nil {
		return nil
	}
	if err := s.sessionRepo.RevokeByFamilyID(ctx, familyID); err != nil {
		return fmt.Errorf("session.RevokeByFamily: %w", err)
	}
	return nil
}

// RevokeAll revokes every session of an account.
func (s *SessionService) RevokeAll(ctx context.Context, accountID uuid.UUID) error {
	if err := s.sessionRepo.RevokeByAccountID(ctx, accountID); err != nil {
		return fmt.Errorf("session.RevokeAll: %w", err)
	}
	return nil
}

// ListActive returns the account's active sessions.
func (s *SessionService) ListActive(ctx context.Context, accountID uuid.UUID) ([]*domain.Session, error) {
	sessions, err := s.sessionRepo.ListActiveByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("session.ListActive: %w", err)
	}
	if sessions == nil {
		return []*domain.Session{}, nil
	}
	return sessions, nil
}

// Revoke revokes one of the account's sessions. The repository also deletes its
// refresh token in the same transaction, so revoking a device actually logs it
// out instead of letting it keep rotating tokens.
func (s *SessionService) Revoke(ctx context.Context, accountID, sessionID uuid.UUID, client domain.ClientInfo) error {
	session, err := s.sessionRepo.Revoke(ctx, sessionID, accountID)
	if err != nil {
		return fmt.Errorf("session.Revoke: %w", err)
	}
	if session == nil {
		return ErrSessionNotFound
	}

	if s.loginEvents != nil {
		// Best-effort: a failed audit write must not fail the revocation.
		_ = s.loginEvents.Record(ctx, accountID, domain.LoginEventRevoke, true, client)
	}
	return nil
}
