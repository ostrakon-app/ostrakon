package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// publicRoutes lists every /public/* route of the router: list, detail, stats,
// events, metadata, geo, panes, pane data, ingest by id and by slug.
var publicRoutes = []struct {
	method, path string
}{
	{http.MethodGet, "/api/v1/public/triggers"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001"},
	{http.MethodGet, "/api/v1/public/stats"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/stats"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/events"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/metadata"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/geo"},
	{http.MethodGet, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/panes"},
	{http.MethodGet, "/api/v1/public/panes/00000000-0000-0000-0000-000000000001/data"},
	{http.MethodPost, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/events"},
	{http.MethodPost, "/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/events/batch"},
	{http.MethodGet, "/api/v1/public/trigger/some-slug"},
	{http.MethodPost, "/api/v1/public/trigger/some-slug"},
	{http.MethodPost, "/api/v1/public/trigger/some-slug/batch"},
}

func newPublicSwitchRouter(off bool) *api.Router {
	triggerService := service.NewTriggerService(mock.NewMockTriggerRepository(), mock.NewMockAccountRepository())
	publicPanes := service.NewPublicPaneService(mock.NewMockPaneRepository(), mock.NewMockTriggerRepository(),
		service.NewScopedMetadataService(nil, mock.NewMockScopedMetadataRepository()))
	return api.NewRouter(api.RouterConfig{
		TriggerHandler:    handler.NewTriggerHandler(triggerService, mock.NewMockEventRepository()),
		PublicPaneHandler: handler.NewPublicPaneHandler(publicPanes),
		PublicTriggersOff: off,
		FeaturesHandler:   handler.NewSystemFeaturesHandler("community", !off, true),
	})
}

func TestPublicRoutes_404WhenPublicTriggersDisabled(t *testing.T) {
	router := newPublicSwitchRouter(true)
	defer router.Stop()

	for _, rt := range publicRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			resp, err := router.App().Test(testutil.NewRequest(rt.method, rt.path, nil), -1)
			require.NoError(t, err)
			defer resp.Body.Close()
			testutil.AssertStatus(t, http.StatusNotFound, resp)
		})
	}
}

func TestPublicRoutes_ServedWhenPublicTriggersEnabled(t *testing.T) {
	router := newPublicSwitchRouter(false)
	defer router.Stop()

	resp, err := router.App().Test(testutil.NewGetRequest("/api/v1/public/triggers"), -1)
	require.NoError(t, err)
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)
}

// The pane routes are registered: with the switch on they reach their handler (a
// public trigger or pane that does not exist is a handler 404 with a JSON body),
// with it off the guard answers first.
func TestPublicPaneRoutes_ReachHandlerWhenPublicTriggersEnabled(t *testing.T) {
	router := newPublicSwitchRouter(false)
	defer router.Stop()

	for _, path := range []string{
		"/api/v1/public/triggers/00000000-0000-0000-0000-000000000001/panes",
		"/api/v1/public/panes/00000000-0000-0000-0000-000000000001/data",
	} {
		t.Run(path, func(t *testing.T) {
			resp, err := router.App().Test(testutil.NewGetRequest(path), -1)
			require.NoError(t, err)
			defer resp.Body.Close()
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			testutil.AssertErrorResponse(t, resp, "not_found")
		})
	}
}

func TestSystemFeaturesRoute(t *testing.T) {
	for _, tt := range []struct {
		name  string
		off   bool
		wants dto.SystemFeaturesResponse
	}{
		{"enabled", false, dto.SystemFeaturesResponse{Edition: "community", PublicTriggers: true, Signup: true}},
		{"disabled", true, dto.SystemFeaturesResponse{Edition: "community", PublicTriggers: false, Signup: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router := newPublicSwitchRouter(tt.off)
			defer router.Stop()

			// No Authorization header: the route is open.
			resp, err := router.App().Test(testutil.NewGetRequest("/api/v1/system/features"), -1)
			require.NoError(t, err)
			defer resp.Body.Close()
			testutil.AssertStatus(t, http.StatusOK, resp)

			var result dto.SystemFeaturesResponse
			testutil.ParseJSONResponse(t, resp, &result)
			assert.Equal(t, tt.wants, result)
		})
	}
}

func TestTriggerHandler_PublicTriggersDisabled(t *testing.T) {
	setup := func(t *testing.T) (*testutil.TestApp, *domain.Trigger) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithPublicTriggersDisabled()
		triggerHandler := handler.NewTriggerHandler(triggerService, mock.NewMockEventRepository())

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)
		return testApp, trigger
	}
	str := func(s string) *string { return &s }

	t.Run("create public is a 403 public_triggers_disabled", func(t *testing.T) {
		testApp, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "pub", Visibility: str("public"),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "public_triggers_disabled")
	})

	t.Run("create private still works", func(t *testing.T) {
		testApp, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "priv", Visibility: str("private"),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)
	})

	t.Run("update to public is a 403 public_triggers_disabled", func(t *testing.T) {
		testApp, trigger := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			Visibility: str("public"),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "public_triggers_disabled")
	})
}
