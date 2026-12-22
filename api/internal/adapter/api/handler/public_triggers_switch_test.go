package handler_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// publicRoutes lists every /public/* route of the router: list, detail, stats,
// events, metadata, geo, panes, pane data, ingest by id and by slug, SSE streams.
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
	{http.MethodGet, "/api/v1/public/events/stream/00000000-0000-0000-0000-000000000001"},
	{http.MethodGet, "/api/v1/public/events/stream/trigger/some-slug"},
}

// newPublicSwitchRouter builds a router over a repo holding one public trigger
// (publicTriggerSlug). The SSE handler is wired so the stream routes are registered.
func newPublicSwitchRouter(t *testing.T, off bool) (*api.Router, *domain.Trigger) {
	t.Helper()
	triggerRepo := mock.NewMockTriggerRepository()
	trigger := factory.PublicTrigger(uuid.New())
	slug := publicTriggerSlug
	trigger.Slug = &slug
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	triggerService := service.NewTriggerService(triggerRepo, mock.NewMockAccountRepository())
	publicPanes := service.NewPublicPaneService(mock.NewMockPaneRepository(), triggerRepo,
		service.NewScopedMetadataService(nil, mock.NewMockScopedMetadataRepository()),
		service.NewAuthorizationService(triggerRepo, mock.NewMockTriggerAccessRepository()))
	return api.NewRouter(api.RouterConfig{
		TriggerHandler:    handler.NewTriggerHandler(triggerService, mock.NewMockEventRepository()),
		PublicPaneHandler: handler.NewPublicPaneHandler(publicPanes),
		SSEHandler:        handler.NewSSEHandler(nil, nil, nil),
		PublicTriggersOff: off,
		FeaturesHandler:   handler.NewSystemFeaturesHandler("community", !off, true),
	}), trigger
}

const publicTriggerSlug = "seeded-public"

func TestPublicRoutes_404WhenPublicTriggersDisabled(t *testing.T) {
	router, _ := newPublicSwitchRouter(t, true)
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

// A seeded public trigger is a 404 on both detail routes when the switch is off
// and a 200 when it is on: the 404 must come from the guard, not from a missing row.
func TestPublicTriggerDetail_SwitchOffIs404OnIs200(t *testing.T) {
	for _, tt := range []struct {
		name string
		off  bool
		want int
	}{
		{"off", true, http.StatusNotFound},
		{"on", false, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router, trigger := newPublicSwitchRouter(t, tt.off)
			defer router.Stop()

			for _, path := range []string{
				"/api/v1/public/triggers/" + trigger.ID.String(),
				"/api/v1/public/trigger/" + publicTriggerSlug,
			} {
				resp, err := router.App().Test(testutil.NewGetRequest(path), -1)
				require.NoError(t, err)
				testutil.AssertStatus(t, tt.want, resp)
				resp.Body.Close()
			}
		})
	}
}

func TestPublicRoutes_ServedWhenPublicTriggersEnabled(t *testing.T) {
	router, _ := newPublicSwitchRouter(t, false)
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
	router, _ := newPublicSwitchRouter(t, false)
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
			router, _ := newPublicSwitchRouter(t, tt.off)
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

	t.Run("create with allow_public_events is a 403 public_triggers_disabled", func(t *testing.T) {
		testApp, _ := setup(t)
		yes := true
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "ape", AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "public_triggers_disabled")
	})

	t.Run("update allow_public_events true is a 403, false passes", func(t *testing.T) {
		testApp, trigger := setup(t)
		yes, no := true, false
		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "public_triggers_disabled")

		resp2 := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			AllowPublicEvents: &no,
		}))
		defer resp2.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp2)
	})

	t.Run("update of a trigger that already allows public events passes", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithPublicTriggersDisabled()
		triggerHandler := handler.NewTriggerHandler(triggerService, mock.NewMockEventRepository())
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		trigger := factory.PublicTrigger(account.ID)
		trigger.AllowPublicEvents = true
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)

		yes, name := true, "renamed"
		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			Name: &name, AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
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

