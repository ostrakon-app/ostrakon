package middleware_test

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/domain"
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
