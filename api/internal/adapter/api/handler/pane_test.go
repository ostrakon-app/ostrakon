package handler_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/hoka/becounted/internal/adapter/api"
	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/handler"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
	"github.com/hoka/becounted/internal/testing/testutil"
)

func testPaneConfig() domain.PaneConfig {
	return domain.PaneConfig{
		Viz:       domain.PaneVizHeatmap,
		Dimension: "metadata.hour",
		Range:     domain.PaneRange24h,
		Interval:  domain.PaneInterval1h,
	}
}

func setupPaneHandler() (*handler.PaneHandler, *mock.MockPaneRepository, *mock.MockTriggerRepository, *mock.MockGroupRepository) {
	paneRepo := mock.NewMockPaneRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	accessRepo := mock.NewMockTriggerAccessRepository()
	groupRepo := mock.NewMockGroupRepository()
	authz := service.NewAuthorizationService(triggerRepo, accessRepo)
	paneService := service.NewPaneService(paneRepo, authz, groupRepo)
	return handler.NewPaneHandler(paneService), paneRepo, triggerRepo, groupRepo
}

func seedPaneTrigger(t *testing.T, triggerRepo *mock.MockTriggerRepository, accountID uuid.UUID) *domain.Trigger {
	t.Helper()
	trigger := factory.ValidTrigger(accountID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))
	return trigger
}

