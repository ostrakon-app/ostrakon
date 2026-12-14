package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func setupSessionService() (*SessionService, *mock.MockSessionRepository, *mock.MockRefreshTokenRepository) {
	sessionRepo := mock.NewMockSessionRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo.WithRefreshTokens(refreshTokenRepo)
	return NewSessionService(sessionRepo), sessionRepo, refreshTokenRepo
}

func TestSessionService_TrackLogin(t *testing.T) {
	t.Run("stores the session with client info, family and expiry", func(t *testing.T) {
		svc, sessionRepo, _ := setupSessionService()
		account := factory.ValidAccount()
		familyID := uuid.New()
		expiresAt := time.Now().Add(7 * 24 * time.Hour)
		client := domain.ClientInfo{IP: "203.0.113.7", UserAgent: "Firefox/133.0"}

		err := svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", client, expiresAt)
		require.NoError(t, err)

		stored, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Equal(t, account.ID, stored.AccountID)
		assert.Equal(t, familyID, stored.FamilyID)
		assert.Equal(t, "hash-1", stored.RefreshTokenHash)
		assert.Equal(t, "203.0.113.7", stored.IP)
		assert.Equal(t, "Firefox/133.0", stored.UserAgent)
		assert.WithinDuration(t, expiresAt, stored.ExpiresAt, time.Second)
	})

	t.Run("returns a wrapped error on repository failure", func(t *testing.T) {
		svc, sessionRepo, _ := setupSessionService()
		sessionRepo.CreateErr = assert.AnError

		err := svc.TrackLogin(context.Background(), uuid.New(), uuid.New(), "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour))

		require.Error(t, err)
		assert.Contains(t, err.Error(), "session.TrackLogin")
	})
}

func TestSessionService_TrackRefresh(t *testing.T) {
	t.Run("rotates the session onto the new hash", func(t *testing.T) {
		svc, sessionRepo, _ := setupSessionService()
		account := factory.ValidAccount()
		familyID := uuid.New()
		require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "old-hash", domain.ClientInfo{}, time.Now().Add(time.Hour)))

		before, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, before)

		newExpiry := time.Now().Add(48 * time.Hour)
		require.NoError(t, svc.TrackRefresh(context.Background(), "old-hash", "new-hash", newExpiry))

		rotated, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, rotated)
		assert.Equal(t, before.ID, rotated.ID)
		assert.Equal(t, "new-hash", rotated.RefreshTokenHash)
		assert.WithinDuration(t, newExpiry, rotated.ExpiresAt, time.Second)
		assert.False(t, rotated.LastSeenAt.Before(before.LastSeenAt), "last_seen_at must be refreshed")
	})

	t.Run("is a no-op when no session owns the old hash", func(t *testing.T) {
		svc, _, _ := setupSessionService()

		err := svc.TrackRefresh(context.Background(), "unknown", "new-hash", time.Now().Add(time.Hour))

		assert.NoError(t, err)
	})
}

func TestSessionService_IsFamilyRevoked(t *testing.T) {
	svc, sessionRepo, _ := setupSessionService()
	account := factory.ValidAccount()
	familyID := uuid.New()
	require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))

	revoked, err := svc.IsFamilyRevoked(context.Background(), familyID)
	require.NoError(t, err)
	assert.False(t, revoked)

	session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
	require.NoError(t, err)
	require.NotNil(t, session)
	_, err = sessionRepo.Revoke(context.Background(), session.ID, account.ID)
	require.NoError(t, err)

	revoked, err = svc.IsFamilyRevoked(context.Background(), familyID)
	require.NoError(t, err)
	assert.True(t, revoked)

	revoked, err = svc.IsFamilyRevoked(context.Background(), uuid.Nil)
	require.NoError(t, err)
	assert.False(t, revoked, "a session without a family is never revoked")
}

func TestSessionService_ListActive(t *testing.T) {
	t.Run("returns only active sessions of the account", func(t *testing.T) {
		svc, sessionRepo, _ := setupSessionService()
		account := factory.ValidAccount()
		other := factory.ValidAccount()

		active := domain.NewSession(account.ID, uuid.New(), "active", domain.ClientInfo{IP: "203.0.113.7"}, time.Now().Add(time.Hour))
		expired := domain.NewSession(account.ID, uuid.New(), "expired", domain.ClientInfo{}, time.Now().Add(-time.Hour))
		revoked := domain.NewSession(account.ID, uuid.New(), "revoked", domain.ClientInfo{}, time.Now().Add(time.Hour))
		revokedAt := time.Now()
		revoked.RevokedAt = &revokedAt
		foreign := domain.NewSession(other.ID, uuid.New(), "foreign", domain.ClientInfo{}, time.Now().Add(time.Hour))
		for _, session := range []*domain.Session{active, expired, revoked, foreign} {
			require.NoError(t, sessionRepo.Create(context.Background(), session))
		}

		sessions, err := svc.ListActive(context.Background(), account.ID)

		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, active.ID, sessions[0].ID)
	})

	t.Run("returns an empty slice when the account has no session", func(t *testing.T) {
		svc, _, _ := setupSessionService()

		sessions, err := svc.ListActive(context.Background(), uuid.New())

		require.NoError(t, err)
		assert.NotNil(t, sessions)
		assert.Empty(t, sessions)
	})
}

