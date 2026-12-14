package middleware_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	redisadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

func okHandler(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusOK)
}

func TestRequireScope_ForbiddenNamesRequiredScope(t *testing.T) {
	ta := testutil.NewTestApp()
	ta.SetAPIKeyAuth(uuid.New(), []string{"group:read:*"})
	ta.RegisterRoute(
		http.MethodGet,
		"/groups",
		ta.MockAuthRequired(),
		middleware.RequireScope(domain.ScopeGroupManage()),
		okHandler,
	)

	resp := ta.PerformRequestNoError(testutil.NewGetRequest("/groups"))
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)

	var errResp testutil.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &errResp)
	require.Equal(t, "forbidden", errResp.Error)
	require.Contains(t, errResp.Message, "group:manage:*")
}

func TestRequireScopeForTrigger_ForbiddenNamesRequiredScope(t *testing.T) {
	triggerID := uuid.New()
	ta := testutil.NewTestApp()
	ta.SetAPIKeyAuth(uuid.New(), []string{"trigger:read:*"})
	ta.RegisterRoute(
		http.MethodGet,
		"/triggers/:id",
		ta.MockAuthRequired(),
		middleware.RequireScopeForTrigger("manage"),
		okHandler,
	)

	resp := ta.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + triggerID.String()))
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)

	var errResp testutil.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &errResp)
	require.Equal(t, "forbidden", errResp.Error)
	require.Contains(t, errResp.Message, "trigger:manage:"+triggerID.String())
}

// newJWTTestMiddleware builds an auth middleware with a real JWT service and
// mock repositories, so tokens can be generated and presented end to end.
func newJWTTestMiddleware() (*middleware.AuthMiddleware, *service.JWTService) {
	auth, jwtService, _, _ := newJWTTestMiddlewareWithRepos()
	return auth, jwtService
}

// newJWTTestMiddlewareWithRepos also exposes the mock repositories, for tests
// that need to seed accounts or API keys.
func newJWTTestMiddlewareWithRepos() (*middleware.AuthMiddleware, *service.JWTService, *mock.MockAccountRepository, *mock.MockAPIKeyRepository) {
	cfg := config.AuthConfig{
		JWTSecret: "test-jwt-secret-at-least-32-bytes-long",
		JWTExpiry: 15 * time.Minute,
	}
	jwtService := service.NewJWTService(cfg)
	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	auth := middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo)
	return auth, jwtService, accountRepo, apiKeyRepo
}

// newRedisTestCache wires the real cache adapter to an in-memory Redis.
func newRedisTestCache(t *testing.T) *redisadapter.Cache {
	t.Helper()

	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return redisadapter.NewCache(client)
}

