package handler_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

const (
	testUsername = "alice"
	testEmail    = "alice@example.com"
	testPassword = "correct-horse-battery-staple"
)

// testAuthConfig returns a minimal auth config for testing
func testAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		JWTSecret:        "test-secret-key-for-testing-purposes-only",
		JWTExpiry:        15 * time.Minute,
		RefreshExpiry:    7 * 24 * time.Hour,
		ArgonMemory:      1024, // Low for fast tests
		ArgonIterations:  1,
		ArgonParallelism: 1,
		ArgonSaltLength:  16,
		ArgonKeyLength:   32,
	}
}

// setupAuthHandler creates an auth handler with mock repositories
func setupAuthHandler(accountRepo *mock.MockAccountRepository, refreshTokenRepo *mock.MockRefreshTokenRepository) *handler.AuthHandler {
	cfg := testAuthConfig()
	jwtService := service.NewJWTService(cfg)
	authService := service.NewAuthService(accountRepo, refreshTokenRepo, jwtService, cfg)
	return handler.NewAuthHandler(authService)
}

func defaultRegisterRequest() dto.RegisterRequest {
	return dto.RegisterRequest{
		Username: testUsername,
		Email:    testEmail,
		Password: testPassword,
	}
}

func TestAuthHandler_Register_SignupClosed(t *testing.T) {
	accountRepo := mock.NewMockAccountRepository()
	authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository()).WithSignupClosed()
	app := fiber.New()
	app.Post("/auth/register", authHandler.Register)

	resp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
	require.NoError(t, err)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)
	testutil.AssertErrorResponse(t, resp, "registration_disabled")
	all, _ := accountRepo.GetAll(context.Background())
	assert.Empty(t, all, "no account is created")
}

func TestAuthHandler_Register(t *testing.T) {
	t.Run("creates account, returns tokens and sets refresh cookie", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo).
			WithCookieConfig(config.CookieConfig{Name: "os_refresh", Path: "/api/v1/auth"}, 3600)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		req := testutil.NewPostRequest(t, "/auth/register", dto.RegisterRequest{
			Username: "  Alice ",
			Email:    " Alice@Example.COM ",
			Password: testPassword,
		})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)
		assert.Contains(t, resp.Header.Get("Set-Cookie"), "os_refresh=")

		var result dto.RegisterResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEqual(t, uuid.Nil, result.AccountID)
		assert.Equal(t, "alice", result.Username)
		assert.Equal(t, "alice@example.com", result.Email)
		assert.NotEmpty(t, result.AccessToken)
		assert.NotEmpty(t, result.RefreshToken)
		assert.Greater(t, result.ExpiresIn, int64(0))

		account, err := accountRepo.GetByID(context.Background(), result.AccountID)
		require.NoError(t, err)
		require.NotNil(t, account)
		require.NotNil(t, account.Username)
		require.NotNil(t, account.Email)
		require.NotNil(t, account.PasswordHash)
		assert.Equal(t, "alice", *account.Username)
		assert.Equal(t, "alice@example.com", *account.Email)
		assert.NotEmpty(t, *account.PasswordHash)
	})

	t.Run("returns 400 on invalid fields", func(t *testing.T) {
		tests := []struct {
			name    string
			req     dto.RegisterRequest
			errCode string
		}{
			{"invalid username", dto.RegisterRequest{Username: "a@b", Email: testEmail, Password: testPassword}, "invalid_username"},
			{"short username", dto.RegisterRequest{Username: "ab", Email: testEmail, Password: testPassword}, "invalid_username"},
			{"reserved username", dto.RegisterRequest{Username: "Admin", Email: testEmail, Password: testPassword}, "username_reserved"},
			{"invalid email", dto.RegisterRequest{Username: testUsername, Email: "not-an-email", Password: testPassword}, "invalid_email"},
			{"short password", dto.RegisterRequest{Username: testUsername, Email: testEmail, Password: "short"}, "invalid_password"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
				app := fiber.New()
				app.Post("/auth/register", authHandler.Register)

				resp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", tt.req))
				require.NoError(t, err)
				defer resp.Body.Close()

				testutil.AssertStatus(t, http.StatusBadRequest, resp)
				testutil.AssertErrorResponse(t, resp, tt.errCode)
			})
		}
	})

	t.Run("returns 409 on duplicate username or email", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		first, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		first.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, first)

		dupUser, err := app.Test(testutil.NewPostRequest(t, "/auth/register", dto.RegisterRequest{
			Username: testUsername,
			Email:    "other@example.com",
			Password: testPassword,
		}))
		require.NoError(t, err)
		defer dupUser.Body.Close()
		testutil.AssertStatus(t, http.StatusConflict, dupUser)
		testutil.AssertErrorResponse(t, dupUser, "username_taken")

		dupEmail, err := app.Test(testutil.NewPostRequest(t, "/auth/register", dto.RegisterRequest{
			Username: "bob",
			Email:    testEmail,
			Password: testPassword,
		}))
		require.NoError(t, err)
		defer dupEmail.Body.Close()
		testutil.AssertStatus(t, http.StatusConflict, dupEmail)
		testutil.AssertErrorResponse(t, dupEmail, "registration_conflict")

		// Contract: both taken answers username_taken (the mock checks the username first;
		// the store-order case is covered in the service tests).
		both, err := app.Test(testutil.NewPostRequest(t, "/auth/register", dto.RegisterRequest{
			Username: testUsername,
			Email:    testEmail,
			Password: testPassword,
		}))
		require.NoError(t, err)
		defer both.Body.Close()
		testutil.AssertStatus(t, http.StatusConflict, both)
		testutil.AssertErrorResponse(t, both, "username_taken")
	})

	t.Run("returns 500 when account creation fails", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = assert.AnError
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusInternalServerError, resp)
		testutil.AssertErrorResponse(t, resp, "registration_failed")
	})
}

