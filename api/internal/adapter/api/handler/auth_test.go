package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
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

// testAuthConfig returns a minimal auth config for testing
func testAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		JWTSecret:        "test-secret-key-for-testing-purposes-only",
		OSPPepper:        "test-osp-pepper-at-least-32-characters",
		JWTExpiry:        15 * time.Minute,
		RefreshExpiry:    7 * 24 * time.Hour,
		OSPLength:        16,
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

func TestAuthHandler_Register_SignupClosed(t *testing.T) {
	accountRepo := mock.NewMockAccountRepository()
	authHandler := setupAuthHandler(accountRepo, mock.NewMockRefreshTokenRepository()).WithSignupClosed()
	app := fiber.New()
	app.Post("/auth/register", authHandler.Register)

	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/auth/register", nil))
	require.NoError(t, err)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)
	testutil.AssertErrorResponse(t, resp, "registration_disabled")
	all, _ := accountRepo.GetAll(context.Background())
	assert.Empty(t, all, "no account is created")
}

func TestAuthHandler_Register(t *testing.T) {
	t.Run("returns OSP and account ID on success", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.RegisterResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result.OSP, "OSP should not be empty")
		assert.NotEqual(t, uuid.Nil, result.AccountID, "AccountID should not be nil")
	})

	t.Run("stores account in repository", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		var result dto.RegisterResponse
		testutil.ParseJSONResponse(t, resp, &result)

		// Verify account was stored
		account, err := accountRepo.GetByID(context.Background(), result.AccountID)
		require.NoError(t, err)
		assert.NotNil(t, account, "Account should be stored in repository")
		assert.NotEmpty(t, account.PassphraseHash, "Passphrase hash should be set")
		assert.NotNil(t, account.PassphraseBlindIndex, "Blind index should be set")
	})

	t.Run("returns 500 when account creation fails", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = assert.AnError
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusInternalServerError, resp)
		testutil.AssertErrorResponse(t, resp, "registration_failed")
	})
}

func TestAuthHandler_Login(t *testing.T) {
	t.Run("returns tokens for valid OSP", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		// Create account via registration first
		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/login", authHandler.Login)

		// Register to get OSP
		registerReq := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		registerResp, _ := app.Test(registerReq)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)

		// Execute login
		loginReq := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{OSP: registerResult.OSP})
		resp, err := app.Test(loginReq)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.LoginResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result.AccessToken, "AccessToken should not be empty")
		assert.NotEmpty(t, result.RefreshToken, "RefreshToken should not be empty")
		assert.Greater(t, result.ExpiresIn, int64(0), "ExpiresIn should be positive")
	})

	t.Run("returns 400 for missing OSP", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/login", authHandler.Login)

		// Execute
		req := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for invalid JSON body", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/login", authHandler.Login)

		// Execute with invalid JSON
		req := testutil.NewRequest(http.MethodPost, "/auth/login", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Body = nil
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert - either 400 for invalid body or for missing OSP
		assert.True(t, resp.StatusCode == http.StatusBadRequest, "expected 400 status")
	})

	t.Run("returns 401 for invalid OSP", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/login", authHandler.Login)

		// Execute with non-existent OSP
		req := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{OSP: "invalid-osp-12345"})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_credentials")
	})
}

func TestAuthHandler_Refresh(t *testing.T) {
	t.Run("returns new tokens for valid refresh token", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/login", authHandler.Login)
		app.Post("/auth/refresh", authHandler.Refresh)

		// Register and login to get refresh token
		registerReq := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		registerResp, _ := app.Test(registerReq)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)

		loginReq := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{OSP: registerResult.OSP})
		loginResp, _ := app.Test(loginReq)
		var loginResult dto.LoginResponse
		testutil.ParseJSONResponse(t, loginResp, &loginResult)

		// Execute refresh
		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: loginResult.RefreshToken})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.LoginResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result.AccessToken, "AccessToken should not be empty")
		assert.NotEmpty(t, result.RefreshToken, "RefreshToken should not be empty")
		assert.NotEqual(t, loginResult.RefreshToken, result.RefreshToken, "RefreshToken should be rotated")
	})

	t.Run("returns 400 for missing refresh_token", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/refresh", authHandler.Refresh)

		// Execute
		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 401 for invalid refresh token", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/refresh", authHandler.Refresh)

		// Execute
		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: "invalid-token"})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_token")
	})
}