func TestSessionService_Revoke(t *testing.T) {
	t.Run("revokes the session and invalidates its refresh token", func(t *testing.T) {
		svc, sessionRepo, refreshTokenRepo := setupSessionService()
		account := factory.ValidAccount()
		familyID := uuid.New()
		require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))
		require.NoError(t, refreshTokenRepo.Create(context.Background(), domain.NewRefreshToken(account.ID, "hash-1", time.Now().Add(time.Hour))))

		session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, session)

		require.NoError(t, svc.Revoke(context.Background(), account.ID, session.ID, domain.ClientInfo{}))

		stored, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.NotNil(t, stored.RevokedAt, "the session must be revoked")

		token, err := refreshTokenRepo.GetByHash(context.Background(), "hash-1")
		require.NoError(t, err)
		assert.Nil(t, token, "the refresh token must be deleted so the device cannot refresh")
	})

	t.Run("records a revoke event", func(t *testing.T) {
		svc, sessionRepo, _ := setupSessionService()
		loginEventRepo := mock.NewMockLoginEventRepository()
		svc.WithLoginEventService(NewLoginEventService(loginEventRepo))
		account := factory.ValidAccount()
		familyID := uuid.New()
		require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))

		session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, session)

		require.NoError(t, svc.Revoke(context.Background(), account.ID, session.ID, domain.ClientInfo{IP: "203.0.113.7"}))

		events, err := loginEventRepo.ListByAccountID(context.Background(), account.ID, 10, nil)
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, domain.LoginEventRevoke, events[0].EventType)
	})

	t.Run("returns ErrSessionNotFound for another account's session", func(t *testing.T) {
		svc, sessionRepo, refreshTokenRepo := setupSessionService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		familyID := uuid.New()
		require.NoError(t, svc.TrackLogin(context.Background(), owner.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))
		require.NoError(t, refreshTokenRepo.Create(context.Background(), domain.NewRefreshToken(owner.ID, "hash-1", time.Now().Add(time.Hour))))

		session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, session)

		err = svc.Revoke(context.Background(), intruder.ID, session.ID, domain.ClientInfo{})

		assert.ErrorIs(t, err, ErrSessionNotFound)
		stored, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Nil(t, stored.RevokedAt, "a foreign revoke must not touch the session")

		token, err := refreshTokenRepo.GetByHash(context.Background(), "hash-1")
		require.NoError(t, err)
		assert.NotNil(t, token, "a foreign revoke must not delete the refresh token")
	})

	t.Run("returns ErrSessionNotFound for an unknown session", func(t *testing.T) {
		svc, _, _ := setupSessionService()

		err := svc.Revoke(context.Background(), uuid.New(), uuid.New(), domain.ClientInfo{})

		assert.ErrorIs(t, err, ErrSessionNotFound)
	})
}

func TestSessionService_RevokeAll(t *testing.T) {
	svc, sessionRepo, _ := setupSessionService()
	account := factory.ValidAccount()
	require.NoError(t, svc.TrackLogin(context.Background(), account.ID, uuid.New(), "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))
	require.NoError(t, svc.TrackLogin(context.Background(), account.ID, uuid.New(), "hash-2", domain.ClientInfo{}, time.Now().Add(time.Hour)))

	require.NoError(t, svc.RevokeAll(context.Background(), account.ID))

	sessions, err := sessionRepo.ListActiveByAccountID(context.Background(), account.ID)
	require.NoError(t, err)
	assert.Empty(t, sessions)
}

func TestSessionService_RevokeByRefreshToken(t *testing.T) {
	svc, sessionRepo, _ := setupSessionService()
	account := factory.ValidAccount()
	familyID := uuid.New()
	require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))

	require.NoError(t, svc.RevokeByRefreshToken(context.Background(), "hash-1"))

	session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.NotNil(t, session.RevokedAt)
}

func TestSessionService_RevokeByFamily(t *testing.T) {
	svc, sessionRepo, _ := setupSessionService()
	account := factory.ValidAccount()
	familyID := uuid.New()
	require.NoError(t, svc.TrackLogin(context.Background(), account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour)))
	// Rotation moves the hash away from the original one.
	require.NoError(t, svc.TrackRefresh(context.Background(), "hash-1", "hash-2", time.Now().Add(time.Hour)))

	require.NoError(t, svc.RevokeByFamily(context.Background(), familyID))

	session, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.NotNil(t, session.RevokedAt, "the family must be found even after rotation")
}

