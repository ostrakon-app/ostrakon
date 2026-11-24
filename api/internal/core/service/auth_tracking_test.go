package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// setupAuthTrackingService wires the auth service with session tracking and
// login history, mirroring serve.go.
func setupAuthTrackingService() (
	*AuthService,
	*mock.MockAccountRepository,
	*mock.MockRefreshTokenRepository,
	*mock.MockSessionRepository,
	*mock.MockLoginEventRepository,
) {
	accountRepo := mock.NewMockAccountRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo := mock.NewMockSessionRepository().WithRefreshTokens(refreshTokenRepo)
	loginEventRepo := mock.NewMockLoginEventRepository()
	accountRepo.LinkedRefreshTokens = refreshTokenRepo

	cfg := testAuthConfig()
	jwtService := NewJWTService(cfg)
	svc := NewAuthService(accountRepo, refreshTokenRepo, jwtService, cfg)
	sessionService := NewSessionService(sessionRepo)
	sessionService.WithLoginEventService(NewLoginEventService(loginEventRepo))
	svc.WithSessionService(sessionService)
	svc.WithLoginEventService(NewLoginEventService(loginEventRepo))

	return svc, accountRepo, refreshTokenRepo, sessionRepo, loginEventRepo
}

// sessionForToken resolves the session of a refresh token through its family.
func sessionForToken(
	t *testing.T,
	sessionRepo *mock.MockSessionRepository,
	refreshTokenRepo *mock.MockRefreshTokenRepository,
	rawToken string,
) *domain.Session {
	t.Helper()
	rt, err := refreshTokenRepo.GetByHash(context.Background(), HashSHA256(rawToken))
	require.NoError(t, err)
	require.NotNil(t, rt, "the refresh token must exist")
	session, err := sessionRepo.GetByFamilyID(context.Background(), rt.FamilyID)
	require.NoError(t, err)
	return session
}

func TestAuthService_RegisterRecordsEvent(t *testing.T) {
	svc, _, _, _, loginEventRepo := setupAuthTrackingService()
	client := domain.ClientInfo{IP: "203.0.113.7", UserAgent: "Firefox/133.0"}

	result, err := svc.Register(context.Background(), client)
	require.NoError(t, err)

	events, err := loginEventRepo.ListByAccountID(context.Background(), result.AccountID, 10, nil)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, domain.LoginEventRegister, events[0].EventType)
	assert.True(t, events[0].Success)
	assert.Equal(t, "203.0.113.7", events[0].IP)
}

func TestAuthService_LoginTracksSession(t *testing.T) {
	t.Run("creates a session bound to the refresh token family", func(t *testing.T) {
		svc, _, refreshTokenRepo, sessionRepo, loginEventRepo := setupAuthTrackingService()
		client := domain.ClientInfo{IP: "203.0.113.7", UserAgent: "Firefox/133.0"}

		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, client)
		require.NoError(t, err)

		rt, err := refreshTokenRepo.GetByHash(context.Background(), HashSHA256(loginResult.RefreshToken))
		require.NoError(t, err)
		require.NotNil(t, rt)

		session, err := sessionRepo.GetByFamilyID(context.Background(), rt.FamilyID)
		require.NoError(t, err)
		require.NotNil(t, session, "login must create a session for the issued refresh token")
		assert.Equal(t, regResult.AccountID, session.AccountID)
		assert.Equal(t, HashSHA256(loginResult.RefreshToken), session.RefreshTokenHash)
		assert.Equal(t, "203.0.113.7", session.IP)
		assert.Equal(t, "Firefox/133.0", session.UserAgent)

		events, err := loginEventRepo.ListByAccountID(context.Background(), regResult.AccountID, 10, nil)
		require.NoError(t, err)
		require.NotEmpty(t, events)
		assert.Equal(t, domain.LoginEventLogin, events[0].EventType)
		assert.True(t, events[0].Success)
	})

	t.Run("does not record an event for a failed login", func(t *testing.T) {
		svc, accountRepo, _, sessionRepo, loginEventRepo := setupAuthTrackingService()

		// Legacy-index account whose index matches the supplied OSP but whose
		// Argon2 hash belongs to another OSP: the account is resolved, then
		// verification fails. OSP auth cannot attribute an unknown OSP, so no
		// event is written either way.
		const suppliedOSP = "supplied-osp-value"
		legacyIndex := HashSHA256(suppliedOSP)
		realHash, err := HashArgon2("real-osp-value", svc.cfg)
		require.NoError(t, err)
		account := domain.NewAccount(realHash, &legacyIndex)
		require.NoError(t, accountRepo.Create(context.Background(), account))

		_, err = svc.Login(context.Background(), suppliedOSP, domain.ClientInfo{IP: "203.0.113.7"})
		require.ErrorIs(t, err, ErrInvalidOSP)

		events, err := loginEventRepo.ListByAccountID(context.Background(), account.ID, 10, nil)
		require.NoError(t, err)
		assert.Empty(t, events)

		sessions, err := sessionRepo.ListActiveByAccountID(context.Background(), account.ID)
		require.NoError(t, err)
		assert.Empty(t, sessions, "a failed login must not create a session")
	})

	t.Run("a session tracking failure does not block login", func(t *testing.T) {
		svc, _, _, sessionRepo, _ := setupAuthTrackingService()
		sessionRepo.CreateErr = assert.AnError

		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)

		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEmpty(t, loginResult.AccessToken)
	})
}

