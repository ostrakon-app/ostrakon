package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

const testPassword = "correct-horse-battery-staple"

func testAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		JWTSecret:        "test-secret-key-for-testing-purposes-only",
		JWTExpiry:        15 * time.Minute,
		RefreshExpiry:    7 * 24 * time.Hour,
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
	t.Run("creates account and returns auto-login tokens", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background(), "  Alice_1 ", " Alice@Example.COM ", testPassword, domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, result.AccountID, "AccountID should not be nil UUID")
		assert.Equal(t, "alice_1", result.Username)
		assert.Equal(t, "alice@example.com", result.Email)
		assert.NotEmpty(t, result.AccessToken, "access token should be issued on register")
		assert.NotEmpty(t, result.RefreshToken, "refresh token should be issued on register")
		assert.Greater(t, result.ExpiresIn, int64(0), "expires_in should be positive")

		// Verify account was stored with normalized values and password hash.
		account, err := accountRepo.GetByID(context.Background(), result.AccountID)
		require.NoError(t, err)
		require.NotNil(t, account)
		require.NotNil(t, account.Username)
		assert.Equal(t, "alice_1", *account.Username)
		require.NotNil(t, account.Email)
		assert.Equal(t, "alice@example.com", *account.Email)
		require.NotNil(t, account.PasswordHash)
		valid, err := VerifyArgon2(testPassword, *account.PasswordHash, svc.cfg)
		require.NoError(t, err)
		assert.True(t, valid)
		assert.Equal(t, domain.PlanAdmin, account.Plan, "the first account of an empty instance is the admin")

		// Verify refresh token was persisted.
		rt, err := refreshTokenRepo.GetByHash(context.Background(), HashSHA256(result.RefreshToken))
		require.NoError(t, err)
		require.NotNil(t, rt)
		assert.Equal(t, result.AccountID, rt.AccountID)
	})

	t.Run("only the first account is admin", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		first, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)
		second, err := svc.Register(context.Background(), "bob", "bob@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		a1, _ := accountRepo.GetByID(context.Background(), first.AccountID)
		a2, _ := accountRepo.GetByID(context.Background(), second.AccountID)
		assert.Equal(t, domain.PlanAdmin, a1.Plan)
		assert.Equal(t, domain.PlanFree, a2.Plan)
	})

	t.Run("rejects invalid username, email, or password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		_, err := svc.Register(context.Background(), "ab", "alice@example.com", testPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, domain.ErrInvalidUsername)

		_, err = svc.Register(context.Background(), "alice", "not-an-email", testPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, domain.ErrInvalidEmail)

		_, err = svc.Register(context.Background(), "alice", "alice@example.com", "short", domain.ClientInfo{})
		assert.ErrorIs(t, err, domain.ErrInvalidPassword)
	})

	t.Run("rejects a reserved username", func(t *testing.T) {
		svc := setupAuthService(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())

		_, err := svc.Register(context.Background(), "Admin", "alice@example.com", testPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, domain.ErrUsernameReserved)
	})

	t.Run("returns ErrUsernameTaken on duplicate username", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		_, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		result, err := svc.Register(context.Background(), "ALICE", "other@example.com", testPassword, domain.ClientInfo{})
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrUsernameTaken)
	})

	t.Run("returns ErrRegistrationConflict on duplicate email", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		_, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		result, err := svc.Register(context.Background(), "bob", "ALICE@EXAMPLE.COM", testPassword, domain.ClientInfo{})
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRegistrationConflict)
	})

	t.Run("returns ErrUsernameTaken when both are taken and the store reports the email first", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		cfg := testAuthConfig()
		svc := NewAuthService(emailFirstRepo{accountRepo}, mock.NewMockRefreshTokenRepository(), NewJWTService(cfg), cfg)
		seed := domain.NewAccount("alice", "alice@example.com", nil)
		require.NoError(t, accountRepo.Create(context.Background(), seed))

		result, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrUsernameTaken)
	})

	t.Run("returns a plain error when the username lookup fails after an email conflict", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.UsernameExistsErr = assert.AnError
		cfg := testAuthConfig()
		svc := NewAuthService(emailFirstRepo{accountRepo}, mock.NewMockRefreshTokenRepository(), NewJWTService(cfg), cfg)

		result, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		assert.Nil(t, result)
		assert.ErrorIs(t, err, assert.AnError)
		assert.NotErrorIs(t, err, ErrRegistrationConflict)
	})

	t.Run("returns error on repo failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = fmt.Errorf("db error")
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		result, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})

		assert.Nil(t, result)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to create account")
	})
}

