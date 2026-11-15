package middleware_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/mock"
	"github.com/hoka/becounted/internal/testing/testutil"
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
	cfg := config.AuthConfig{
		JWTSecret: "test-jwt-secret-at-least-32-bytes-long",
		JWTExpiry: 15 * time.Minute,
	}
	jwtService := service.NewJWTService(cfg)
	auth := middleware.NewAuthMiddleware(jwtService, mock.NewMockAPIKeyRepository(), mock.NewMockAccountRepository())
	return auth, jwtService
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

	t.Run("fails open when the denylist is unavailable", func(t *testing.T) {
		auth, jwtService := newJWTTestMiddleware()
		token, err := jwtService.Generate(uuid.New(), domain.PlanFree)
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