func bearerRequest(t *testing.T, path, token string) *http.Request {
	t.Helper()
	req := testutil.NewGetRequest(path)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

// TestAuthMiddleware_Required_AccountDenylist covers JWT revocation: a deleted
// account's token stays cryptographically valid until it expires, so the
// denylist is the only thing that rejects it.
func TestAuthMiddleware_Required_AccountDenylist(t *testing.T) {
	t.Run("rejects the token of a denied account", func(t *testing.T) {
		auth, jwtService := newJWTTestMiddleware()
		accountID := uuid.New()
		token, err := jwtService.Generate(accountID, domain.PlanFree)
		require.NoError(t, err)

		denylist := mock.NewMockCredentialCache()
		require.NoError(t, denylist.DenyAccount(context.Background(), accountID, time.Minute))
		auth.WithAccountDenylist(denylist)

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
		var errResp testutil.ErrorResponse
		testutil.ParseJSONResponse(t, resp, &errResp)
		require.Equal(t, "account deleted", errResp.Message)
	})

	t.Run("accepts the token of an active account", func(t *testing.T) {
		auth, jwtService := newJWTTestMiddleware()
		token, err := jwtService.Generate(uuid.New(), domain.PlanFree)
		require.NoError(t, err)

		auth.WithAccountDenylist(mock.NewMockCredentialCache())

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("falls back to the account table when the denylist is unavailable", func(t *testing.T) {
		auth, jwtService, accountRepo, _ := newJWTTestMiddlewareWithRepos()
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		token, err := jwtService.Generate(account.ID, domain.PlanFree)
		require.NoError(t, err)

		denylist := mock.NewMockCredentialCache()
		denylist.IsAccountDeniedErr = context.DeadlineExceeded
		auth.WithAccountDenylist(denylist)

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("rejects a deleted account when the denylist is unavailable", func(t *testing.T) {
		auth, jwtService, _, _ := newJWTTestMiddlewareWithRepos()
		// The account row is gone: the denylist is down, so the table is the
		// only source of truth and it says the account was deleted.
		token, err := jwtService.Generate(uuid.New(), domain.PlanFree)
		require.NoError(t, err)

		denylist := mock.NewMockCredentialCache()
		denylist.IsAccountDeniedErr = context.DeadlineExceeded
		auth.WithAccountDenylist(denylist)

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("returns 500 when neither the denylist nor the account table answers", func(t *testing.T) {
		auth, jwtService, accountRepo, _ := newJWTTestMiddlewareWithRepos()
		accountRepo.GetByIDErr = context.DeadlineExceeded

		token, err := jwtService.Generate(uuid.New(), domain.PlanFree)
		require.NoError(t, err)

		denylist := mock.NewMockCredentialCache()
		denylist.IsAccountDeniedErr = context.DeadlineExceeded
		auth.WithAccountDenylist(denylist)

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusInternalServerError, resp)
	})
}

// TestAuthMiddleware_Required_APIKeyDenylist covers API-key revocation: a cache
// hit outlives the deletion that purged the cache, and a lookup that raced the
// purge must not re-cache a denied account.
func TestAuthMiddleware_Required_APIKeyDenylist(t *testing.T) {
	const rawKey = "sk_test_api_key"

	t.Run("rejects a cached key of a denied account", func(t *testing.T) {
		auth, _, _, _ := newJWTTestMiddlewareWithRepos()
		cache := newRedisTestCache(t)
		auth.WithCache(cache).WithAccountDenylist(cache)

		accountID := uuid.New()
		hash := service.HashSHA256(rawKey)
		require.NoError(t, cache.SetAPIKey(context.Background(), hash, &redisadapter.CachedAPIKey{
			ID: "key-id", AccountID: accountID, Plan: domain.PlanFree,
		}))
		require.NoError(t, cache.DenyAccount(context.Background(), accountID, time.Minute))

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		req := testutil.NewGetRequest("/me")
		req.Header.Set("X-API-Key", rawKey)
		resp := ta.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("does not re-cache the key of a denied account", func(t *testing.T) {
		auth, _, accountRepo, apiKeyRepo := newJWTTestMiddlewareWithRepos()
		cache := newRedisTestCache(t)
		auth.WithCache(cache).WithAccountDenylist(cache)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		hash := service.HashSHA256(rawKey)
		require.NoError(t, apiKeyRepo.Create(context.Background(),
			domain.NewAPIKey(account.ID, "test", nil, "key-id", hash)))
		// The deletion raced this lookup: the account row is still readable but
		// the account is already denied.
		require.NoError(t, cache.DenyAccount(context.Background(), account.ID, time.Minute))

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		req := testutil.NewGetRequest("/me")
		req.Header.Set("X-API-Key", rawKey)
		resp := ta.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)

		// The cache write is asynchronous: poll so a regression is caught.
		for i := 0; i < 10; i++ {
			cached, err := cache.GetAPIKey(context.Background(), hash)
			require.NoError(t, err)
			require.Nil(t, cached, "a denied account's key must not be re-cached")
			time.Sleep(10 * time.Millisecond)
		}
	})

	t.Run("accepts and caches the key of an active account", func(t *testing.T) {
		auth, _, accountRepo, apiKeyRepo := newJWTTestMiddlewareWithRepos()
		cache := newRedisTestCache(t)
		auth.WithCache(cache).WithAccountDenylist(cache)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		hash := service.HashSHA256(rawKey)
		require.NoError(t, apiKeyRepo.Create(context.Background(),
			domain.NewAPIKey(account.ID, "test", nil, "key-id", hash)))

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		req := testutil.NewGetRequest("/me")
		req.Header.Set("X-API-Key", rawKey)
		resp := ta.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		require.Eventually(t, func() bool {
			cached, err := cache.GetAPIKey(context.Background(), hash)
			return err == nil && cached != nil
		}, time.Second, 10*time.Millisecond, "an active account's key must be cached")
	})
}

func TestRequireScopeForTenant_ForbiddenNamesRequiredScope(t *testing.T) {
	tenantID := uuid.New()
	ta := testutil.NewTestApp()
	ta.SetAPIKeyAuth(uuid.New(), []string{"tenant:read:*"})
	ta.RegisterRoute(
		http.MethodPatch,
		"/tenants/:id",
		ta.MockAuthRequired(),
		middleware.RequireScopeForTenant("write"),
		okHandler,
	)

	resp := ta.PerformRequestNoError(testutil.NewPatchRequest(t, "/tenants/"+tenantID.String(), map[string]string{}))
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)

	var errResp testutil.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &errResp)
	require.Equal(t, "forbidden", errResp.Error)
	require.Contains(t, errResp.Message, "tenant:write:"+tenantID.String())
}

// TestAuthMiddleware_Required_PendingDeletion covers the window between the
// deletion request and the purge: the account row still exists, but nothing
// may authenticate as it.
func TestAuthMiddleware_Required_PendingDeletion(t *testing.T) {
	t.Run("rejects a JWT when the denylist is unavailable", func(t *testing.T) {
		auth, jwtService, accountRepo, _ := newJWTTestMiddlewareWithRepos()
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		require.NoError(t, accountRepo.RequestDeletion(context.Background(), account.ID))

		token, err := jwtService.Generate(account.ID, domain.PlanFree)
		require.NoError(t, err)

		denylist := mock.NewMockCredentialCache()
		denylist.IsAccountDeniedErr = context.DeadlineExceeded
		auth.WithAccountDenylist(denylist)

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("rejects an API key read from the database", func(t *testing.T) {
		auth, _, accountRepo, apiKeyRepo := newJWTTestMiddlewareWithRepos()
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		rawKey := "sk_test_pending_deletion"
		require.NoError(t, apiKeyRepo.Create(context.Background(), factory.NewAPIKeyBuilder().
			WithAccountID(account.ID).
			WithKeyHash(service.HashSHA256(rawKey)).
			Build()))
		require.NoError(t, accountRepo.RequestDeletion(context.Background(), account.ID))

		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)

		req := testutil.NewGetRequest("/me")
		req.Header.Set("X-API-Key", rawKey)
		resp := ta.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

// TestScopeMiddlewares_ErrorsCarryMessage guards the standard error format:
// every 400 and 401 from the scope middlewares has a code and a message, so
// clients such as bctl never print an empty error.
func TestScopeMiddlewares_ErrorsCarryMessage(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		pattern   string
		mw        fiber.Handler
		unauth    bool
		wantCode  int
		wantError string
	}{
		{"tenant invalid id", "/tenants/not-a-uuid", "/tenants/:id", middleware.RequireScopeForTenant("read"), false, http.StatusBadRequest, "invalid tenant_id format"},
		{"trigger invalid id", "/triggers/not-a-uuid", "/triggers/:id", middleware.RequireScopeForTrigger("read"), false, http.StatusBadRequest, "invalid trigger_id format"},
		{"trigger event invalid id", "/events?id=not-a-uuid", "/events", middleware.RequireScopeForTriggersEvent("read"), false, http.StatusBadRequest, "invalid trigger_id format"},
		{"trigger event missing id", "/events", "/events", middleware.RequireScopeForTriggersEvent("read"), false, http.StatusBadRequest, "trigger_id required"},
		{"scope unauthenticated", "/x", "/x", middleware.RequireScope("group:manage:*"), true, http.StatusUnauthorized, "unauthorized"},
		{"tenant unauthenticated", "/tenants/" + uuid.NewString(), "/tenants/:id", middleware.RequireScopeForTenant("read"), true, http.StatusUnauthorized, "unauthorized"},
		{"trigger unauthenticated", "/triggers/" + uuid.NewString(), "/triggers/:id", middleware.RequireScopeForTrigger("read"), true, http.StatusUnauthorized, "unauthorized"},
		{"trigger event unauthenticated", "/events?id=" + uuid.NewString(), "/events", middleware.RequireScopeForTriggersEvent("read"), true, http.StatusUnauthorized, "unauthorized"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ta.SetAPIKeyAuth(uuid.New(), []string{"*"})
			if tc.unauth {
				ta.RegisterRoute(http.MethodGet, tc.pattern, tc.mw, okHandler)
			} else {
				ta.RegisterRoute(http.MethodGet, tc.pattern, ta.MockAuthRequired(), tc.mw, okHandler)
			}

			resp := ta.PerformRequestNoError(testutil.NewGetRequest(tc.path))
			defer resp.Body.Close()

			testutil.AssertStatus(t, tc.wantCode, resp)
			var errResp testutil.ErrorResponse
			testutil.ParseJSONResponse(t, resp, &errResp)
			require.Equal(t, tc.wantError, errResp.Error)
			require.NotEmpty(t, errResp.Message)
		})
	}
}

func TestAuthMiddleware_Required_SessionID(t *testing.T) {
	// authenticate issues a token for a stored account through issue and returns
	// the AuthContext the middleware built from it.
	authenticate := func(t *testing.T, issue func(*service.JWTService, uuid.UUID) (string, error)) *domain.AuthContext {
		t.Helper()
		auth, jwtService, accountRepo, _ := newJWTTestMiddlewareWithRepos()
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		token, err := issue(jwtService, account.ID)
		require.NoError(t, err)

		var got *domain.AuthContext
		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), func(c *fiber.Ctx) error {
			got = middleware.GetAuthContext(c)
			return c.SendStatus(fiber.StatusOK)
		})
		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
		require.NotNil(t, got)
		return got
	}

	t.Run("exposes the sid claim", func(t *testing.T) {
		sid := uuid.New()
		got := authenticate(t, func(s *service.JWTService, id uuid.UUID) (string, error) {
			return s.GenerateForSession(id, domain.PlanFree, sid)
		})
		require.Equal(t, sid, got.SessionID)
	})

	t.Run("a token without sid still authenticates", func(t *testing.T) {
		got := authenticate(t, func(s *service.JWTService, id uuid.UUID) (string, error) {
			return s.Generate(id, domain.PlanFree)
		})
		require.Equal(t, uuid.Nil, got.SessionID)
	})
}

// TestAuthMiddleware_Required_SessionDenylist covers the revocation of the access
// tokens of a revoked session: the sid claim is checked against the denylist.
func TestAuthMiddleware_Required_SessionDenylist(t *testing.T) {
	status := func(t *testing.T, auth *middleware.AuthMiddleware, token string) (int, dto.ErrorResponse) {
		t.Helper()
		ta := testutil.NewTestApp()
		ta.RegisterRoute(http.MethodGet, "/me", auth.Required(), okHandler)
		resp := ta.PerformRequestNoError(bearerRequest(t, "/me", token))
		defer resp.Body.Close()
		var errResp dto.ErrorResponse
		if resp.StatusCode != http.StatusOK {
			testutil.ParseJSONResponse(t, resp, &errResp)
		}
		return resp.StatusCode, errResp
	}
	seed := func(t *testing.T) (*middleware.AuthMiddleware, *service.JWTService, *domain.Account) {
		t.Helper()
		auth, jwtService, accountRepo, _ := newJWTTestMiddlewareWithRepos()
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		return auth, jwtService, account
	}

	t.Run("rejects a token whose session is denied, with the invalid token shape", func(t *testing.T) {
		auth, jwtService, account := seed(t)
		cache := newRedisTestCache(t)
		auth.WithSessionDenylist(cache)
		sid := uuid.New()
		token, err := jwtService.GenerateForSession(account.ID, domain.PlanFree, sid)
		require.NoError(t, err)

		code, _ := status(t, auth, token)
		require.Equal(t, http.StatusOK, code, "valid before the revocation")

		require.NoError(t, cache.DenySession(context.Background(), sid, time.Minute))

		code, errResp := status(t, auth, token)
		require.Equal(t, http.StatusUnauthorized, code)
		require.Equal(t, "unauthorized", errResp.Error)
		require.Equal(t, "invalid token", errResp.Message)
	})

	t.Run("a denied session does not affect the account's other sessions", func(t *testing.T) {
		auth, jwtService, account := seed(t)
		cache := newRedisTestCache(t)
		auth.WithSessionDenylist(cache)
		require.NoError(t, cache.DenySession(context.Background(), uuid.New(), time.Minute))
		token, err := jwtService.GenerateForSession(account.ID, domain.PlanFree, uuid.New())
		require.NoError(t, err)

		code, _ := status(t, auth, token)
		require.Equal(t, http.StatusOK, code)
	})

	t.Run("a token without sid is left alone", func(t *testing.T) {
		auth, jwtService, account := seed(t)
		denylist := mock.NewMockCredentialCache()
		denylist.IsSessionDeniedErr = context.DeadlineExceeded
		auth.WithSessionDenylist(denylist)
		token, err := jwtService.Generate(account.ID, domain.PlanFree)
		require.NoError(t, err)

		code, _ := status(t, auth, token)
		require.Equal(t, http.StatusOK, code, "no sid: the denylist is not even consulted")
	})

	t.Run("fails open when the denylist is unavailable", func(t *testing.T) {
		auth, jwtService, account := seed(t)
		denylist := mock.NewMockCredentialCache()
		denylist.IsSessionDeniedErr = context.DeadlineExceeded
		auth.WithSessionDenylist(denylist)
		token, err := jwtService.GenerateForSession(account.ID, domain.PlanFree, uuid.New())
		require.NoError(t, err)

		code, _ := status(t, auth, token)
		require.Equal(t, http.StatusOK, code)
	})
}