func TestPaneHandler_Create(t *testing.T) {
	t.Run("creates a pane on an owned trigger", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   trigger.ID,
			Name:      "Hourly activity",
			Config:    testPaneConfig(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "Hourly activity", result.Name)
		assert.Equal(t, trigger.ID, result.ScopeID)
	})

	t.Run("returns 400 for an unknown scope type", func(t *testing.T) {
		paneHandler, _, _, _ := setupPaneHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "dashboard",
			ScopeID:   uuid.New(),
			Name:      "Hourly",
			Config:    testPaneConfig(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for an invalid viz", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		config := testPaneConfig()
		config.Viz = domain.PaneViz("scatter")

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   trigger.ID,
			Name:      "Hourly",
			Config:    config,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for an oversized config", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		config := testPaneConfig()
		config.Filters = map[string]any{"big": strings.Repeat("x", domain.PaneMaxConfigBytes)}

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   trigger.ID,
			Name:      "Hourly",
			Config:    config,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 when config is not a JSON object", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		body := `{"scope_type":"trigger","scope_id":"` + trigger.ID.String() + `","name":"Hourly","config":[]}`
		req := testutil.NewRequest(http.MethodPost, "/panes", strings.NewReader(body))
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 when filters is not an object", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		body := `{"scope_type":"trigger","scope_id":"` + trigger.ID.String() + `","name":"Hourly",` +
			`"config":{"viz":"heatmap","dimension":"metadata.hour","range":"24h","interval":"1h","filters":"nope"}}`
		req := testutil.NewRequest(http.MethodPost, "/panes", strings.NewReader(body))
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for a name longer than the limit", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   trigger.ID,
			Name:      strings.Repeat("a", domain.PaneMaxNameLen+1),
			Config:    testPaneConfig(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 403 for a foreign trigger", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, owner.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(intruder.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   trigger.ID,
			Name:      "Hourly",
			Config:    testPaneConfig(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		paneHandler, _, _, _ := setupPaneHandler()

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes", paneHandler.Create)

		req := testutil.NewPostRequest(t, "/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   uuid.New(),
			Name:      "Hourly",
			Config:    testPaneConfig(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestPaneHandler_ListByTrigger(t *testing.T) {
	t.Run("returns the account's panes", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, trigger.ID, "Mine", testPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/panes", paneHandler.ListByTrigger)

		req := testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/panes")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 1)
		assert.Equal(t, pane.ID, result[0].ID)
	})

	t.Run("returns 400 for an invalid trigger ID", func(t *testing.T) {
		paneHandler, _, _, _ := setupPaneHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/panes", paneHandler.ListByTrigger)

		req := testutil.NewGetRequest("/triggers/not-a-uuid/panes")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 403 for a foreign trigger", func(t *testing.T) {
		paneHandler, _, triggerRepo, _ := setupPaneHandler()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, owner.ID)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(intruder.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/panes", paneHandler.ListByTrigger)

		req := testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/panes")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})
}

func TestPaneHandler_ListByGroup(t *testing.T) {
	paneHandler, paneRepo, _, groupRepo := setupPaneHandler()
	account := factory.ValidAccount()
	group := domain.NewGroup(account.ID, "Group", "#a855f7", "bot")
	require.NoError(t, groupRepo.Create(context.Background(), group))
	pane := domain.NewPane(account.ID, domain.PaneScopeGroup, group.ID, "Mine", testPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pane))

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/panes", paneHandler.ListByGroup)

	req := testutil.NewGetRequest("/groups/" + group.ID.String() + "/panes")
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusOK, resp)

	var result []*dto.PaneResponse
	testutil.ParseJSONResponse(t, resp, &result)
	require.Len(t, result, 1)
	assert.Equal(t, pane.ID, result[0].ID)
}

func TestPaneHandler_ListPinned(t *testing.T) {
	paneHandler, paneRepo, _, _ := setupPaneHandler()
	account := factory.ValidAccount()
	pinned := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Pinned", testPaneConfig(), true)
	unpinned := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Unpinned", testPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pinned))
	require.NoError(t, paneRepo.Create(context.Background(), unpinned))

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/panes/pinned", paneHandler.ListPinned)

	req := testutil.NewGetRequest("/panes/pinned")
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusOK, resp)

	var result []*dto.PaneResponse
	testutil.ParseJSONResponse(t, resp, &result)
	require.Len(t, result, 1)
	assert.Equal(t, pinned.ID, result[0].ID)
}

func TestPaneHandler_Update(t *testing.T) {
	t.Run("updates a pane", func(t *testing.T) {
		paneHandler, paneRepo, _, _ := setupPaneHandler()
		account := factory.ValidAccount()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Old", testPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)

		name := "New"
		req := testutil.NewPatchRequest(t, "/panes/"+pane.ID.String(), dto.UpdatePaneRequest{Name: &name})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "New", result.Name)
	})

	t.Run("returns 404 for an unknown pane", func(t *testing.T) {
		paneHandler, _, _, _ := setupPaneHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)

		name := "New"
		req := testutil.NewPatchRequest(t, "/panes/"+uuid.New().String(), dto.UpdatePaneRequest{Name: &name})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("returns 400 when no field is provided", func(t *testing.T) {
		paneHandler, paneRepo, _, _ := setupPaneHandler()
		account := factory.ValidAccount()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Old", testPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)

		req := testutil.NewPatchRequest(t, "/panes/"+pane.ID.String(), dto.UpdatePaneRequest{})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}

func TestPaneHandler_Delete(t *testing.T) {
	paneHandler, paneRepo, _, _ := setupPaneHandler()
	account := factory.ValidAccount()
	pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", testPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pane))

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodDelete, "/panes/:id", paneHandler.Delete)

	req := testutil.NewDeleteRequest("/panes/" + pane.ID.String())
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusNoContent, resp)

	stored, err := paneRepo.Get(context.Background(), pane.ID)
	require.NoError(t, err)
	assert.Nil(t, stored)
}

func TestPaneHandler_Pin(t *testing.T) {
	t.Run("toggles when no body is provided", func(t *testing.T) {
		paneHandler, paneRepo, _, _ := setupPaneHandler()
		account := factory.ValidAccount()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", testPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes/:id/pin", paneHandler.Pin)

		req := testutil.NewRequest(http.MethodPost, "/panes/"+pane.ID.String()+"/pin", nil)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.True(t, result.Pinned)
	})

	t.Run("sets an explicit false state", func(t *testing.T) {
		paneHandler, paneRepo, _, _ := setupPaneHandler()
		account := factory.ValidAccount()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", testPaneConfig(), true)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/panes/:id/pin", paneHandler.Pin)

		req := testutil.NewPostRequest(t, "/panes/"+pane.ID.String()+"/pin", dto.PinPaneRequest{Pinned: boolPtr(false)})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.False(t, result.Pinned)
	})
}

func boolPtr(v bool) *bool {
	return &v
}

// paneRouterFixture wires the real router (auth middleware + rate limiter +
// pane handler) so route-level behavior such as JWT-only guards is exercised.
type paneRouterFixture struct {
	router   *api.Router
	account  *domain.Account
	trigger  *domain.Trigger
	pane     *domain.Pane
	rawKey   string
	jwtToken string
}

func newPaneRouterFixture(t *testing.T) *paneRouterFixture {
	t.Helper()

	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	paneRepo := mock.NewMockPaneRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	accessRepo := mock.NewMockTriggerAccessRepository()
	groupRepo := mock.NewMockGroupRepository()

	account := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))
	pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, trigger.ID, "Existing", testPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pane))

	rawKey := "sk_test_pane_jwt_only"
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

	authz := service.NewAuthorizationService(triggerRepo, accessRepo)
	paneService := service.NewPaneService(paneRepo, authz, groupRepo)
	paneHandler := handler.NewPaneHandler(paneService)

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware: authMiddleware,
		RateLimiter:    rateLimiter,
		PaneHandler:    paneHandler,
	})

	return &paneRouterFixture{
		router:   router,
		account:  account,
		trigger:  trigger,
		pane:     pane,
		rawKey:   rawKey,
		jwtToken: token,
	}
}

