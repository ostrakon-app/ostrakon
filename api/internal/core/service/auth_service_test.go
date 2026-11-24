package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func testAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		JWTSecret:        "test-secret-key-for-testing-purposes-only",
		OSPPepper:        "test-osp-pepper-at-least-32-characters",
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
	accountRepo.LinkedRefreshTokens = refreshTokenRepo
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

		result, err := svc.Register(context.Background(), domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEmpty(t, result.OSP, "OSP should not be empty")
		assert.NotEqual(t, uuid.Nil, result.AccountID, "AccountID should not be nil UUID")

		// Verify account was stored
		account, err := accountRepo.GetByID(context.Background(), result.AccountID)
		require.NoError(t, err)
		assert.NotNil(t, account)
		assert.NotEmpty(t, account.PassphraseHash, "passphrase hash should be stored")
		assert.NotNil(t, account.PassphraseBlindIndex, "blind index should be stored")
		assert.Equal(t, domain.PlanAdmin, account.Plan, "the first account of an empty instance is the admin")
	})

	t.Run("only the first account is admin", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		first, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		second, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)

		a1, _ := accountRepo.GetByID(context.Background(), first.AccountID)
		a2, _ := accountRepo.GetByID(context.Background(), second.AccountID)
		assert.Equal(t, domain.PlanAdmin, a1.Plan)
		assert.Equal(t, domain.PlanFree, a2.Plan)
	})

	t.Run("returns error on repo failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = fmt.Errorf("db error")
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background(), domain.ClientInfo{})

		assert.Nil(t, result)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to create account")
	})

	t.Run("is not resolvable via legacy SHA256 index", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)

		// Anti-downgrade: a freshly registered account must only be resolvable via
		// the HMAC index, never via the unsalted legacy SHA256(osp).
		resolved, err := accountRepo.GetByBlindIndex(context.Background(), HashSHA256(result.OSP))
		require.NoError(t, err)
		assert.Nil(t, resolved, "account must not be resolvable via legacy SHA256 index")

		resolved, err = accountRepo.GetByBlindIndex(context.Background(), HMACBlindIndex(result.OSP, svc.cfg.OSPPepper))
		require.NoError(t, err)
		require.NotNil(t, resolved)
		assert.Equal(t, result.AccountID, resolved.ID)
	})
}

// --- Login ---

func TestAuthService_Login(t *testing.T) {
	t.Run("authenticates with valid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		// Register first to get a valid OSP
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)

		// Login with the OSP
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEmpty(t, loginResult.AccessToken, "access token should not be empty")
		assert.NotEmpty(t, loginResult.RefreshToken, "refresh token should not be empty")
		assert.Greater(t, loginResult.ExpiresIn, int64(0), "expires_in should be positive")
	})

	t.Run("looks up by HMAC blind index first", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)

		// Clear lookups recorded during Register to observe Login lookups only.
		accountRepo.BlindIndexLookups = nil

		_, err = svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
		require.NoError(t, err)

		require.Len(t, accountRepo.BlindIndexLookups, 1,
			"an HMAC hit must not trigger the legacy fallback lookup")
		assert.Equal(t, HMACBlindIndex(regResult.OSP, svc.cfg.OSPPepper), accountRepo.BlindIndexLookups[0])
	})

	t.Run("lazily migrates legacy SHA256 blind index on login", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		const osp = "legacy-osp-value"
		hash, err := HashArgon2(osp, svc.cfg)
		require.NoError(t, err)

		legacyIndex := HashSHA256(osp)
		account := domain.NewAccount(hash, &legacyIndex)
		require.NoError(t, accountRepo.Create(context.Background(), account))

		_, err = svc.Login(context.Background(), osp, domain.ClientInfo{})
		require.NoError(t, err)

		// First HMAC, then legacy fallback.
		require.Len(t, accountRepo.BlindIndexLookups, 2)
		assert.Equal(t, HMACBlindIndex(osp, svc.cfg.OSPPepper), accountRepo.BlindIndexLookups[0])
		assert.Equal(t, legacyIndex, accountRepo.BlindIndexLookups[1])

		// The account's stored index is now the HMAC value.
		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.PassphraseBlindIndex)
		assert.Equal(t, HMACBlindIndex(osp, svc.cfg.OSPPepper), *stored.PassphraseBlindIndex)

		// A second login hits the HMAC path directly.
		accountRepo.BlindIndexLookups = nil
		_, err = svc.Login(context.Background(), osp, domain.ClientInfo{})
		require.NoError(t, err)
		require.Len(t, accountRepo.BlindIndexLookups, 1)
		assert.Equal(t, HMACBlindIndex(osp, svc.cfg.OSPPepper), accountRepo.BlindIndexLookups[0])
	})

	t.Run("returns error for invalid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		loginResult, err := svc.Login(context.Background(), "nonexistent-osp-value", domain.ClientInfo{})

		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidOSP)
	})

	t.Run("does not re-key legacy index when OSP fails verification", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		const suppliedOSP = "supplied-osp-value"
		const realOSP = "real-osp-value"

		// Legacy-index account whose index matches the supplied OSP but whose
		// Argon2 hash belongs to a different OSP. The legacy hit must fail
		// verification and must NOT trigger the re-key UPDATE.
		legacyIndex := HashSHA256(suppliedOSP)
		realHash, err := HashArgon2(realOSP, svc.cfg)
		require.NoError(t, err)
		account := domain.NewAccount(realHash, &legacyIndex)
		require.NoError(t, accountRepo.Create(context.Background(), account))

		loginResult, err := svc.Login(context.Background(), suppliedOSP, domain.ClientInfo{})

		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidOSP)

		// HMAC miss then legacy hit, but the failed Argon2 gate means no re-key.
		require.Len(t, accountRepo.BlindIndexLookups, 2)
		assert.Equal(t, HMACBlindIndex(suppliedOSP, svc.cfg.OSPPepper), accountRepo.BlindIndexLookups[0])
		assert.Equal(t, legacyIndex, accountRepo.BlindIndexLookups[1])

		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.PassphraseBlindIndex)
		assert.Equal(t, legacyIndex, *stored.PassphraseBlindIndex,
			"legacy blind index must not be re-keyed when Argon2 verification fails")
	})

	t.Run("returns error when account not found by blind index", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.GetByBlindIndexErr = fmt.Errorf("db error")
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		loginResult, err := svc.Login(context.Background(), "some-osp", domain.ClientInfo{})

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
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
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
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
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
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
		require.NoError(t, err)

		// Logout
		err = svc.Logout(context.Background(), loginResult.RefreshToken, domain.ClientInfo{})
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

		err := svc.Logout(context.Background(), "nonexistent-token", domain.ClientInfo{})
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
		regResult, err := svc.Register(context.Background(), domain.ClientInfo{})
		require.NoError(t, err)
		loginResult, err := svc.Login(context.Background(), regResult.OSP, domain.ClientInfo{})
		require.NoError(t, err)
		require.NotEmpty(t, loginResult.RefreshToken)

		// Rotate OSP
		newOSP, err := svc.RotateOSP(context.Background(), regResult.AccountID, domain.ClientInfo{})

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

		newOSP, err := svc.RotateOSP(context.Background(), uuid.New(), domain.ClientInfo{})

		assert.Empty(t, newOSP)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})
}