// seededClicker is a trigger shaped like the row of migration 019: system owner,
// public, open to anonymous events, slug global-clicker.
func seededClicker() *domain.Trigger {
	system := uuid.Nil
	trigger := factory.NewTriggerBuilder().
		WithAccountID(system).
		WithOwnerType(domain.OwnerTypeSystem).
		WithName("Global Clicker").
		AsPublic().
		WithAllowPublicEvents(true).
		Build()
	slug := "global-clicker"
	trigger.Slug = &slug
	return trigger
}

// seededEnv is the router wired like serve.go, with the real auth middleware: an
// ordinary account (JWT and API key with every trigger scope) facing the seeded
// Global Clicker, which holds one event.
type seededEnv struct {
	router  *api.Router
	clicker *domain.Trigger
	own     *domain.Trigger
	buffer  *handlerTestBuffer
	headers map[string]map[string]string // by credential: "jwt", "apikey"
}

const seededEventMarker = "seeded-event-marker"

// scopedEventRepo returns the seeded events only to a query that names their
// trigger, like the database does.
type scopedEventRepo struct{ *mock.MockEventRepository }

func (r *scopedEventRepo) GetEvents(ctx context.Context, query port.EventsQuery) (*port.EventsResult, error) {
	if query.TriggerID != r.EventsResult.TriggerID && !slices.Contains(query.TriggerIDs, r.EventsResult.TriggerID) {
		return &port.EventsResult{TriggerID: query.TriggerID, Events: []*domain.Event{}}, nil
	}
	return r.MockEventRepository.GetEvents(ctx, query)
}