func TestPaneRoute_JWTOnly(t *testing.T) {
	t.Run("rejects API key authentication", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/triggers/" + f.trigger.ID.String() + "/panes")
		req.Header.Set("X-API-Key", f.rawKey)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/triggers/" + f.trigger.ID.String() + "/panes")

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT authentication", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/triggers/" + f.trigger.ID.String() + "/panes")
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})
}

func TestPaneRoute_Mutations(t *testing.T) {
	t.Run("creates a pane with JWT", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewPostRequest(t, "/api/v1/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   f.trigger.ID,
			Name:      "Router pane",
			Config:    testPaneConfig(),
		})
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)
	})

	t.Run("rejects create with an API key", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewPostRequest(t, "/api/v1/panes", dto.CreatePaneRequest{
			ScopeType: "trigger",
			ScopeID:   f.trigger.ID,
			Name:      "Router pane",
			Config:    testPaneConfig(),
		})
		req.Header.Set("X-API-Key", f.rawKey)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("patches a pane with JWT", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		name := "Renamed"
		req := testutil.NewPatchRequest(t, "/api/v1/panes/"+f.pane.ID.String(), dto.UpdatePaneRequest{Name: &name})
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "Renamed", result.Name)
	})

	t.Run("lists pinned panes with JWT", func(t *testing.T) {
		f := newPaneRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/panes/pinned")
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})
}