func TestAuthService_RotateOSP_Atomic(t *testing.T) {
	ctx := context.Background()

	t.Run("token revocation failure leaves the old OSP valid", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		accountRepo.LinkedRefreshTokens = refreshTokenRepo
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		reg, err := svc.Register(ctx, domain.ClientInfo{})
		require.NoError(t, err)
		login, err := svc.Login(ctx, reg.OSP, domain.ClientInfo{})
		require.NoError(t, err)
		before, err := accountRepo.GetByID(ctx, reg.AccountID)
		require.NoError(t, err)
		hashBefore, indexBefore := before.PassphraseHash, *before.PassphraseBlindIndex

		refreshTokenRepo.DeleteByAccountIDErr = fmt.Errorf("db down")
		newOSP, err := svc.RotateOSP(ctx, reg.AccountID, domain.ClientInfo{})

		require.Error(t, err)
		assert.Empty(t, newOSP)
		after, err := accountRepo.GetByID(ctx, reg.AccountID)
		require.NoError(t, err)
		assert.Equal(t, hashBefore, after.PassphraseHash)
		assert.Equal(t, indexBefore, *after.PassphraseBlindIndex)

		refreshTokenRepo.DeleteByAccountIDErr = nil
		_, err = svc.Login(ctx, reg.OSP, domain.ClientInfo{})
		assert.NoError(t, err, "old OSP must still log in")
		rt, err := refreshTokenRepo.GetByHash(ctx, HashSHA256(login.RefreshToken))
		require.NoError(t, err)
		assert.NotNil(t, rt, "refresh tokens must be untouched")
	})

	t.Run("success swaps the OSP and revokes refresh tokens", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		accountRepo.LinkedRefreshTokens = refreshTokenRepo
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		reg, err := svc.Register(ctx, domain.ClientInfo{})
		require.NoError(t, err)
		login, err := svc.Login(ctx, reg.OSP, domain.ClientInfo{})
		require.NoError(t, err)

		newOSP, err := svc.RotateOSP(ctx, reg.AccountID, domain.ClientInfo{})
		require.NoError(t, err)

		_, err = svc.Login(ctx, newOSP, domain.ClientInfo{})
		assert.NoError(t, err, "new OSP must log in")
		_, err = svc.Login(ctx, reg.OSP, domain.ClientInfo{})
		assert.Error(t, err, "old OSP must be rejected")
		rt, err := refreshTokenRepo.GetByHash(ctx, HashSHA256(login.RefreshToken))
		require.NoError(t, err)
		assert.Nil(t, rt)
	})

	t.Run("audit failure after commit still returns the new OSP", func(t *testing.T) {
		svc, accountRepo, _, _, loginEventRepo := setupAuthTrackingService()
		loginEventRepo.CreateErr = fmt.Errorf("audit down")

		reg, err := svc.Register(ctx, domain.ClientInfo{})
		require.NoError(t, err)

		newOSP, err := svc.RotateOSP(ctx, reg.AccountID, domain.ClientInfo{})
		require.NoError(t, err)
		require.NotEmpty(t, newOSP)

		account, err := accountRepo.GetByID(ctx, reg.AccountID)
		require.NoError(t, err)
		valid, err := VerifyArgon2(newOSP, account.PassphraseHash, svc.cfg)
		require.NoError(t, err)
		assert.True(t, valid)
	})
}