func TestAuthHandler_Login(t *testing.T) {
	t.Run("returns tokens for valid username or email and password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/login", authHandler.Login)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		registerResp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, registerResp)

		for _, identifier := range []string{testUsername, testEmail, "ALICE@EXAMPLE.COM"} {
			loginReq := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{
				Identifier: identifier,
				Password:   testPassword,
			})
			resp, err := app.Test(loginReq)
			require.NoError(t, err)

			testutil.AssertStatus(t, http.StatusOK, resp)
			var result dto.LoginResponse
			testutil.ParseJSONResponse(t, resp, &result)
			resp.Body.Close()

			assert.NotEmpty(t, result.AccessToken)
			assert.NotEmpty(t, result.RefreshToken)
			assert.Greater(t, result.ExpiresIn, int64(0))
		}
	})

	t.Run("returns 400 for missing identifier or password", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/login", authHandler.Login)

		for _, body := range []dto.LoginRequest{
			{},
			{Identifier: testUsername},
			{Password: testPassword},
		} {
			resp, err := app.Test(testutil.NewPostRequest(t, "/auth/login", body))
			require.NoError(t, err)
			testutil.AssertStatus(t, http.StatusBadRequest, resp)
			testutil.AssertErrorResponse(t, resp, "invalid_request")
			resp.Body.Close()
		}
	})

	t.Run("returns 400 for invalid JSON body", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/login", authHandler.Login)

		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 401 for invalid credentials", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/login", authHandler.Login)

		regResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		regResp.Body.Close()

		for _, body := range []dto.LoginRequest{
			{Identifier: "nobody", Password: testPassword},
			{Identifier: testUsername, Password: "wrong-password-123"},
		} {
			resp, err := app.Test(testutil.NewPostRequest(t, "/auth/login", body))
			require.NoError(t, err)
			testutil.AssertStatus(t, http.StatusUnauthorized, resp)
			testutil.AssertErrorResponse(t, resp, "invalid_credentials")
			resp.Body.Close()
		}
	})
}