func TestAuthService_RefreshTracksSession(t *testing.T) {
	svc, _, refreshTokenRepo, sessionRepo, _ := setupAuthTrackingService()
	regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
	require.NoError(t, err)
	loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)

	before := sessionForToken(t, sessionRepo, refreshTokenRepo, loginResult.RefreshToken)
	require.NotNil(t, before)

	refreshResult, err := svc.Refresh(context.Background(), loginResult.RefreshToken)
	require.NoError(t, err)

	rotated := sessionForToken(t, sessionRepo, refreshTokenRepo, refreshResult.RefreshToken)
	require.NotNil(t, rotated)
	assert.Equal(t, before.ID, rotated.ID)
	assert.Equal(t, HashSHA256(refreshResult.RefreshToken), rotated.RefreshTokenHash)
	assert.False(t, rotated.LastSeenAt.Before(before.LastSeenAt), "last_seen_at must be refreshed")
}

func TestAuthService_RefreshRejectsRevokedSession(t *testing.T) {
	t.Run("rejects a token whose family session was revoked", func(t *testing.T) {
		svc, _, refreshTokenRepo, sessionRepo, _ := setupAuthTrackingService()
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
		require.NoError(t, err)

		session := sessionForToken(t, sessionRepo, refreshTokenRepo, loginResult.RefreshToken)
		require.NotNil(t, session)

		// Simulate the race: the session is revoked but this request already
		// loaded the token row, so the token still exists.
		_, err = sessionRepo.Revoke(context.Background(), session.ID, regResult.AccountID)
		require.NoError(t, err)
		rt := domain.NewRefreshToken(regResult.AccountID, HashSHA256(loginResult.RefreshToken), time.Now().Add(time.Hour))
		rt.FamilyID = session.FamilyID
		require.NoError(t, refreshTokenRepo.Create(context.Background(), rt))

		result, err := svc.Refresh(context.Background(), loginResult.RefreshToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("reuse detection revokes the session family", func(t *testing.T) {
		svc, _, refreshTokenRepo, sessionRepo, _ := setupAuthTrackingService()
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
		require.NoError(t, err)

		// First refresh rotates the token and the session hash.
		_, err = svc.Refresh(context.Background(), loginResult.RefreshToken)
		require.NoError(t, err)

		// Replaying the original token is detected; the stable family is what
		// lets the service find and revoke the compromised session.
		_, err = svc.Refresh(context.Background(), loginResult.RefreshToken)
		require.ErrorIs(t, err, ErrRefreshTokenReuse)

		session := sessionForToken(t, sessionRepo, refreshTokenRepo, loginResult.RefreshToken)
		require.NotNil(t, session)
		assert.NotNil(t, session.RevokedAt, "the compromised session family must be revoked")
	})
}

func TestAuthService_LogoutTracksSession(t *testing.T) {
	svc, _, refreshTokenRepo, sessionRepo, loginEventRepo := setupAuthTrackingService()
	regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
	require.NoError(t, err)
	loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)

	rt, err := refreshTokenRepo.GetByHash(context.Background(), HashSHA256(loginResult.RefreshToken))
	require.NoError(t, err)
	require.NotNil(t, rt)

	require.NoError(t, svc.Logout(context.Background(), loginResult.RefreshToken, domain.ClientInfo{}))

	// The token is deleted by logout, so resolve the session by its family.
	session, err := sessionRepo.GetByFamilyID(context.Background(), rt.FamilyID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.NotNil(t, session.RevokedAt, "logout must revoke the session")

	events, err := loginEventRepo.ListByAccountID(context.Background(), regResult.AccountID, 10, nil)
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Equal(t, domain.LoginEventLogout, events[0].EventType)
}

func TestAuthService_LogoutAllRevokesSessions(t *testing.T) {
	svc, _, _, sessionRepo, loginEventRepo := setupAuthTrackingService()
	regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
	require.NoError(t, err)
	_, err = svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)
	_, err = svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)

	active, err := sessionRepo.ListActiveByAccountID(context.Background(), regResult.AccountID)
	require.NoError(t, err)
	require.Len(t, active, 2)

	require.NoError(t, svc.LogoutAll(context.Background(), regResult.AccountID, domain.ClientInfo{}))

	active, err = sessionRepo.ListActiveByAccountID(context.Background(), regResult.AccountID)
	require.NoError(t, err)
	assert.Empty(t, active, "logout-all must revoke every session")

	events, err := loginEventRepo.ListByAccountID(context.Background(), regResult.AccountID, 10, nil)
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Equal(t, domain.LoginEventLogout, events[0].EventType)
}

func TestAuthService_RotateOSPTracksSession(t *testing.T) {
	svc, _, _, sessionRepo, loginEventRepo := setupAuthTrackingService()
	regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
	require.NoError(t, err)
	_, err = svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)

	_, err = svc.RotateOSP(context.Background(), regResult.AccountID, domain.ClientInfo{})
	require.NoError(t, err)

	active, err := sessionRepo.ListActiveByAccountID(context.Background(), regResult.AccountID)
	require.NoError(t, err)
	assert.Empty(t, active, "OSP rotation must invalidate every session")

	events, err := loginEventRepo.ListByAccountID(context.Background(), regResult.AccountID, 10, nil)
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Equal(t, domain.LoginEventRotate, events[0].EventType)
}

func TestAuthService_SessionExpiryFollowsRefreshToken(t *testing.T) {
	svc, _, refreshTokenRepo, sessionRepo, _ := setupAuthTrackingService()
	regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
	require.NoError(t, err)
	loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
	require.NoError(t, err)

	session := sessionForToken(t, sessionRepo, refreshTokenRepo, loginResult.RefreshToken)
	require.NotNil(t, session)
	assert.WithinDuration(t, time.Now().Add(svc.cfg.RefreshExpiry), session.ExpiresAt, time.Minute)
}
