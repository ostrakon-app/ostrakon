package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

func TestPaneHandler_UpdatePublic(t *testing.T) {
	boolPtr := func(b bool) *bool { return &b }
	patch := func(t *testing.T, accountID uuid.UUID, paneHandler *handler.PaneHandler, paneID uuid.UUID, body dto.UpdatePaneRequest) *http.Response {
		t.Helper()
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(accountID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)
		return testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/panes/"+paneID.String(), body))
	}

	t.Run("a manager makes a trigger pane public", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, trigger.ID, "P", testPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		resp := patch(t, account.ID, paneHandler, pane.ID, dto.UpdatePaneRequest{Public: boolPtr(true)})
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PaneResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.True(t, result.Public)
	})

	t.Run("returns 403 for an account that cannot manage the trigger", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		owner := factory.ValidAccount()
		reader := factory.ValidAccount()
		trigger := factory.PublicTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))
		pane := domain.NewPane(reader.ID, domain.PaneScopeTrigger, trigger.ID, "P", testPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		resp := patch(t, reader.ID, paneHandler, pane.ID, dto.UpdatePaneRequest{Public: boolPtr(true)})
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("returns 400 for a group pane", func(t *testing.T) {
		paneHandler, paneRepo, _, groupRepo := setupPaneHandler()
		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "G", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(context.Background(), group))
		pane := domain.NewPane(account.ID, domain.PaneScopeGroup, group.ID, "P", testPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		resp := patch(t, account.ID, paneHandler, pane.ID, dto.UpdatePaneRequest{Public: boolPtr(true)})
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 400 for a pane on a server-generated key", func(t *testing.T) {
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		account := factory.ValidAccount()
		trigger := seedPaneTrigger(t, triggerRepo, account.ID)
		config := testPaneConfig()
		config.Cross = "_user_agent"
		pane := domain.NewPane(account.ID, domain.PaneScopeTrigger, trigger.ID, "P", config)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		resp := patch(t, account.ID, paneHandler, pane.ID, dto.UpdatePaneRequest{Public: boolPtr(true)})
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

type publicPaneEnv struct {
	handler  *handler.PublicPaneHandler
	panes    *mock.MockPaneRepository
	triggers *mock.MockTriggerRepository
	meta     *mock.MockScopedMetadataRepository
	trigger  *domain.Trigger
}

func newPublicPaneEnv(t *testing.T) *publicPaneEnv {
	t.Helper()
	env := &publicPaneEnv{
		panes:    mock.NewMockPaneRepository(),
		triggers: mock.NewMockTriggerRepository(),
		meta:     mock.NewMockScopedMetadataRepository(),
	}
	env.trigger = factory.PublicTrigger(uuid.New())
	require.NoError(t, env.triggers.Create(context.Background(), env.trigger))
	env.handler = handler.NewPublicPaneHandler(service.NewPublicPaneService(
		env.panes, env.triggers, service.NewScopedMetadataService(nil, env.meta),
		service.NewAuthorizationService(env.triggers, mock.NewMockTriggerAccessRepository())))
	return env
}

func (e *publicPaneEnv) addPane(t *testing.T, triggerID uuid.UUID, name string, public bool, config domain.PaneConfig) *domain.Pane {
	t.Helper()
	pane := domain.NewPane(e.trigger.OwnerID, domain.PaneScopeTrigger, triggerID, name, config)
	pane.Public = public
	require.NoError(t, e.panes.Create(context.Background(), pane))
	return pane
}

func (e *publicPaneEnv) get(t *testing.T, path string) *http.Response {
	t.Helper()
	testApp := testutil.NewTestApp()
	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/panes", e.handler.ListByTrigger)
	testApp.RegisterPublicRoute(http.MethodGet, "/public/panes/:id/data", e.handler.GetData)
	return testApp.PerformRequestNoError(testutil.NewGetRequest(path))
}

func TestPublicPaneHandler_ListByTrigger(t *testing.T) {
	t.Run("returns the public panes without the owner", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		first := env.addPane(t, env.trigger.ID, "first", true, testPaneConfig())
		env.addPane(t, env.trigger.ID, "hidden", false, testPaneConfig())
		second := env.addPane(t, env.trigger.ID, "second", true, testPaneConfig())

		resp := env.get(t, "/public/triggers/"+env.trigger.ID.String()+"/panes")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var panes []map[string]any
		require.NoError(t, json.Unmarshal(raw, &panes))
		require.Len(t, panes, 2)
		assert.Equal(t, first.ID.String(), panes[0]["id"])
		assert.Equal(t, second.ID.String(), panes[1]["id"])
		for _, pane := range panes {
			assert.ElementsMatch(t, []string{"id", "name", "config", "position", "width"}, keysOf(pane))
		}
	})

	t.Run("returns 404 for a private trigger", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		private := factory.ValidTrigger(uuid.New())
		require.NoError(t, env.triggers.Create(context.Background(), private))
		env.addPane(t, private.ID, "p", true, testPaneConfig())

		resp := env.get(t, "/public/triggers/"+private.ID.String()+"/panes")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("returns 400 for an invalid trigger ID", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		resp := env.get(t, "/public/triggers/nope/panes")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}

func keysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestPublicPaneHandler_GetData(t *testing.T) {
	barsConfig := domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h}

	t.Run("returns the breakdown of the stored config", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		env.meta.Breakdown = port.ScopedBreakdownResult{Total: 5, Buckets: []port.BreakdownBucket{{Key: "pro", Count: 5}}}
		pane := env.addPane(t, env.trigger.ID, "plans", true, barsConfig)

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.ScopedBreakdownResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "plan", result.Dimension)
		assert.Equal(t, int64(5), result.Total)
		require.Len(t, result.Buckets, 1)
		assert.Equal(t, "pro", result.Buckets[0].Key)
		assert.Equal(t, "plan", env.meta.LastBreakdownQuery.Dimension)
	})

	t.Run("ignores a dimension or filter passed by the visitor", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		pane := env.addPane(t, env.trigger.ID, "plans", true, barsConfig)

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data?dimension=_source_ip&filter=%7B%22_source_ip%22%3A1%7D")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
		assert.Equal(t, "plan", env.meta.LastBreakdownQuery.Dimension)
		assert.Empty(t, env.meta.LastBreakdownQuery.Filter)
	})

	t.Run("returns 404 for a private pane", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		pane := env.addPane(t, env.trigger.ID, "plans", false, barsConfig)

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("returns 404 for a public pane of a private trigger", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		private := factory.ValidTrigger(uuid.New())
		require.NoError(t, env.triggers.Create(context.Background(), private))
		pane := env.addPane(t, private.ID, "plans", true, barsConfig)

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("returns 400 for a map pane", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		pane := env.addPane(t, env.trigger.ID, "map", true, domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: "@country", Interval: domain.PaneInterval1h})

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 400 for an invalid time zone", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		pane := env.addPane(t, env.trigger.ID, "plans", true, barsConfig)

		resp := env.get(t, "/public/panes/"+pane.ID.String()+"/data?tz=Mars/Base")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("returns 400 for an invalid pane ID", func(t *testing.T) {
		env := newPublicPaneEnv(t)
		resp := env.get(t, "/public/panes/nope/data")
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}

func TestPaneHandler_TakeDown(t *testing.T) {
	seed := func(t *testing.T, public bool) (*handler.PaneHandler, *mock.MockPaneRepository, uuid.UUID, *domain.Pane) {
		t.Helper()
		paneHandler, paneRepo, triggerRepo, _ := setupPaneHandler()
		manager := uuid.New()
		trigger := seedPaneTrigger(t, triggerRepo, manager)
		pane := domain.NewPane(uuid.New(), domain.PaneScopeTrigger, trigger.ID, "P", testPaneConfig())
		pane.Public = public
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		return paneHandler, paneRepo, manager, pane
	}
	patch := func(t *testing.T, paneHandler *handler.PaneHandler, account, paneID uuid.UUID, body map[string]any) *http.Response {
		t.Helper()
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/panes/:id", paneHandler.Update)
		return testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/panes/"+paneID.String(), body))
	}

	for _, tt := range []struct {
		name    string
		public  bool
		manager bool
		body    map[string]any
		want    int
	}{
		{"manager takes a public pane down", true, true, map[string]any{"public": false}, http.StatusOK},
		{"private pane", false, true, map[string]any{"public": false}, http.StatusNotFound},
		{"another field", true, true, map[string]any{"public": false, "name": "x"}, http.StatusNotFound},
		{"public true", true, true, map[string]any{"public": true}, http.StatusNotFound},
		{"no manage right", true, false, map[string]any{"public": false}, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			paneHandler, paneRepo, manager, pane := seed(t, tt.public)
			account := manager
			if !tt.manager {
				account = uuid.New()
			}

			resp := patch(t, paneHandler, account, pane.ID, tt.body)
			defer resp.Body.Close()
			testutil.AssertStatus(t, tt.want, resp)

			stored, err := paneRepo.Get(context.Background(), pane.ID)
			require.NoError(t, err)
			assert.Equal(t, tt.public && tt.want != http.StatusOK, stored.Public)
			if tt.want == http.StatusOK {
				var result dto.PaneResponse
				testutil.ParseJSONResponse(t, resp, &result)
				assert.False(t, result.Public)
			}
		})
	}
}

func TestPublicPaneHandler_OwnerWithoutRight(t *testing.T) {
	env := newPublicPaneEnv(t)
	pane := domain.NewPane(uuid.New(), domain.PaneScopeTrigger, env.trigger.ID, "P", testPaneConfig())
	pane.Public = true
	require.NoError(t, env.panes.Create(context.Background(), pane))

	list := env.get(t, "/public/triggers/"+env.trigger.ID.String()+"/panes")
	defer list.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, list)
	var panes []map[string]any
	testutil.ParseJSONResponse(t, list, &panes)
	assert.Empty(t, panes)

	data := env.get(t, "/public/panes/"+pane.ID.String()+"/data")
	defer data.Body.Close()
	testutil.AssertStatus(t, http.StatusNotFound, data)
}
