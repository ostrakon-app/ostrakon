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

const testDeleteAccountOSP = "test-delete-account-osp"

// deleteAccountFixture holds an auth handler with one account whose OSP is
// known, so the confirmation path can be exercised end to end.
type deleteAccountFixture struct {
	handler     *handler.AuthHandler
	accountRepo *mock.MockAccountRepository
	account     *domain.Account
	osp         string
}

func newDeleteAccountFixture(t *testing.T) *deleteAccountFixture {
	t.Helper()

	cfg := testAuthConfig()
	accountRepo := mock.NewMockAccountRepository()
	jwtService := service.NewJWTService(cfg)
	authService := service.NewAuthService(accountRepo, mock.NewMockRefreshTokenRepository(), jwtService, cfg)

	hash, err := service.HashArgon2(testDeleteAccountOSP, cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().WithPassphraseHash(hash).Build()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	return &deleteAccountFixture{
		handler:     handler.NewAuthHandler(authService),
		accountRepo: accountRepo,
		account:     account,
		osp:         testDeleteAccountOSP,
	}
}

// newDeleteAccountRequest builds a DELETE request carrying the OSP confirmation.
func newDeleteAccountRequest(t *testing.T, path string, body interface{}) *http.Request {
	t.Helper()
	return testutil.NewRequest(http.MethodDelete, path, testutil.JSONBody(t, body))
}

func TestAuthHandler_DeleteAccount(t *testing.T) {
	t.Run("accepts the deletion with a valid OSP", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{OSP: f.osp}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusAccepted, resp)
		testutil.AssertSuccessResponse(t, resp)

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored, "the purge is asynchronous: the row survives the request")
		assert.True(t, stored.IsPendingDeletion(), "account should be marked as being deleted")
	})

	t.Run("returns 400 when the OSP is missing", func(t *testing.T) {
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
		assert.NotNil(t, stored, "a missing OSP must not delete anything")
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

	t.Run("returns 403 for a wrong OSP and keeps the account", func(t *testing.T) {
		f := newDeleteAccountFixture(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{OSP: "wrong-osp-value"}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_osp")

		stored, err := f.accountRepo.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored, "a wrong OSP must not delete anything")
	})

	t.Run("returns 409 when the account owns a shared tenant", func(t *testing.T) {
		f := newDeleteAccountFixture(t)
		f.accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(f.account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/auth/account", f.handler.DeleteAccount)

		resp := testApp.PerformRequestNoError(
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{OSP: f.osp}))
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
			newDeleteAccountRequest(t, "/auth/account", dto.DeleteAccountRequest{OSP: f.osp}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

// accountRouterFixture wires the real router so the JWT-only guard on the
// account deletion route is exercised end to end.
type accountRouterFixture struct {
	router      *api.Router
	accountRepo *mock.MockAccountRepository
	account     *domain.Account
	osp         string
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

	hash, err := service.HashArgon2(testDeleteAccountOSP, cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().WithPassphraseHash(hash).Build()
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
		osp:         testDeleteAccountOSP,
		rawKey:      rawKey,
		jwtToken:    token,
	}
}

func TestAccountRoute_JWTOnly(t *testing.T) {
	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{OSP: f.osp})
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

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{OSP: f.osp})

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newAccountRouterFixture(t)
		defer f.router.Stop()

		req := newDeleteAccountRequest(t, "/api/v1/auth/account", dto.DeleteAccountRequest{OSP: f.osp})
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