func TestAuthHandler_Refresh(t *testing.T) {
	t.Run("returns new tokens for valid refresh token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/refresh", authHandler.Refresh)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		registerResp.Body.Close()

		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.LoginResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result.AccessToken)
		assert.NotEmpty(t, result.RefreshToken)
		assert.NotEqual(t, registerResult.RefreshToken, result.RefreshToken)
	})

	t.Run("returns 400 for missing refresh_token", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/refresh", authHandler.Refresh)

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{}))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 401 for invalid refresh token", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/refresh", authHandler.Refresh)

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: "invalid-token"}))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_token")
	})

	t.Run("replayed rotated token answers exactly like an invalid one and clears the cookie", func(t *testing.T) {
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), refreshTokenRepo).
			WithCookieConfig(config.CookieConfig{Name: "os_refresh", Path: "/api/v1/auth"}, 3600)
		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/refresh", authHandler.Refresh)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		registerResp.Body.Close()

		first, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken}))
		require.NoError(t, err)
		first.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, first)

		post := func(token string) (*http.Response, []byte) {
			resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: token}))
			require.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			return resp, body
		}
		assertCleared := func(resp *http.Response) {
			cookie := strings.Join(resp.Header.Values("Set-Cookie"), ";")
			assert.Contains(t, cookie, "os_refresh=;")
			assert.Contains(t, cookie, "expires=Thu, 01 Jan 1970")
		}

		invalidResp, invalidBody := post("invalid-token")
		testutil.AssertStatus(t, http.StatusUnauthorized, invalidResp)
		assertCleared(invalidResp)

		// Replay of the rotated token: same status and body as an invalid token.
		resp, body := post(registerResult.RefreshToken)
		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		assert.JSONEq(t, string(invalidBody), string(body))
		assertCleared(resp)
	})

	t.Run("returns 401 when revoking the family fails after reuse", func(t *testing.T) {
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), refreshTokenRepo)
		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/refresh", authHandler.Refresh)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		registerResp.Body.Close()

		first, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken}))
		require.NoError(t, err)
		first.Body.Close()

		refreshTokenRepo.RevokeFamilyErr = errors.New("db down")
		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken}))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_token")
	})
}