func newSeededEnv(t *testing.T, off bool) *seededEnv {
	t.Helper()
	ctx := context.Background()

	accountRepo := mock.NewMockAccountRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	accessRepo := mock.NewMockTriggerAccessRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	eventRepo := &scopedEventRepo{MockEventRepository: mock.NewMockEventRepository()}
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	groupRepo := mock.NewMockGroupRepository()
	paneRepo := mock.NewMockPaneRepository()

	account := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(ctx, account))
	clicker := seededClicker()
	require.NoError(t, triggerRepo.Create(ctx, clicker))
	own := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(ctx, own))
	eventRepo.EventsResult = &port.EventsResult{TriggerID: clicker.ID, Events: []*domain.Event{domain.NewEvent(clicker.ID,
		json.RawMessage(`{"page":"`+seededEventMarker+`"}`), domain.PlanFree, nil, "")}}

	resolver := service.NewScopeResolver(triggerRepo, accessRepo, memberRepo, groupRepo)
	authz := service.NewAuthorizationService(triggerRepo, accessRepo).WithTenantMemberRepo(memberRepo)
	triggerService := service.NewTriggerService(triggerRepo, accountRepo).
		WithTriggerAccessRepo(accessRepo).WithScopeResolver(resolver)
	if off {
		triggerService.WithPublicTriggersDisabled()
		authz.WithPublicTriggersDisabled()
		resolver.WithPublicTriggersDisabled()
	}
	triggerService.WithAuthorizationService(authz)

	buffer := &handlerTestBuffer{}
	eventService := service.NewEventService(buffer, triggerRepo, accountRepo, eventRepo, mock.NewMockPublicEventQuotaRepository())
	eventService.WithTriggerAccessRepo(accessRepo).WithAuthorizationService(authz).WithScopeResolver(resolver)

	metadata := service.NewScopedMetadataService(resolver, mock.NewMockScopedMetadataRepository())
	permissions := service.NewPermissionService(triggerRepo, accessRepo, mock.NewMockTriggerInvitationRepository()).
		WithAuthorizationService(authz)
	tenants := service.NewTenantService(mock.NewMockTenantRepository(), memberRepo,
		mock.NewMockTenantInvitationRepository(), accountRepo).WithTriggerRepo(triggerRepo)
	panes := service.NewPaneService(paneRepo, authz, groupRepo).
		WithTenantMemberRepo(memberRepo).WithDefaultPanes(eventRepo, triggerRepo)

	jwtService := service.NewJWTService(config.AuthConfig{JWTSecret: "ost-433-test-secret-0123456789abcdef", JWTExpiry: time.Hour})
	token, err := jwtService.Generate(account.ID, domain.PlanFree)
	require.NoError(t, err)

	const key = "sk_ost433_every_trigger_scope"
	require.NoError(t, apiKeyRepo.Create(ctx, domain.NewAPIKey(account.ID, "all",
		[]string{"trigger:read:*", "trigger:stats:*", "trigger:hit:*", "trigger:manage:*"},
		"sk_ost433", service.HashSHA256(key))))

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware:     middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo),
		RateLimiter:        middleware.NewRateLimiter(nil).WithPlansDisabled(),
		TriggerHandler:     handler.NewTriggerHandler(triggerService, eventRepo),
		EventHandler:       handler.NewEventHandler(eventService),
		ScopedStatsHandler: handler.NewScopedStatsHandler(service.NewScopedStatsService(resolver, mock.NewMockScopedStatsRepository(), triggerRepo)),
		ScopedMetaHandler:  handler.NewScopedMetadataHandler(metadata),
		SharingHandler:     handler.NewSharingHandler(permissions),
		TenantHandler:      handler.NewTenantHandler(tenants),
		PaneHandler:        handler.NewPaneHandler(panes),
		PublicPaneHandler:  handler.NewPublicPaneHandler(service.NewPublicPaneService(paneRepo, triggerRepo, metadata, authz)),
		SSEHandler: handler.NewSSEHandler(sse.NewManager(config.SSEConfig{
			MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 4, HeartbeatInterval: 10 * time.Millisecond,
		}), triggerService, authz),
		PublicTriggersOff: off,
	})
	t.Cleanup(router.Stop)

	return &seededEnv{
		router:  router,
		clicker: clicker,
		own:     own,
		buffer:  buffer,
		headers: map[string]map[string]string{
			"jwt":    {"Authorization": "Bearer " + token},
			"apikey": {"X-API-Key": key},
		},
	}
}

