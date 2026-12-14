package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	redisadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// revocationStack wires the real auth middleware, session service and Redis
// denylist (in-memory) around the auth and session handlers, so an access token
// issued by a real login is presented before and after each revocation.
type revocationStack struct {
	app         *testutil.TestApp
	authService *service.AuthService
	sessionRepo *mock.MockSessionRepository
}

func newRevocationStack(t *testing.T) *revocationStack {
	t.Helper()

	cfg := testAuthConfig()
	accountRepo := mock.NewMockAccountRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo := mock.NewMockSessionRepository().WithRefreshTokens(refreshTokenRepo)
	jwtService := service.NewJWTService(cfg)

	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := redisadapter.NewCache(client)

	sessionService := service.NewSessionService(sessionRepo).WithSessionDenylist(cache, jwtService.GetExpiry())
	authService := service.NewAuthService(accountRepo, refreshTokenRepo, jwtService, cfg).WithSessionService(sessionService)
	authHandler := handler.NewAuthHandler(authService)
	sessionHandler := handler.NewSessionHandler(sessionService).
		WithCookieConfig(config.CookieConfig{Name: testRefreshCookieName})

	hash, err := service.HashArgon2(testPassword, cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().WithUsername(testUsername).WithEmail(testEmail).WithPasswordHash(hash).Build()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	auth := middleware.NewAuthMiddleware(jwtService, mock.NewMockAPIKeyRepository(), accountRepo).WithSessionDenylist(cache)
	app := testutil.NewTestApp()
	app.RegisterRoute(http.MethodGet, "/auth/me", auth.Required(), authHandler.Me)
	app.RegisterRoute(http.MethodPost, "/auth/password", auth.RequireJWTOnly(), authHandler.ChangePassword)
	app.RegisterRoute(http.MethodPost, "/auth/logout-all", auth.RequireJWTOnly(), authHandler.LogoutAll)
	app.RegisterRoute(http.MethodDelete, "/auth/sessions/:id", auth.RequireJWTOnly(), sessionHandler.Revoke)

	return &revocationStack{app: app, authService: authService, sessionRepo: sessionRepo}
}

// login opens a new session and returns its access token.
func (s *revocationStack) login(t *testing.T) string {
	t.Helper()
	result, err := s.authService.Login(context.Background(), testUsername, testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	return result.AccessToken
}

func (s *revocationStack) do(t *testing.T, req *http.Request, token string) int {
	t.Helper()
	req.Header.Set("Authorization", "Bearer "+token)
	resp := s.app.PerformRequestNoError(req)
	defer resp.Body.Close()
	return resp.StatusCode
}

func (s *revocationStack) me(t *testing.T, token string) int {
	t.Helper()
	return s.do(t, testutil.NewGetRequest("/auth/me"), token)
}

func TestSessionRevocation_AccessTokenRejectedAfterRevocation(t *testing.T) {
	t.Run("password change", func(t *testing.T) {
		stack := newRevocationStack(t)
		token := stack.login(t)
		require.Equal(t, http.StatusOK, stack.me(t, token))

		code := stack.do(t, testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: testPassword,
			NewPassword:     "new-correct-horse-battery-staple",
		}), token)
		require.Equal(t, http.StatusOK, code)

		require.Equal(t, http.StatusUnauthorized, stack.me(t, token), "token issued before the change")
	})

	t.Run("logout all", func(t *testing.T) {
		stack := newRevocationStack(t)
		first, second := stack.login(t), stack.login(t)
		require.Equal(t, http.StatusOK, stack.me(t, first))

		require.Equal(t, http.StatusOK, stack.do(t, testutil.NewRequest(http.MethodPost, "/auth/logout-all", nil), first))

		require.Equal(t, http.StatusUnauthorized, stack.me(t, first))
		require.Equal(t, http.StatusUnauthorized, stack.me(t, second))
	})

	t.Run("single session revoke only ends that session", func(t *testing.T) {
		stack := newRevocationStack(t)
		keep, revoked := stack.login(t), stack.login(t)
		claims, err := service.NewJWTService(testAuthConfig()).Validate(revoked)
		require.NoError(t, err)

		session, err := stack.sessionRepo.GetByFamilyID(context.Background(), claims.SID)
		require.NoError(t, err)
		require.NotNil(t, session, "the revoked token's session is tracked")
		target := session.ID

		code := stack.do(t, testutil.NewDeleteRequest("/auth/sessions/"+target.String()), keep)
		require.Equal(t, http.StatusNoContent, code)

		require.Equal(t, http.StatusUnauthorized, stack.me(t, revoked))
		require.Equal(t, http.StatusOK, stack.me(t, keep))
	})
}
