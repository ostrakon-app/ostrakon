package handler_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

const testRefreshCookieName = "os_refresh"

func setupSessionHandler() (*handler.SessionHandler, *mock.MockSessionRepository, *mock.MockRefreshTokenRepository) {
	sessionRepo := mock.NewMockSessionRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo.WithRefreshTokens(refreshTokenRepo)
	sessionService := service.NewSessionService(sessionRepo)
	sessionHandler := handler.NewSessionHandler(sessionService).
		WithCookieConfig(config.CookieConfig{Name: testRefreshCookieName})
	return sessionHandler, sessionRepo, refreshTokenRepo
}

func TestSessionHandler_List(t *testing.T) {
	t.Run("returns the account's active sessions and flags the current one", func(t *testing.T) {
		sessionHandler, sessionRepo, _ := setupSessionHandler()
		account := factory.ValidAccount()
		other := factory.ValidAccount()

		current := domain.NewSession(account.ID, uuid.New(), service.HashSHA256("raw-token"), domain.ClientInfo{
			IP:        "203.0.113.7",
			UserAgent: "Firefox/133.0",
		}, time.Now().Add(time.Hour))
		second := domain.NewSession(account.ID, uuid.New(), "other-hash", domain.ClientInfo{
			IP:        "198.51.100.4",
			UserAgent: "Safari/18.0",
		}, time.Now().Add(time.Hour))
		foreign := domain.NewSession(other.ID, uuid.New(), "foreign-hash", domain.ClientInfo{}, time.Now().Add(time.Hour))
		for _, session := range []*domain.Session{current, second, foreign} {
			require.NoError(t, sessionRepo.Create(context.Background(), session))
		}

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/sessions", sessionHandler.List)

		req := testutil.NewGetRequest("/auth/sessions")
		req.AddCookie(&http.Cookie{Name: testRefreshCookieName, Value: "raw-token"})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.SessionResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 2, "only the caller's sessions are listed")

		byID := map[uuid.UUID]*dto.SessionResponse{}
		for _, session := range result {
			byID[session.ID] = session
		}
		require.Contains(t, byID, current.ID)
		assert.True(t, byID[current.ID].Current)
		assert.Equal(t, "Firefox/133.0", byID[current.ID].Device)
		assert.Equal(t, "203.0.113.7", byID[current.ID].IP)
		assert.False(t, byID[second.ID].Current)
	})

	t.Run("marks no session current without a refresh cookie", func(t *testing.T) {
		sessionHandler, sessionRepo, _ := setupSessionHandler()
		account := factory.ValidAccount()
		session := domain.NewSession(account.ID, uuid.New(), "hash", domain.ClientInfo{}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(context.Background(), session))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/sessions", sessionHandler.List)

		req := testutil.NewGetRequest("/auth/sessions")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.SessionResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 1)
		assert.False(t, result[0].Current)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		sessionHandler, _, _ := setupSessionHandler()

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/sessions", sessionHandler.List)

		req := testutil.NewGetRequest("/auth/sessions")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestSessionHandler_Revoke(t *testing.T) {
	t.Run("revokes the session and its refresh token", func(t *testing.T) {
		sessionHandler, sessionRepo, refreshTokenRepo := setupSessionHandler()
		account := factory.ValidAccount()
		familyID := uuid.New()
		session := domain.NewSession(account.ID, familyID, "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(context.Background(), session))
		require.NoError(t, refreshTokenRepo.Create(context.Background(), domain.NewRefreshToken(account.ID, "hash-1", time.Now().Add(time.Hour))))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/sessions/:id", sessionHandler.Revoke)

		req := testutil.NewDeleteRequest("/auth/sessions/" + session.ID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNoContent, resp)

		stored, err := sessionRepo.GetByFamilyID(context.Background(), familyID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.NotNil(t, stored.RevokedAt)

		token, err := refreshTokenRepo.GetByHash(context.Background(), "hash-1")
		require.NoError(t, err)
		assert.Nil(t, token)
	})

	t.Run("is idempotent", func(t *testing.T) {
		sessionHandler, sessionRepo, _ := setupSessionHandler()
		account := factory.ValidAccount()
		session := domain.NewSession(account.ID, uuid.New(), "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(context.Background(), session))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/sessions/:id", sessionHandler.Revoke)

		for i := 0; i < 2; i++ {
			req := testutil.NewDeleteRequest("/auth/sessions/" + session.ID.String())
			resp := testApp.PerformRequestNoError(req)
			resp.Body.Close()

			testutil.AssertStatus(t, http.StatusNoContent, resp)
		}
	})

	t.Run("returns 404 for another account's session", func(t *testing.T) {
		sessionHandler, sessionRepo, _ := setupSessionHandler()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		session := domain.NewSession(owner.ID, uuid.New(), "hash-1", domain.ClientInfo{}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(context.Background(), session))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(intruder.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/sessions/:id", sessionHandler.Revoke)

		req := testutil.NewDeleteRequest("/auth/sessions/" + session.ID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})

	t.Run("returns 400 for an invalid session ID", func(t *testing.T) {
		sessionHandler, _, _ := setupSessionHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/sessions/:id", sessionHandler.Revoke)

		req := testutil.NewDeleteRequest("/auth/sessions/not-a-uuid")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		sessionHandler, _, _ := setupSessionHandler()

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/sessions/:id", sessionHandler.Revoke)

		req := testutil.NewDeleteRequest("/auth/sessions/" + uuid.New().String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

// sessionRouterFixture wires the real router so the JWT-only guard on the
// session routes is exercised end to end.
type sessionRouterFixture struct {
	router   *api.Router
	account  *domain.Account
	rawKey   string
	jwtToken string
}

func newSessionRouterFixture(t *testing.T) *sessionRouterFixture {
	t.Helper()

	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	sessionRepo := mock.NewMockSessionRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo.WithRefreshTokens(refreshTokenRepo)

	account := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	rawKey := "sk_test_session_jwt_only"
	apiKey := factory.NewAPIKeyBuilder().
		WithAccountID(account.ID).
		WithKeyHash(service.HashSHA256(rawKey)).
		Build()
	require.NoError(t, apiKeyRepo.Create(context.Background(), apiKey))

	jwtService := service.NewJWTService(config.AuthConfig{
		JWTSecret: "test-secret-key-for-testing-purposes-only",
		JWTExpiry: 15 * time.Minute,
	})
	token, err := jwtService.Generate(account.ID, domain.PlanFree)
	require.NoError(t, err)

	authMiddleware := middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo)
	rateLimiter := middleware.NewRateLimiter(nil)

	sessionService := service.NewSessionService(sessionRepo)
	sessionHandler := handler.NewSessionHandler(sessionService).
		WithCookieConfig(config.CookieConfig{Name: testRefreshCookieName})
	loginHistoryHandler := handler.NewLoginHistoryHandler(service.NewLoginEventService(mock.NewMockLoginEventRepository()))

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware:      authMiddleware,
		RateLimiter:         rateLimiter,
		SessionHandler:      sessionHandler,
		LoginHistoryHandler: loginHistoryHandler,
	})

	return &sessionRouterFixture{
		router:   router,
		account:  account,
		rawKey:   rawKey,
		jwtToken: token,
	}
}

func TestSessionRoute_JWTOnly(t *testing.T) {
	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newSessionRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/auth/sessions")
		req.Header.Set("X-API-Key", f.rawKey)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newSessionRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/auth/sessions")

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newSessionRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/auth/sessions")
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("guards login history with JWT only", func(t *testing.T) {
		f := newSessionRouterFixture(t)
		defer f.router.Stop()

		apiKeyReq := testutil.NewGetRequest("/api/v1/auth/login-history")
		apiKeyReq.Header.Set("X-API-Key", f.rawKey)
		apiKeyResp, err := f.router.App().Test(apiKeyReq, -1)
		require.NoError(t, err)
		defer apiKeyResp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, apiKeyResp)

		jwtReq := testutil.NewGetRequest("/api/v1/auth/login-history")
		jwtReq.Header.Set("Authorization", "Bearer "+f.jwtToken)
		jwtResp, err := f.router.App().Test(jwtReq, -1)
		require.NoError(t, err)
		defer jwtResp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, jwtResp)
	})
}