func TestAuthHandler_Me(t *testing.T) {
	t.Run("returns account info including username, email and has_password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())

		account := factory.NewAccountBuilder().
			WithUsername(testUsername).
			WithEmail(testEmail).
			WithPasswordHash("hashed-password").
			WithPlan(domain.PlanPremium).
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/auth/me"))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.AccountResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, account.ID, result.ID)
		require.NotNil(t, result.Username)
		assert.Equal(t, testUsername, *result.Username)
		require.NotNil(t, result.Email)
		assert.Equal(t, testEmail, *result.Email)
		assert.True(t, result.HasPassword)
		assert.Equal(t, "premium", result.Plan)
		assert.Equal(t, 100, result.Limits.MaxTriggers)
		assert.Equal(t, "1 year", result.Limits.Retention)
		assert.False(t, result.Limits.IsUnlimited)
	})

	t.Run("reports has_password false for passwordless SSO account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())

		account := factory.NewAccountBuilder().
			WithUsername("sso-user").
			WithEmail("sso@example.com").
			WithoutPassword().
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/auth/me"))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result dto.AccountResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.False(t, result.HasPassword)
	})

	t.Run("reports unlimited limits when plans are disabled", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository()).WithPlansDisabled()
		account := factory.NewAccountBuilder().WithPlan(domain.PlanFree).Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/auth/me"))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result dto.AccountResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.True(t, result.Limits.IsUnlimited)
		assert.Zero(t, result.Limits.MaxTriggers)
		assert.Zero(t, result.Limits.RPM)
		assert.Equal(t, "unlimited", result.Limits.Retention)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/auth/me"))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAuthHandler_Logout(t *testing.T) {
	t.Run("invalidates refresh token", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/logout", authHandler.Logout)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		registerResp.Body.Close()

		req := testutil.NewPostRequest(t, "/auth/logout", dto.LogoutRequest{RefreshToken: registerResult.RefreshToken})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		testutil.AssertSuccessResponse(t, resp)
	})

	t.Run("returns 400 for missing refresh_token", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())
		app := fiber.New()
		app.Post("/auth/logout", authHandler.Logout)

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/logout", dto.LogoutRequest{}))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestAuthHandler_LogoutAll(t *testing.T) {
	t.Run("invalidates all refresh tokens for account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		_ = refreshTokenRepo.Create(context.Background(), factory.ValidRefreshToken(account.ID))
		_ = refreshTokenRepo.Create(context.Background(), factory.ValidRefreshToken(account.ID))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/logout-all", authHandler.LogoutAll)

		resp := testApp.PerformRequestNoError(testutil.NewRequest(http.MethodPost, "/auth/logout-all", nil))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		testutil.AssertSuccessResponse(t, resp)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/logout-all", authHandler.LogoutAll)

		resp := testApp.PerformRequestNoError(testutil.NewRequest(http.MethodPost, "/auth/logout-all", nil))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAuthHandler_ChangePassword(t *testing.T) {
	t.Run("updates password, revokes refresh tokens, and returns status ok", func(t *testing.T) {
		cfg := testAuthConfig()
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo).
			WithCookieConfig(config.CookieConfig{Name: "os_refresh", Path: "/api/v1/auth"}, 3600)

		hash, err := service.HashArgon2(testPassword, cfg)
		require.NoError(t, err)
		account := factory.NewAccountBuilder().
			WithUsername(testUsername).
			WithEmail(testEmail).
			WithPasswordHash(hash).
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		rt := factory.ValidRefreshToken(account.ID)
		require.NoError(t, refreshTokenRepo.Create(context.Background(), rt))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/password", authHandler.ChangePassword)

		newPass := "new-correct-horse-battery-staple"
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: testPassword,
			NewPassword:     newPass,
		}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result dto.StatusResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "ok", result.Status)

		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.PasswordHash)
		valid, err := service.VerifyArgon2(newPass, *stored.PasswordHash, cfg)
		require.NoError(t, err)
		assert.True(t, valid)

		storedRT, err := refreshTokenRepo.GetByHash(context.Background(), rt.TokenHash)
		require.NoError(t, err)
		assert.Nil(t, storedRT, "refresh tokens should be revoked on password change")
	})

	t.Run("returns 400 when fields are missing or new_password is too short", func(t *testing.T) {
		cfg := testAuthConfig()
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())

		hash, err := service.HashArgon2(testPassword, cfg)
		require.NoError(t, err)
		account := factory.NewAccountBuilder().WithPasswordHash(hash).Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/password", authHandler.ChangePassword)

		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{}))
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
		resp.Body.Close()

		resp2 := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: testPassword,
			NewPassword:     "short",
		}))
		testutil.AssertStatus(t, http.StatusBadRequest, resp2)
		testutil.AssertErrorResponse(t, resp2, "invalid_password")
		resp2.Body.Close()
	})

	t.Run("returns 403 invalid_credentials when current_password is wrong, 403 stepup_required when the account has no password", func(t *testing.T) {
		cfg := testAuthConfig()
		accountRepo := mock.NewMockAccountRepository()
		authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository())

		hash, err := service.HashArgon2(testPassword, cfg)
		require.NoError(t, err)
		withPw := factory.NewAccountBuilder().WithPasswordHash(hash).Build()
		ssoOnly := factory.NewAccountBuilder().WithoutPassword().Build()
		require.NoError(t, accountRepo.Create(context.Background(), withPw))
		require.NoError(t, accountRepo.Create(context.Background(), ssoOnly))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(withPw.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/password", authHandler.ChangePassword)

		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: "wrong-current-password",
			NewPassword:     "new-valid-password-123",
		}))
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_credentials")
		resp.Body.Close()

		testApp.SetJWTAuth(ssoOnly.ID)
		resp2 := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: testPassword,
			NewPassword:     "new-valid-password-123",
		}))
		testutil.AssertStatus(t, http.StatusForbidden, resp2)
		testutil.AssertErrorResponse(t, resp2, "stepup_required")
		resp2.Body.Close()
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository())

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/password", authHandler.ChangePassword)

		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: testPassword,
			NewPassword:     "new-valid-password-123",
		}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAuthHandler_RefreshReuseGrace(t *testing.T) {
	t.Run("replay inside the grace window returns an access token and no cookie", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		cfg := testAuthConfig()
		cfg.RefreshReuseGrace = 10 * time.Second
		authService := service.NewAuthService(accountRepo, refreshTokenRepo, service.NewJWTService(cfg), cfg)
		authHandler := handler.NewAuthHandler(authService).
			WithCookieConfig(config.CookieConfig{Name: "os_refresh"}, 3600)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/refresh", authHandler.Refresh)

		registerResp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		registerResp.Body.Close()

		// First refresh rotates and sets the child cookie.
		first, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken}))
		require.NoError(t, err)
		testutil.AssertStatus(t, http.StatusOK, first)
		assert.NotEmpty(t, first.Header.Get("Set-Cookie"))
		first.Body.Close()

		// Replay of the old token 2s after rotation.
		old, err := refreshTokenRepo.GetByHash(context.Background(), service.HashSHA256(registerResult.RefreshToken))
		require.NoError(t, err)
		rotatedAt := time.Now().Add(-2 * time.Second)
		refreshTokenRepo.Mutate(old.ID, func(t *domain.RefreshToken) { t.RotatedAt = &rotatedAt })

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: registerResult.RefreshToken}))
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		assert.Empty(t, resp.Header.Get("Set-Cookie"), "the cookie jar must keep the child from the first response")
		var result dto.LoginResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.NotEmpty(t, result.AccessToken)
		assert.Empty(t, result.RefreshToken)
	})
}
