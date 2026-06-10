package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
)

func testAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		JWTSecret:        "test-secret-key-for-testing-purposes-only",
		JWTExpiry:        15 * time.Minute,
		RefreshExpiry:    7 * 24 * time.Hour,
		OSPLength:        16,
		ArgonMemory:      1024,
		ArgonIterations:  1,
		ArgonParallelism: 1,
		ArgonSaltLength:  16,
		ArgonKeyLength:   32,
	}
}

func setupAuthService(accountRepo *mock.MockAccountRepository, refreshTokenRepo *mock.MockRefreshTokenRepository) *AuthService {
	cfg := testAuthConfig()
	jwtService := NewJWTService(cfg)
	return NewAuthService(accountRepo, refreshTokenRepo, jwtService, cfg)
}

// --- Register ---

func TestAuthService_Register(t *testing.T) {
	t.Run("creates account and returns OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background())

		require.NoError(t, err)
		assert.NotEmpty(t, result.OSP, "OSP should not be empty")
		assert.NotEqual(t, uuid.Nil, result.AccountID, "AccountID should not be nil UUID")

		// Verify account was stored
		account, err := accountRepo.GetByID(context.Background(), result.AccountID)
		require.NoError(t, err)
		assert.NotNil(t, account)
		assert.NotEmpty(t, account.PassphraseHash, "passphrase hash should be stored")
		assert.NotNil(t, account.PassphraseBlindIndex, "blind index should be stored")
		assert.Equal(t, domain.PlanFree, account.Plan)
	})

	t.Run("returns error on repo failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = fmt.Errorf("db error")
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background())

		assert.Nil(t, result)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to create account")
	})
}

// --- Login ---

func TestAuthService_Login(t *testing.T) {
	t.Run("authenticates with valid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register first to get a valid OSP
		regResult, err := svc.Register(context.Background())
		require.NoError(t, err)

		// Login with the OSP
		loginResult, err := svc.Login(context.Background(), regResult.OSP)

		require.NoError(t, err)
		assert.NotEmpty(t, loginResult.AccessToken, "access token should not be empty")
		assert.NotEmpty(t, loginResult.RefreshToken, "refresh token should not be empty")
		assert.Greater(t, loginResult.ExpiresIn, int64(0), "expires_in should be positive")
	})

	t.Run("returns error for invalid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		loginResult, err := svc.Login(context.Background(), "nonexistent-osp-value")

		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidOSP)
	})

	t.Run("returns error when account not found by blind index", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.GetByBlindIndexErr = fmt.Errorf("db error")
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		loginResult, err := svc.Login(context.Background(), "some-osp")

		assert.Nil(t, loginResult)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to lookup account")
	})
}

// --- Refresh ---

func TestAuthService_Refresh(t *testing.T) {
	t.Run("rotates refresh token and returns new tokens", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register + login to get a refresh token
		regResult, err := svc.Register(context.Background())
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP)
		require.NoError(t, err)

		// Refresh the token
		refreshResult, err := svc.Refresh(context.Background(), loginResult.RefreshToken)

		require.NoError(t, err)
		assert.NotEmpty(t, refreshResult.AccessToken, "new access token should not be empty")
		assert.NotEmpty(t, refreshResult.RefreshToken, "new refresh token should not be empty")
		assert.NotEqual(t, loginResult.RefreshToken, refreshResult.RefreshToken,
			"refresh token should be rotated to a new value")
	})

	t.Run("returns error for invalid refresh token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		refreshResult, err := svc.Refresh(context.Background(), "invalid-token")

		assert.Nil(t, refreshResult)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("returns error for expired token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Create an expired token manually
		token, hash, err := GenerateRefreshToken()
		require.NoError(t, err)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		expiredRT := domain.NewRefreshToken(account.ID, hash, time.Now().Add(-1*time.Hour))
		require.NoError(t, refreshTokenRepo.Create(context.Background(), expiredRT))

		refreshResult, err := svc.Refresh(context.Background(), token)

		assert.Nil(t, refreshResult)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("returns error for revoked token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Create a revoked token
		token, hash, err := GenerateRefreshToken()
		require.NoError(t, err)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		rt := factory.NewRefreshTokenBuilder().
			WithAccountID(account.ID).
			WithTokenHash(hash).
			AsRevoked().
			Build()
		require.NoError(t, refreshTokenRepo.Create(context.Background(), rt))

		refreshResult, err := svc.Refresh(context.Background(), token)

		assert.Nil(t, refreshResult)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("detects reuse and revokes entire family", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register + login
		regResult, err := svc.Register(context.Background())
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP)
		require.NoError(t, err)

		// First refresh succeeds and rotates
		refreshResult, err := svc.Refresh(context.Background(), loginResult.RefreshToken)
		require.NoError(t, err)
		require.NotEmpty(t, refreshResult.RefreshToken)

		// Reusing the original token should trigger reuse detection
		reuseResult, err := svc.Refresh(context.Background(), loginResult.RefreshToken)

		assert.Nil(t, reuseResult)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)

		// The rotated token should also be unusable (family revoked)
		finalResult, err := svc.Refresh(context.Background(), refreshResult.RefreshToken)
		assert.Nil(t, finalResult)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})
}

// --- Logout ---

func TestAuthService_Logout(t *testing.T) {
	t.Run("deletes refresh token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register + login
		regResult, err := svc.Register(context.Background())
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP)
		require.NoError(t, err)

		// Logout
		err = svc.Logout(context.Background(), loginResult.RefreshToken)
		assert.NoError(t, err)

		// Token should be gone
		hash := HashSHA256(loginResult.RefreshToken)
		rt, err := refreshTokenRepo.GetByHash(context.Background(), hash)
		require.NoError(t, err)
		assert.Nil(t, rt, "token should be deleted after logout")
	})

	t.Run("returns nil for non-existent token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		err := svc.Logout(context.Background(), "nonexistent-token")
		assert.NoError(t, err)
	})
}

// --- GetAccount ---

func TestAuthService_GetAccount(t *testing.T) {
	t.Run("returns account when found", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		account := factory.NewAccountBuilder().WithPlan(domain.PlanPremium).Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		result, err := svc.GetAccount(context.Background(), account.ID)

		require.NoError(t, err)
		assert.Equal(t, account.ID, result.ID)
		assert.Equal(t, domain.PlanPremium, result.Plan)
	})

	t.Run("returns error when account not found", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.GetAccount(context.Background(), uuid.New())

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})
}

// --- RotateOSP ---

func TestAuthService_RotateOSP(t *testing.T) {
	t.Run("generates new OSP and invalidates sessions", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register + login
		regResult, err := svc.Register(context.Background())
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP)
		require.NoError(t, err)
		require.NotEmpty(t, loginResult.RefreshToken)

		// Rotate OSP
		newOSP, err := svc.RotateOSP(context.Background(), regResult.AccountID)

		require.NoError(t, err)
		assert.NotEmpty(t, newOSP, "new OSP should be returned")
		assert.NotEqual(t, regResult.OSP, newOSP, "new OSP should differ from old")

		// Old refresh token should be invalidated
		hash := HashSHA256(loginResult.RefreshToken)
		rt, err := refreshTokenRepo.GetByHash(context.Background(), hash)
		require.NoError(t, err)
		assert.Nil(t, rt, "old refresh tokens should be deleted after OSP rotation")
	})

	t.Run("returns error when account not found", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		newOSP, err := svc.RotateOSP(context.Background(), uuid.New())

		assert.Empty(t, newOSP)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})
}