// --- Login ---

func TestAuthService_Login(t *testing.T) {
	t.Run("authenticates by username case-insensitively", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		_, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		loginResult, err := svc.Login(context.Background(), "  ALICE ", testPassword, domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEmpty(t, loginResult.AccessToken)
		assert.NotEmpty(t, loginResult.RefreshToken)
		assert.Greater(t, loginResult.ExpiresIn, int64(0))
	})

	t.Run("authenticates by email case-insensitively", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		_, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		loginResult, err := svc.Login(context.Background(), "  ALICE@EXAMPLE.COM ", testPassword, domain.ClientInfo{})

		require.NoError(t, err)
		assert.NotEmpty(t, loginResult.AccessToken)
		assert.NotEmpty(t, loginResult.RefreshToken)
		assert.Greater(t, loginResult.ExpiresIn, int64(0))
	})

	t.Run("rejects wrong password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		_, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		loginResult, err := svc.Login(context.Background(), "alice", "wrong-password-here", domain.ClientInfo{})

		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("rejects missing user", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		loginResult, err := svc.Login(context.Background(), "nobody", testPassword, domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)

		loginResult, err = svc.Login(context.Background(), "nobody@example.com", testPassword, domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("rejects SSO-only account with nil PasswordHash", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		ssoAccount := factory.NewAccountBuilder().
			WithUsername("sso_user").
			WithEmail("sso@example.com").
			WithoutPassword().
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), ssoAccount))

		loginResult, err := svc.Login(context.Background(), "sso_user", testPassword, domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)

		loginResult, err = svc.Login(context.Background(), "sso@example.com", "", domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("rejects reserved system account (uuid.Nil)", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		hash, err := HashArgon2(testPassword, svc.cfg)
		require.NoError(t, err)
		systemAccount := factory.NewAccountBuilder().
			WithID(uuid.Nil).
			WithUsername("system").
			WithPasswordHash(hash).
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), systemAccount))

		loginResult, err := svc.Login(context.Background(), "system", testPassword, domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("returns error on repo lookup failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.GetByUsernameErr = fmt.Errorf("db error")
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		loginResult, err := svc.Login(context.Background(), "alice", testPassword, domain.ClientInfo{})
		assert.Nil(t, loginResult)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to lookup account")

		accountRepo.GetByEmailErr = fmt.Errorf("db error")
		loginResult, err = svc.Login(context.Background(), "alice@example.com", testPassword, domain.ClientInfo{})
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

		regResult, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		refreshResult, err := svc.Refresh(context.Background(), regResult.RefreshToken)

		require.NoError(t, err)
		assert.NotEmpty(t, refreshResult.AccessToken, "new access token should not be empty")
		assert.NotEmpty(t, refreshResult.RefreshToken, "new refresh token should not be empty")
		assert.NotEqual(t, regResult.RefreshToken, refreshResult.RefreshToken,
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

		regResult, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		refreshResult, err := svc.Refresh(context.Background(), regResult.RefreshToken)
		require.NoError(t, err)
		require.NotEmpty(t, refreshResult.RefreshToken)

		reuseResult, err := svc.Refresh(context.Background(), regResult.RefreshToken)

		assert.Nil(t, reuseResult)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)

		finalResult, err := svc.Refresh(context.Background(), refreshResult.RefreshToken)
		assert.Nil(t, finalResult)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("keeps the repository error when revoking the family fails", func(t *testing.T) {
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(mock.NewMockAccountRepository(), refreshTokenRepo)

		regResult, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)
		_, err = svc.Refresh(context.Background(), regResult.RefreshToken)
		require.NoError(t, err)

		dbErr := errors.New("db down")
		refreshTokenRepo.RevokeFamilyErr = dbErr
		_, err = svc.Refresh(context.Background(), regResult.RefreshToken)

		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
		assert.ErrorIs(t, err, dbErr)
	})
}

// --- Logout ---

