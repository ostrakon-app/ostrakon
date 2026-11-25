package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// TestTriggerRoutes_CreateScope wires the trigger routes with the same
// middleware as router.go and checks what a key holding only the create scope
// can and cannot do.
func TestTriggerRoutes_CreateScope(t *testing.T) {
	setup := func(t *testing.T, scopes []string, jwt bool) *testutil.TestApp {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, mock.NewMockEventRepository())

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		ta := testutil.NewTestApp()
		if jwt {
			ta.SetJWTAuth(account.ID)
		} else {
			ta.SetAPIKeyAuth(account.ID, scopes)
		}
		ok := func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) }
		ta.RegisterRoute(http.MethodGet, "/triggers", ta.MockAuthRequired(), middleware.RequireScope(domain.ScopeTriggerReadAll()), triggerHandler.List)
		ta.RegisterRoute(http.MethodPost, "/triggers", ta.MockAuthRequired(), middleware.RequireTriggerCreate(), triggerHandler.Create)
		ta.RegisterRoute(http.MethodPatch, "/triggers/:id", ta.MockAuthRequired(), middleware.RequireScopeForTrigger("manage"), ok)
		ta.RegisterRoute(http.MethodDelete, "/triggers/:id", ta.MockAuthRequired(), middleware.RequireScopeForTrigger("manage"), ok)
		ta.RegisterRoute(http.MethodPost, "/triggers/:id/events", ta.MockAuthRequired(), middleware.RequireScopeForTrigger("hit"), ok)
		return ta
	}

	create := func(ta *testutil.TestApp, t *testing.T) *http.Response {
		return ta.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{Name: "plugin-trigger"}))
	}

	t.Run("create scope alone creates a trigger", func(t *testing.T) {
		resp := create(setup(t, []string{"trigger:create:*"}, false), t)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)
	})

	t.Run("manage scope still creates a trigger", func(t *testing.T) {
		resp := create(setup(t, []string{"trigger:manage:*"}, false), t)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)
	})

	t.Run("JWT still creates a trigger", func(t *testing.T) {
		resp := create(setup(t, nil, true), t)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)
	})

	t.Run("read and hit scopes cannot create", func(t *testing.T) {
		resp := create(setup(t, []string{"trigger:read:*", "trigger:hit:*"}, false), t)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)

		var errResp testutil.ErrorResponse
		testutil.ParseJSONResponse(t, resp, &errResp)
		require.Contains(t, errResp.Message, "trigger:create:*")
		require.Contains(t, errResp.Message, "trigger:manage:*")
	})

	t.Run("create scope alone grants nothing else", func(t *testing.T) {
		ta := setup(t, []string{"trigger:create:*"}, false)
		id := uuid.NewString()

		for _, tc := range []struct {
			name string
			req  *http.Request
		}{
			{"list", testutil.NewGetRequest("/triggers")},
			{"update", testutil.NewPatchRequest(t, "/triggers/"+id, map[string]string{"name": "x"})},
			{"delete", testutil.NewDeleteRequest("/triggers/" + id)},
			{"send event", testutil.NewPostRequest(t, "/triggers/"+id+"/events", map[string]string{})},
		} {
			t.Run(tc.name, func(t *testing.T) {
				resp := ta.PerformRequestNoError(tc.req)
				defer resp.Body.Close()
				testutil.AssertStatus(t, http.StatusForbidden, resp)
			})
		}
	})
}
