package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// setupRevocationService is the tracking service plus a recording session
// denylist, with a stored account that has a password.
func setupRevocationService(t *testing.T) (
	*AuthService,
	*domain.Account,
	*mock.MockRefreshTokenRepository,
	*mock.MockSessionRepository,
	*mock.MockCredentialCache,
) {
	t.Helper()
	svc, accountRepo, refreshTokenRepo, sessionRepo, _ := setupAuthTrackingService()
	denylist := mock.NewMockCredentialCache()
	svc.sessions.WithSessionDenylist(denylist, 15*time.Minute)

	hash, err := HashArgon2(testPassword, svc.cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().WithPasswordHash(hash).WithEmail("alice@example.com").Build()
	require.NoError(t, accountRepo.Create(context.Background(), account))
	return svc, account, refreshTokenRepo, sessionRepo, denylist
}

func deniedIDs(d *mock.MockCredentialCache) []uuid.UUID {
	var ids []uuid.UUID
	for _, s := range d.DeniedSessions() {
		ids = append(ids, s.SessionID)
	}
	return ids
}

// orphanToken stores a refresh token whose login was never tracked as a session.
func orphanToken(t *testing.T, repo *mock.MockRefreshTokenRepository, accountID uuid.UUID, hash string) uuid.UUID {
	t.Helper()
	rt := domain.NewRefreshToken(accountID, hash, time.Now().Add(time.Hour))
	require.NoError(t, repo.Create(context.Background(), rt))
	return rt.FamilyID
}

func TestAuthService_RevocationDeniesFamiliesWithoutSessionRow(t *testing.T) {
	ctx := context.Background()

	t.Run("LogoutAll", func(t *testing.T) {
		svc, account, refreshTokenRepo, _, denylist := setupRevocationService(t)
		family := orphanToken(t, refreshTokenRepo, account.ID, "orphan-hash")

		require.NoError(t, svc.LogoutAll(ctx, account.ID, domain.ClientInfo{}))

		assert.Contains(t, deniedIDs(denylist), family)
	})

	t.Run("ChangePassword", func(t *testing.T) {
		svc, account, refreshTokenRepo, _, denylist := setupRevocationService(t)
		family := orphanToken(t, refreshTokenRepo, account.ID, "orphan-hash")

		require.NoError(t, svc.ChangePassword(ctx, account.ID, testPassword, "new-correct-horse-battery-staple", domain.ClientInfo{}))

		assert.Contains(t, deniedIDs(denylist), family)
	})

	t.Run("sessions are still revoked when deleting the refresh tokens fails", func(t *testing.T) {
		svc, account, refreshTokenRepo, sessionRepo, denylist := setupRevocationService(t)
		login, err := svc.Login(ctx, "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)
		session := sessionForToken(t, sessionRepo, refreshTokenRepo, login.RefreshToken)
		refreshTokenRepo.DeleteByAccountIDErr = errors.New("db down")

		require.Error(t, svc.ChangePassword(ctx, account.ID, testPassword, "new-correct-horse-battery-staple", domain.ClientInfo{}))

		assert.Contains(t, deniedIDs(denylist), session.FamilyID)
		stored, err := sessionRepo.GetByFamilyID(ctx, session.FamilyID)
		require.NoError(t, err)
		assert.NotNil(t, stored.RevokedAt)
	})
}

func TestAuthService_LogoutDeniesByFamilyWhenSessionHashIsStale(t *testing.T) {
	svc, _, refreshTokenRepo, sessionRepo, denylist := setupRevocationService(t)
	ctx := context.Background()
	login, err := svc.Login(ctx, "alice@example.com", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	rt, err := refreshTokenRepo.GetByHash(ctx, HashSHA256(login.RefreshToken))
	require.NoError(t, err)

	// The session row lost track of the token (a failed rotation): its hash no
	// longer matches the token being logged out.
	session, err := sessionRepo.GetByFamilyID(ctx, rt.FamilyID)
	require.NoError(t, err)
	_, err = sessionRepo.RotateRefreshToken(ctx, session.RefreshTokenHash, "stale-hash", time.Now().Add(time.Hour), time.Now())
	require.NoError(t, err)

	require.NoError(t, svc.Logout(ctx, login.RefreshToken, domain.ClientInfo{}))

	assert.Equal(t, []uuid.UUID{rt.FamilyID}, deniedIDs(denylist))
	stored, err := sessionRepo.GetByFamilyID(ctx, rt.FamilyID)
	require.NoError(t, err)
	assert.NotNil(t, stored.RevokedAt)
}
