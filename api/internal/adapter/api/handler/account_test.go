package handler_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

const testDeleteAccountPassword = "test-delete-account-password"

// deleteAccountFixture holds an auth handler with one account whose password is
// known, so the confirmation path can be exercised end to end.
type deleteAccountFixture struct {
	handler     *handler.AuthHandler
	accountRepo *mock.MockAccountRepository
	account     *domain.Account
	password    string
}

func newDeleteAccountFixture(t *testing.T) *deleteAccountFixture {
	t.Helper()

	cfg := testAuthConfig()
	accountRepo := mock.NewMockAccountRepository()
	jwtService := service.NewJWTService(cfg)
	authService := service.NewAuthService(accountRepo, mock.NewMockRefreshTokenRepository(), jwtService, cfg)

	hash, err := service.HashArgon2(testDeleteAccountPassword, cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().
		WithUsername("alice").
		WithEmail("alice@example.com").
		WithPasswordHash(hash).
		Build()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	return &deleteAccountFixture{
		handler:     handler.NewAuthHandler(authService),
		accountRepo: accountRepo,
		account:     account,
		password:    testDeleteAccountPassword,
	}
}

// newDeleteAccountRequest builds a DELETE request carrying the confirmation body.
func newDeleteAccountRequest(t *testing.T, path string, body interface{}) *http.Request {
	t.Helper()
	return testutil.NewRequest(http.MethodDelete, path, testutil.JSONBody(t, body))
}

func TestAuthHandler_DeleteAccount(t *testing.T) {
	t.Run("accepts the deletion with a valid password", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{Password: f.password}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusAccepted, resp)
		testutil.AssertSuccessResponse(t, resp)

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored, "the purge is asynchronous: the row survives the request")
		assert.True(t, stored.IsPendingDeletion(), "account should be marked as being deleted")
	})

	t.Run("refuses a passwordless SSO account with confirm_username alone", func(t *testing.T) {
		f := newDeleteAccountFixture(t)
		ssoAccount := factory.NewAccountBuilder().
			WithUsername("sso-alice").
			WithEmail("sso@example.com").
			WithoutPassword().
			Build()
		require.NoError(t, f.accountRepo.Create(context.Background(), ssoAccount))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(ssoAccount.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "stepup_required")

		stored, err := f.accountRepo.GetByID(context.Background(), ssoAccount.ID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.False(t, stored.IsPendingDeletion())
	})

	t.Run("returns 400 when confirmation credentials are missing", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored, "missing credentials must not delete anything")
	})

	t.Run("returns 400 for a malformed body", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		req := testutil.NewRequest(http.MethodDelete, "/auth/account", strings.NewReader("not-json"))
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 403 for a wrong password and keeps the account", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{Password: "wrong-password-value"}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_credentials")

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored, "a wrong password must not delete anything")
	})

	t.Run("returns 409 when the account owns a shared tenant", func(t *testing.T) {
		f := newDeleteAccountFixture(t)
		f.accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{Password: f.password}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusConflict, resp)
		testutil.AssertErrorResponse(t, resp, "account_owns_shared_tenant")

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored, "a refused deletion must not delete anything")
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{Password: f.password}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

// accountRouterFixture wires the real router so the JWT-only guards on
// account deletion, password change, and logout-all are exercised end to end.
type accountRouterFixture struct {
	router      *api.Router
	accountRepo *mock.MockAccountRepository
	account     *domain.Account
	password    string
	rawKey      string
	jwtToken    string
}

func newAccountRouterFixture(t *testing.T) *accountRouterFixture {
	t.Helper()

	cfg := testAuthConfig()
	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	jwtService := service.NewJWTService(cfg)
	authService := service.NewAuthService(accountRepo, mock.NewMockRefreshTokenRepository(), jwtService, cfg)

	hash, err := service.HashArgon2(testDeleteAccountPassword, cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().
		WithUsername("alice").
		WithEmail("alice@example.com").
		WithPasswordHash(hash).
		Build()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	rawKey := "sk_test_account_delete_jwt_only"
	apiKey := factory.NewAPIKeyBuilder().
		WithAccountID(account.ID).
		WithKeyHash(service.HashSHA256(rawKey)).
		Build()
	require.NoError(t, apiKeyRepo.Create(context.Background(), apiKey))

	token, err := jwtService.Generate(account.ID, domain.PlanFree)
	require.NoError(t, err)

	authMiddleware := middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo)
	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware: authMiddleware,
		RateLimiter:    middleware.NewRateLimiter(nil),
		AuthHandler:    handler.NewAuthHandler(authService),
	})

	return &accountRouterFixture{
		router:      router,
		accountRepo: accountRepo,
		account:     account,
		password:    testDeleteAccountPassword,
		rawKey:      rawKey,
		jwtToken:    token,
	}
}

func TestAccountRoute_JWTOnly(t *testing.T) {
	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{Password: f.password})
		req.Header.Set("X-API-Key", f.rawKey)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored, "an API key must not be able to delete the account")
	})

	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{Password: f.password})

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{Password: f.password})
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusAccepted, resp)

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.True(t, stored.IsPendingDeletion(), "a JWT-authenticated caller should be able to delete the account")
	})
}

func TestPasswordRoute_JWTOnly(t *testing.T) {
	post := func(t *testing.T, f *accountRouterFixture, setAuth func(*http.Request)) *http.Response {
		t.Helper()
		req := testutil.NewPostRequest(t, "/api/v1/auth/password", dto.ChangePasswordRequest{
			CurrentPassword: f.password,
			NewPassword:     "new-valid-password-1234",
		})
		setAuth(req)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		return resp
	}

	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(r *http.Request) { r.Header.Set("X-API-Key", f.rawKey) })
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(*http.Request) {})
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+f.jwtToken) })
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var out dto.StatusResponse
		testutil.ParseJSONResponse(t, resp, &out)
		assert.Equal(t, "ok", out.Status)
	})
}

func TestLogoutAllRoute_JWTOnly(t *testing.T) {
	post := func(t *testing.T, f *accountRouterFixture, setAuth func(*http.Request)) *http.Response {
		t.Helper()
		req := testutil.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil)
		setAuth(req)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		return resp
	}

	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(r *http.Request) { r.Header.Set("X-API-Key", f.rawKey) })
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(*http.Request) {})
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		resp := post(t, f, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+f.jwtToken) })
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})
}