func TestAuthHandler_Me(t *testing.T) {
	t.Run("returns account info for authenticated user", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		// Create account
		account := factory.NewAccountBuilder().
			WithPlan(domain.PlanPremium).
			Build()
		err := accountRepo.Create(context.Background(), account)
		require.NoError(t, err)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		// Execute
		req := testutil.NewGetRequest("/auth/me")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.AccountResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, account.ID, result.ID)
		assert.Equal(t, "premium", result.Plan)
		assert.Equal(t, 100, result.Limits.MaxTriggers, "plan limits are reported with plans enabled")
		assert.Equal(t, "1 year", result.Limits.Retention)
		assert.False(t, result.Limits.IsUnlimited)
	})

	t.Run("reports unlimited limits when plans are disabled", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo).WithPlansDisabled()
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
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/me", authHandler.Me)

		// Execute
		req := testutil.NewGetRequest("/auth/me")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAuthHandler_Logout(t *testing.T) {
	t.Run("invalidates refresh token", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/register", authHandler.Register)
		app.Post("/auth/login", authHandler.Login)
		app.Post("/auth/logout", authHandler.Logout)

		// Register and login to get refresh token
		registerReq := testutil.NewRequest(http.MethodPost, "/auth/register", nil)
		registerResp, _ := app.Test(registerReq)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)

		loginReq := testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{OSP: registerResult.OSP})
		loginResp, _ := app.Test(loginReq)
		var loginResult dto.LoginResponse
		testutil.ParseJSONResponse(t, loginResp, &loginResult)

		// Execute logout
		req := testutil.NewPostRequest(t, "/auth/logout", dto.LogoutRequest{RefreshToken: loginResult.RefreshToken})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)
		testutil.AssertSuccessResponse(t, resp)
	})

	t.Run("returns 400 for missing refresh_token", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		app := fiber.New()
		app.Post("/auth/logout", authHandler.Logout)

		// Execute
		req := testutil.NewPostRequest(t, "/auth/logout", dto.LogoutRequest{})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestAuthHandler_LogoutAll(t *testing.T) {
	t.Run("invalidates all refresh tokens for account", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		// Create account
		account := factory.ValidAccount()
		err := accountRepo.Create(context.Background(), account)
		require.NoError(t, err)

		// Add some refresh tokens
		token1 := factory.ValidRefreshToken(account.ID)
		token2 := factory.ValidRefreshToken(account.ID)
		_ = refreshTokenRepo.Create(context.Background(), token1)
		_ = refreshTokenRepo.Create(context.Background(), token2)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/logout-all", authHandler.LogoutAll)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/logout-all", nil)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)
		testutil.AssertSuccessResponse(t, resp)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/logout-all", authHandler.LogoutAll)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/logout-all", nil)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAuthHandler_Rotate(t *testing.T) {
	t.Run("generates new OSP and returns it", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		// Create account
		account := factory.NewAccountBuilder().
			WithPassphraseHash("old-hash").
			WithBlindIndex("old-blind-index").
			Build()
		err := accountRepo.Create(context.Background(), account)
		require.NoError(t, err)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/rotate", authHandler.Rotate)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/rotate", nil)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result map[string]interface{}
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result["osp"], "New OSP should be returned")
		assert.NotEmpty(t, result["message"], "Message should be returned")
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		// Setup
		accountRepo := mock.NewMockAccountRepository()
		refreshTokenRepo := mock.NewMockRefreshTokenRepository()
		authHandler := setupAuthHandler(accountRepo, refreshTokenRepo)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodPost, "/auth/rotate", authHandler.Rotate)

		// Execute
		req := testutil.NewRequest(http.MethodPost, "/auth/rotate", nil)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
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
		app.Post("/auth/login", authHandler.Login)
		app.Post("/auth/refresh", authHandler.Refresh)

		registerResp, err := app.Test(testutil.NewRequest(http.MethodPost, "/auth/register", nil))
		require.NoError(t, err)
		var registerResult dto.RegisterResponse
		testutil.ParseJSONResponse(t, registerResp, &registerResult)
		loginResp, err := app.Test(testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{OSP: registerResult.OSP}))
		require.NoError(t, err)
		var loginResult dto.LoginResponse
		testutil.ParseJSONResponse(t, loginResp, &loginResult)

		// First refresh rotates and sets the child cookie.
		first, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: loginResult.RefreshToken}))
		require.NoError(t, err)
		testutil.AssertStatus(t, http.StatusOK, first)
		assert.NotEmpty(t, first.Header.Get("Set-Cookie"))

		// Replay of the old token 2s after rotation.
		old, err := refreshTokenRepo.GetByHash(context.Background(), service.HashSHA256(loginResult.RefreshToken))
		require.NoError(t, err)
		rotatedAt := time.Now().Add(-2 * time.Second)
		refreshTokenRepo.Mutate(old.ID, func(t *domain.RefreshToken) { t.RotatedAt = &rotatedAt })

		resp, err := app.Test(testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{RefreshToken: loginResult.RefreshToken}))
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