func TestSessionService_DeleteExpired(t *testing.T) {
	_, sessionRepo, _ := setupSessionService()
	account := factory.ValidAccount()

	expired := domain.NewSession(account.ID, uuid.New(), "expired", domain.ClientInfo{}, time.Now().Add(-time.Hour))
	revokedLongAgo := domain.NewSession(account.ID, uuid.New(), "old-revoked", domain.ClientInfo{}, time.Now().Add(time.Hour))
	oldRevokedAt := time.Now().Add(-8 * 24 * time.Hour)
	revokedLongAgo.RevokedAt = &oldRevokedAt
	revokedRecently := domain.NewSession(account.ID, uuid.New(), "new-revoked", domain.ClientInfo{}, time.Now().Add(time.Hour))
	recentRevokedAt := time.Now().Add(-time.Hour)
	revokedRecently.RevokedAt = &recentRevokedAt
	active := domain.NewSession(account.ID, uuid.New(), "active", domain.ClientInfo{}, time.Now().Add(time.Hour))
	for _, session := range []*domain.Session{expired, revokedLongAgo, revokedRecently, active} {
		require.NoError(t, sessionRepo.Create(context.Background(), session))
	}

	deleted, err := sessionRepo.DeleteExpired(context.Background())

	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted)
	remaining, err := sessionRepo.ListActiveByAccountID(context.Background(), account.ID)
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	assert.Equal(t, active.ID, remaining[0].ID)
}

func TestSessionService_DeniesRevokedSessions(t *testing.T) {
	const ttl = 15 * time.Minute
	ctx := context.Background()
	newSvc := func() (*SessionService, *mock.MockSessionRepository, *mock.MockCredentialCache) {
		svc, sessionRepo, _ := setupSessionService()
		denylist := mock.NewMockCredentialCache()
		return svc.WithSessionDenylist(denylist, ttl), sessionRepo, denylist
	}
	login := func(t *testing.T, svc *SessionService, accountID uuid.UUID, hash string) uuid.UUID {
		t.Helper()
		familyID := uuid.New()
		require.NoError(t, svc.TrackLogin(ctx, accountID, familyID, hash, domain.ClientInfo{}, time.Now().Add(time.Hour)))
		return familyID
	}
	denied := func(d *mock.MockCredentialCache) []uuid.UUID {
		var ids []uuid.UUID
		for _, s := range d.DeniedSessions() {
			assert.Equal(t, ttl, s.TTL)
			ids = append(ids, s.SessionID)
		}
		return ids
	}

	t.Run("Revoke denies the session family", func(t *testing.T) {
		svc, sessionRepo, denylist := newSvc()
		account := factory.ValidAccount()
		familyID := login(t, svc, account.ID, "hash-1")
		session, err := sessionRepo.GetByFamilyID(ctx, familyID)
		require.NoError(t, err)

		require.NoError(t, svc.Revoke(ctx, account.ID, session.ID, domain.ClientInfo{}))

		assert.Equal(t, []uuid.UUID{familyID}, denied(denylist))
	})

	t.Run("Revoke of another account's session denies nothing", func(t *testing.T) {
		svc, sessionRepo, denylist := newSvc()
		account := factory.ValidAccount()
		familyID := login(t, svc, account.ID, "hash-1")
		session, err := sessionRepo.GetByFamilyID(ctx, familyID)
		require.NoError(t, err)

		require.ErrorIs(t, svc.Revoke(ctx, uuid.New(), session.ID, domain.ClientInfo{}), ErrSessionNotFound)

		assert.Empty(t, denylist.DeniedSessions())
	})

	t.Run("RevokeAll denies every session family of the account only", func(t *testing.T) {
		svc, _, denylist := newSvc()
		account := factory.ValidAccount()
		first := login(t, svc, account.ID, "hash-1")
		second := login(t, svc, account.ID, "hash-2")
		login(t, svc, uuid.New(), "hash-other")

		require.NoError(t, svc.RevokeAll(ctx, account.ID))

		assert.ElementsMatch(t, []uuid.UUID{first, second}, denied(denylist))
	})

	t.Run("RevokeByRefreshToken denies the session family", func(t *testing.T) {
		svc, _, denylist := newSvc()
		familyID := login(t, svc, uuid.New(), "hash-1")

		require.NoError(t, svc.RevokeByRefreshToken(ctx, "hash-1"))

		assert.Equal(t, []uuid.UUID{familyID}, denied(denylist))
	})

	t.Run("RevokeByFamily denies the family", func(t *testing.T) {
		svc, _, denylist := newSvc()
		familyID := login(t, svc, uuid.New(), "hash-1")

		require.NoError(t, svc.RevokeByFamily(ctx, familyID))

		assert.Equal(t, []uuid.UUID{familyID}, denied(denylist))
	})

	t.Run("a denylist failure does not fail the revocation", func(t *testing.T) {
		svc, sessionRepo, denylist := newSvc()
		denylist.DenySessionErr = context.DeadlineExceeded
		account := factory.ValidAccount()
		familyID := login(t, svc, account.ID, "hash-1")

		require.NoError(t, svc.RevokeAll(ctx, account.ID))

		session, err := sessionRepo.GetByFamilyID(ctx, familyID)
		require.NoError(t, err)
		assert.NotNil(t, session.RevokedAt)
	})
}