func TestAuthService_Logout(t *testing.T) {
	t.Run("deletes refresh token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		regResult, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		err = svc.Logout(context.Background(), regResult.RefreshToken, domain.ClientInfo{})
		assert.NoError(t, err)

		hash := HashSHA256(regResult.RefreshToken)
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

// --- ChangePassword ---

func TestAuthService_ChangePassword(t *testing.T) {
	ctx := context.Background()
	const newPassword = "new-strong-password-42"

	t.Run("updates password hash and revokes refresh tokens", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		err = svc.ChangePassword(ctx, reg.AccountID, testPassword, newPassword, domain.ClientInfo{})
		require.NoError(t, err)

		// Old refresh token should be revoked.
		rt, err := refreshTokenRepo.GetByHash(ctx, HashSHA256(reg.RefreshToken))
		require.NoError(t, err)
		assert.Nil(t, rt, "refresh tokens should be deleted after password change")

		// New password logs in; old password is rejected.
		_, err = svc.Login(ctx, "alice", newPassword, domain.ClientInfo{})
		assert.NoError(t, err)
		_, err = svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("rejects wrong current password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshTokenRepo)

		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		err = svc.ChangePassword(ctx, reg.AccountID, "wrong-current-password", newPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrInvalidCredentials)

		// Refresh token must remain intact.
		rt, err := refreshTokenRepo.GetByHash(ctx, HashSHA256(reg.RefreshToken))
		require.NoError(t, err)
		assert.NotNil(t, rt)
	})

	t.Run("rejects weak new password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		err = svc.ChangePassword(ctx, reg.AccountID, testPassword, "short", domain.ClientInfo{})
		assert.ErrorIs(t, err, domain.ErrInvalidPassword)
	})

	t.Run("rejects SSO-only account without password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		sso := factory.NewAccountBuilder().WithUsername("sso_user").WithoutPassword().Build()
		require.NoError(t, accountRepo.Create(ctx, sso))

		err := svc.ChangePassword(ctx, sso.ID, testPassword, newPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("returns ErrAccountNotFound for unknown account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		err := svc.ChangePassword(ctx, uuid.New(), testPassword, newPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})

	t.Run("rejects reserved system account (uuid.Nil)", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		err := svc.ChangePassword(ctx, uuid.Nil, testPassword, newPassword, domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})
}

// --- Session id in access tokens ---

func accessSessionID(t *testing.T, svc *AuthService, accessToken string) uuid.UUID {
	t.Helper()
	claims, err := svc.jwtService.Validate(accessToken)
	require.NoError(t, err)
	return claims.SID
}

func familyOf(t *testing.T, repo *mock.MockRefreshTokenRepository, rawRefresh string) uuid.UUID {
	t.Helper()
	rt, err := repo.GetByHash(context.Background(), HashSHA256(rawRefresh))
	require.NoError(t, err)
	require.NotNil(t, rt)
	return rt.FamilyID
}

func TestAuthService_AccessTokenCarriesSessionID(t *testing.T) {
	ctx := context.Background()
	accountRepo := mock.NewMockAccountRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	svc := setupAuthService(accountRepo, refreshTokenRepo)

	reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	regFamily := familyOf(t, refreshTokenRepo, reg.RefreshToken)
	assert.NotEqual(t, uuid.Nil, regFamily)
	assert.Equal(t, regFamily, accessSessionID(t, svc, reg.AccessToken), "register")

	login, err := svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	family := familyOf(t, refreshTokenRepo, login.RefreshToken)
	assert.NotEqual(t, regFamily, family)
	assert.Equal(t, family, accessSessionID(t, svc, login.AccessToken), "login")

	refreshed, err := svc.Refresh(ctx, login.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, family, accessSessionID(t, svc, refreshed.AccessToken), "refresh keeps the session id")

	again, err := svc.Refresh(ctx, refreshed.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, family, accessSessionID(t, svc, again.AccessToken), "second rotation")
}

func TestAuthService_UpdateUsername_Reserved(t *testing.T) {
	accountRepo := mock.NewMockAccountRepository()
	svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

	result, err := svc.Register(context.Background(), "alice", "alice@example.com", testPassword, domain.ClientInfo{})
	require.NoError(t, err)

	_, err = svc.UpdateUsername(context.Background(), result.AccountID, "Admin")
	assert.ErrorIs(t, err, domain.ErrUsernameReserved)

	account, err := accountRepo.GetByID(context.Background(), result.AccountID)
	require.NoError(t, err)
	assert.Equal(t, "alice", *account.Username, "a refused rename keeps the name")
}

// emailFirstRepo reports the email conflict even when the username conflicts
// too, like a store whose unique indexes fire in the other order.
type emailFirstRepo struct{ *mock.MockAccountRepository }

func (emailFirstRepo) CreateBootstrap(context.Context, *domain.Account) error {
	return port.ErrEmailTaken
}