// do sends one request and returns the status and the body.
func (e *seededEnv) do(t *testing.T, credential, method, path, body string) (int, string) {
	t.Helper()
	req := testutil.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range e.headers[credential] {
		req.Header.Set(k, v)
	}
	resp, err := e.router.App().Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

// An ordinary account, with a JWT or an API key, can neither read nor feed the
// seeded Global Clicker when the switch is off. The "on" run sends the same
// requests and succeeds, so the refusals come from the switch.
func TestSeededClicker_AuthenticatedRoutes(t *testing.T) {
	const event = `{"metadata":{"page":"/x"}}`
	const batch = `{"events":[{"metadata":{"page":"/x"}},{"metadata":{"page":"/y"}}]}`
	routes := []struct {
		method, path, body string
		off, on            int
	}{
		{http.MethodGet, "/triggers/{id}", "", 404, 200},
		{http.MethodPost, "/triggers/{id}/events", event, 403, 202},
		{http.MethodPost, "/triggers/{id}/events/batch", batch, 403, 202},
		{http.MethodGet, "/triggers/{id}/stats", "", 403, 200},
		{http.MethodGet, "/triggers/{id}/events", "", 403, 200},
		{http.MethodGet, "/triggers/{id}/events/export", "", 403, 200},
		{http.MethodGet, "/triggers/{id}/metadata", "", 403, 200},
		{http.MethodGet, "/triggers/{id}/metadata/facets?field=page", "", 403, 200},
		{http.MethodGet, "/triggers/{id}/geo", "", 403, 200},
	}

	for _, off := range []bool{true, false} {
		env := newSeededEnv(t, off)
		id := env.clicker.ID.String()
		for _, credential := range []string{"jwt", "apikey"} {
			for _, rt := range routes {
				t.Run(fmt.Sprintf("off=%t %s %s %s", off, credential, rt.method, rt.path), func(t *testing.T) {
					want := rt.on
					if off {
						want = rt.off
					}
					status, body := env.do(t, credential, rt.method,
						"/api/v1"+strings.ReplaceAll(rt.path, "{id}", id), rt.body)
					assert.Equal(t, want, status, body)
					if off {
						assert.NotContains(t, body, seededEventMarker)
					}
				})
			}
		}
		if off {
			assert.Empty(t, env.buffer.events, "nothing may reach the ingest buffer")
		} else {
			assert.NotEmpty(t, env.buffer.events)
		}
	}
}

// The scoped reads drop the seeded trigger from an explicit trigger_ids list.
func TestSeededClicker_ScopedReads(t *testing.T) {
	paths := []string{
		"/api/v1/events?",
		"/api/v1/stats?by=trigger&",
		"/api/v1/events/schema?",
		"/api/v1/events/facets?field=page&",
		"/api/v1/events/breakdown?dimension=page&",
	}
	for _, off := range []bool{true, false} {
		env := newSeededEnv(t, off)
		id := env.clicker.ID.String()
		for _, credential := range []string{"jwt", "apikey"} {
			for _, path := range paths {
				t.Run(fmt.Sprintf("off=%t %s %s", off, credential, path), func(t *testing.T) {
					status, body := env.do(t, credential, http.MethodGet, path+"trigger_ids="+id, "")
					require.Equal(t, http.StatusOK, status, body)
					var got struct {
						Skipped []string `json:"skipped_trigger_ids"`
					}
					require.NoError(t, json.Unmarshal([]byte(body), &got))
					if off {
						assert.Equal(t, []string{id}, got.Skipped)
						assert.NotContains(t, body, seededEventMarker)
					} else {
						assert.Empty(t, got.Skipped)
					}
				})
			}
		}
	}
}

// The lists and the scope=all and owner=personal reads never hold the seeded
// trigger, and nobody but the system owner may manage, share or move it.
func TestSeededClicker_ListsAndManagement(t *testing.T) {
	env := newSeededEnv(t, true)
	id := env.clicker.ID.String()

	for _, credential := range []string{"jwt", "apikey"} {
		for _, path := range []string{
			"/api/v1/triggers",
			"/api/v1/triggers?owner=personal",
			"/api/v1/triggers?owner=all",
			"/api/v1/events?scope=all",
			"/api/v1/events?owner=personal",
			"/api/v1/stats?by=trigger&scope=all",
			"/api/v1/stats?by=trigger&owner=personal",
		} {
			t.Run(credential+" GET "+path, func(t *testing.T) {
				status, body := env.do(t, credential, http.MethodGet, path, "")
				require.Equal(t, http.StatusOK, status, body)
				assert.NotContains(t, body, id)
				assert.NotContains(t, body, seededEventMarker)
			})
		}
	}

	for _, rt := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/v1/triggers/" + id, `{"name":"mine"}`},
		{http.MethodDelete, "/api/v1/triggers/" + id, ""},
		{http.MethodPost, "/api/v1/triggers/" + id + "/access", `{"account_id":"` + uuid.NewString() + `","permissions":["hit"]}`},
		{http.MethodGet, "/api/v1/triggers/" + id + "/access", ""},
		{http.MethodPost, "/api/v1/triggers/" + id + "/invitations", `{"permissions":["stats"]}`},
		{http.MethodPost, "/api/v1/triggers/" + id + "/transfer", `{"target_type":"tenant","target_id":"` + uuid.NewString() + `"}`},
		{http.MethodGet, "/api/v1/triggers/" + id + "/panes", ""},
		{http.MethodPost, "/api/v1/panes", `{"scope_type":"trigger","scope_id":"` + id + `","name":"p","config":{"viz":"donut","dimension":"page","measure":"count","range":"24h","interval":"1h"}}`},
	} {
		for _, credential := range []string{"jwt", "apikey"} {
			t.Run(credential+" "+rt.method+" "+rt.path, func(t *testing.T) {
				status, body := env.do(t, credential, rt.method, rt.path, rt.body)
				assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
			})
		}
	}
}