func TestPaneHandler_Reorder(t *testing.T) {
	newApp := func(h *handler.PaneHandler, accountID uuid.UUID) *testutil.TestApp {
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(accountID)
		testApp.RegisterProtectedRoute(http.MethodPut, "/triggers/:id/panes/order", h.ReorderByTrigger)
		testApp.RegisterProtectedRoute(http.MethodPut, "/groups/:id/panes/order", h.ReorderByGroup)
		return testApp
	}
	seed := func(t *testing.T, repo *mock.MockPaneRepository, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID, n int) []uuid.UUID {
		t.Helper()
		ids := make([]uuid.UUID, n)
		for i := range ids {
			pane := domain.NewPane(accountID, scopeType, scopeID, "pane", testPaneConfig(), true)
			require.NoError(t, repo.Create(context.Background(), pane))
			ids[i] = pane.ID
		}
		return ids
	}

	t.Run("reorders trigger panes and returns the new order", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		ids := seed(t, paneRepo, account.ID, domain.PaneScopeTrigger, trigger.ID, 3)

		req := testutil.NewPutRequest(t, "/triggers/"+trigger.ID.String()+"/panes/order",
			dto.ReorderPanesRequest{PaneIDs: []uuid.UUID{ids[2], ids[1], ids[0]}})
		resp := newApp(paneHandler, account.ID).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result []*dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 3)
		assert.Equal(t, []uuid.UUID{ids[2], ids[1], ids[0]}, []uuid.UUID{result[0].ID, result[1].ID, result[2].ID})
		assert.Equal(t, 0, result[0].Position)
	})

	t.Run("reorders group panes", func(t *testing.T) {
		paneHandler, paneRepo, _, groupRepo := setupPaneHandler()
		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(context.Background(), group))
		ids := seed(t, paneRepo, account.ID, domain.PaneScopeGroup, group.ID, 2)

		req := testutil.NewPutRequest(t, "/groups/"+group.ID.String()+"/panes/order",
			dto.ReorderPanesRequest{PaneIDs: []uuid.UUID{ids[1], ids[0]}})
		resp := newApp(paneHandler, account.ID).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result []*dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 2)
		assert.Equal(t, ids[1], result[0].ID)
	})

	t.Run("returns 400 for duplicate ids", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		ids := seed(t, paneRepo, account.ID, domain.PaneScopeTrigger, trigger.ID, 2)

		req := testutil.NewPutRequest(t, "/triggers/"+trigger.ID.String()+"/panes/order",
			dto.ReorderPanesRequest{PaneIDs: []uuid.UUID{ids[0], ids[0]}})
		resp := newApp(paneHandler, account.ID).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 404 for an unknown pane id", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		ids := seed(t, paneRepo, account.ID, domain.PaneScopeTrigger, trigger.ID, 1)

		req := testutil.NewPutRequest(t, "/triggers/"+trigger.ID.String()+"/panes/order",
			dto.ReorderPanesRequest{PaneIDs: []uuid.UUID{ids[0], uuid.New()}})
		resp := newApp(paneHandler, account.ID).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("returns 403 for a foreign trigger", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, owner.ID)
		ids := seed(t, paneRepo, owner.ID, domain.PaneScopeTrigger, trigger.ID, 1)

		req := testutil.NewPutRequest(t, "/triggers/"+trigger.ID.String()+"/panes/order",
			dto.ReorderPanesRequest{PaneIDs: ids})
		resp := newApp(paneHandler, intruder.ID).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("returns 400 for an invalid trigger ID", func(t *testing.T) {
		paneHandler, _, _, _ := setupPaneHandler()

		req := testutil.NewPutRequest(t, "/triggers/not-a-uuid/panes/order", dto.ReorderPanesRequest{})
		resp := newApp(paneHandler, uuid.New()).PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}

func TestPaneHandler_UpdateWidth(t *testing.T) {
	setup := func() (*handler.PaneHandler, *domain.Pane, *domain.Account, *testutil.TestApp) {
		paneHandler, paneRepo, _, _ := setupPaneHandler()
		account := factory.ValidAccount()
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", testPaneConfig(), true)
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)
		return paneHandler, pane, account, testApp
	}

	t.Run("sets the width", func(t *testing.T) {
		_, pane, _, testApp := setup()
		width := "full"

		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/panes/"+pane.ID.String(), dto.UpdatePaneRequest{Width: &width}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "full", result.Width)
	})

	t.Run("returns 400 for an unknown width", func(t *testing.T) {
		_, pane, _, testApp := setup()
		width := "wide"

		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/panes/"+pane.ID.String(), dto.UpdatePaneRequest{Width: &width}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}