// Every /public/* route, addressed with the seeded id and slug.
func TestSeededClicker_PublicRoutes(t *testing.T) {
	env := newSeededEnv(t, true)
	id := env.clicker.ID.String()
	replacer := strings.NewReplacer("00000000-0000-0000-0000-000000000001", id, "some-slug", "global-clicker")

	for _, rt := range publicRoutes {
		path := replacer.Replace(rt.path)
		if strings.HasSuffix(path, "/public/stats") {
			path += "?trigger_ids=" + id
		}
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			status, body := env.do(t, "", rt.method, path, `{"metadata":{"page":"/x"}}`)
			assert.Equal(t, http.StatusNotFound, status, body)
		})
	}
	assert.Empty(t, env.buffer.events, "nothing may reach the ingest buffer")

	// Control: the same fixture is served and fed when the switch is on.
	on := newSeededEnv(t, false)
	status, body := on.do(t, "", http.MethodGet, "/api/v1/public/trigger/global-clicker", "")
	assert.Equal(t, http.StatusOK, status, body)
	status, body = on.do(t, "", http.MethodPost, "/api/v1/public/trigger/global-clicker", `{"metadata":{"page":"/x"}}`)
	assert.Equal(t, http.StatusAccepted, status, body)
	assert.Len(t, on.buffer.events, 1)
}

// The SSE streams: the single-trigger one is refused, and the account-wide one
// does not subscribe to the seeded trigger.
func TestSeededClicker_SSEStreams(t *testing.T) {
	env := newSeededEnv(t, true)

	for _, credential := range []string{"jwt", "apikey"} {
		t.Run(credential+" single trigger", func(t *testing.T) {
			req := testutil.NewGetRequest("/api/v1/events/stream/" + env.clicker.ID.String())
			for k, v := range env.headers[credential] {
				req.Header.Set(k, v)
			}
			// A bounded wait: an accepted stream never ends.
			resp, err := env.router.App().Test(req, 2000)
			require.NoError(t, err)
			defer resp.Body.Close()
			testutil.AssertStatus(t, http.StatusForbidden, resp)
		})
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	served := make(chan error, 1)
	go func() { served <- env.router.App().Listener(ln) }()
	t.Cleanup(func() {
		assert.NoError(t, env.router.App().ShutdownWithTimeout(time.Second))
		<-served
	})

	for _, credential := range []string{"jwt", "apikey"} {
		for _, query := range []string{"", "?owner=personal"} {
			t.Run(credential+" all streams"+query, func(t *testing.T) {
				reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(reqCtx, http.MethodGet,
					"http://"+ln.Addr().String()+"/api/v1/events/stream"+query, nil)
				require.NoError(t, err)
				for k, v := range env.headers[credential] {
					req.Header.Set(k, v)
				}
				resp, err := http.DefaultClient.Do(req)
				require.NoError(t, err)
				defer resp.Body.Close()
				require.Equal(t, http.StatusOK, resp.StatusCode)

				// The first frame lists the subscribed triggers.
				reader := bufio.NewReader(resp.Body)
				line, err := reader.ReadString('\n')
				require.NoError(t, err)
				require.Equal(t, "event: connected\n", line)
				line, err = reader.ReadString('\n')
				require.NoError(t, err)
				assert.Contains(t, line, env.own.ID.String())
				assert.NotContains(t, line, env.clicker.ID.String())
			})
		}
	}
}
