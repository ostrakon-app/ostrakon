package handler_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp/fasthttputil"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/adapter/sse"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// newSSETestHandler wires an SSE handler to the test app mock repositories.
func newSSETestHandler(testApp *testutil.TestApp) (*handler.SSEHandler, *sse.Manager) {
	manager := sse.NewManager(config.SSEConfig{
		MaxClients:        10,
		MaxClientsPerUser: 10,
		ClientBufferSize:  4,
		HeartbeatInterval: time.Hour,
	})

	triggerService := service.NewTriggerService(testApp.TriggerRepo, testApp.AccountRepo)
	triggerService.WithTriggerAccessRepo(testApp.TriggerAccessRepo)
	triggerService.WithTenantMemberRepo(testApp.TenantMemberRepo)

	authzService := service.NewAuthorizationService(testApp.TriggerRepo, testApp.TriggerAccessRepo).
		WithTenantMemberRepo(testApp.TenantMemberRepo)
	triggerService.WithAuthorizationService(authzService)

	return handler.NewSSEHandler(manager, triggerService, authzService), manager
}

// withStreamAll opens a real SSE connection to StreamAll over an in-memory
// listener, reads the `connected` event, and runs assertConnected while the
// stream is still open. The connection is closed when assertConnected returns.
func withStreamAll(
	t *testing.T,
	testApp *testutil.TestApp,
	sseHandler *handler.SSEHandler,
	auth *domain.AuthContext,
	assertConnected func(connected dto.SSEConnectedEvent),
) {
	t.Helper()
	withStreamAllQuery(t, testApp, sseHandler, auth, "", assertConnected)
}

// withStreamAllQuery opens a real SSE connection to StreamAll with an optional
// raw query string (e.g. "owner=personal"), reads the `connected` event, and
// runs assertConnected while the stream is still open.
func withStreamAllQuery(
	t *testing.T,
	testApp *testutil.TestApp,
	sseHandler *handler.SSEHandler,
	auth *domain.AuthContext,
	query string,
	assertConnected func(connected dto.SSEConnectedEvent),
) {
	t.Helper()

	app := fiber.New()
	app.Get("/events/stream", testApp.MockAuthRequired(), sseHandler.StreamAll)

	ln := fasthttputil.NewInmemoryListener()
	defer func() { _ = ln.Close() }()
	go func() { _ = app.Listener(ln) }()

	testApp.SetAuthContext(auth)

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return ln.Dial()
			},
		},
	}

	url := "http://becounted.test/events/stream"
	if query != "" {
		url += "?" + query
	}

	resp, err := client.Get(url)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		var connected dto.SSEConnectedEvent
		require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &connected))
		assertConnected(connected)
		return
	}
}

func jwtAuth(accountID uuid.UUID) *domain.AuthContext {
	return &domain.AuthContext{
		AccountID: accountID,
		Plan:      domain.PlanFree,
		AuthType:  domain.AuthTypeJWT,
	}
}

func TestSSEHandler_StreamAll_ZeroTriggersSubscribesToNothing(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)

	withStreamAll(t, testApp, sseHandler, jwtAuth(uuid.New()), func(connected dto.SSEConnectedEvent) {
		assert.Empty(t, connected.Subscriptions,
			"an account with no triggers must not be reported as subscribed to a wildcard")
		assert.Equal(t, 0, manager.ClientCountForTrigger(uuid.Nil),
			"an account with no triggers must not subscribe to the all-triggers wildcard")
	})
}

func TestSSEHandler_StreamAll_SubscribesToOwnedTriggersOnly(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()

	ownTrigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	otherTrigger := factory.NewTriggerBuilder().Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), ownTrigger))
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), otherTrigger))

	withStreamAll(t, testApp, sseHandler, jwtAuth(accountID), func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{ownTrigger.ID.String()}, connected.Subscriptions)
		assert.Equal(t, 1, manager.ClientCountForTrigger(ownTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(otherTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(uuid.Nil))
	})
}

func TestSSEHandler_StreamAll_SubscribesToTenantTriggers(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))
	tenantTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), tenantTrigger))

	withStreamAll(t, testApp, sseHandler, jwtAuth(accountID), func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{tenantTrigger.ID.String()}, connected.Subscriptions,
			"a tenant member must receive the tenant-owned triggers")
		assert.Equal(t, 1, manager.ClientCountForTrigger(tenantTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(uuid.Nil))
	})
}

func TestSSEHandler_StreamAll_OwnerPersonalFiltersToOwnedTriggers(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	ownTrigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), ownTrigger))

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))
	tenantTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), tenantTrigger))

	withStreamAllQuery(t, testApp, sseHandler, jwtAuth(accountID), "owner=personal", func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{ownTrigger.ID.String()}, connected.Subscriptions,
			"a personal-scoped stream must only receive the account's own triggers")
		assert.Equal(t, 1, manager.ClientCountForTrigger(ownTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(tenantTrigger.ID))
	})
}

func TestSSEHandler_StreamAll_OwnerTenantFiltersToTenantTriggers(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	ownTrigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), ownTrigger))

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))
	tenantTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), tenantTrigger))

	withStreamAllQuery(t, testApp, sseHandler, jwtAuth(accountID), "owner=tenant:"+tenantID.String(), func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{tenantTrigger.ID.String()}, connected.Subscriptions,
			"a tenant-scoped stream must only receive the tenant's triggers")
		assert.Equal(t, 1, manager.ClientCountForTrigger(tenantTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(ownTrigger.ID))
	})
}

func TestSSEHandler_StreamAll_OwnerTenantNonMemberForbidden(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, _ := newSSETestHandler(testApp)
	accountID := uuid.New()

	testApp.SetJWTAuth(accountID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream", sseHandler.StreamAll)

	req := testutil.NewGetRequest("/events/stream?owner=tenant:" + uuid.New().String())
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)
	testutil.AssertErrorResponse(t, resp, "forbidden")
}

func TestSSEHandler_StreamAll_OwnerTenantAPIKeyWithoutScopeForbidden(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, _ := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))

	testApp.SetAPIKeyAuth(accountID, []string{domain.ScopeTriggerReadAll()})
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream", sseHandler.StreamAll)

	req := testutil.NewGetRequest("/events/stream?owner=tenant:" + tenantID.String())
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusForbidden, resp)
	testutil.AssertErrorResponse(t, resp, "forbidden")
}

func TestSSEHandler_StreamAll_OwnerTenantAPIKeyWithScopeStreams(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	ownTrigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), ownTrigger))

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))
	tenantTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), tenantTrigger))

	apiKeyAuth := &domain.AuthContext{
		AccountID: accountID,
		Plan:      domain.PlanFree,
		AuthType:  domain.AuthTypeAPIKey,
		Scopes:    []string{domain.ScopeTriggerReadAll(), domain.ScopeTenantRead(tenantID.String())},
	}

	withStreamAllQuery(t, testApp, sseHandler, apiKeyAuth, "owner=tenant:"+tenantID.String(), func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{tenantTrigger.ID.String()}, connected.Subscriptions,
			"an API key with tenant:read scope must receive only the tenant's triggers")
		assert.Equal(t, 1, manager.ClientCountForTrigger(tenantTrigger.ID))
		assert.Equal(t, 0, manager.ClientCountForTrigger(ownTrigger.ID))
	})
}

func TestSSEHandler_StreamAll_OwnerMalformedBadRequest(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, _ := newSSETestHandler(testApp)
	accountID := uuid.New()

	testApp.SetJWTAuth(accountID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream", sseHandler.StreamAll)

	req := testutil.NewGetRequest("/events/stream?owner=org:acme")
	resp := testApp.PerformRequestNoError(req)
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusBadRequest, resp)
	testutil.AssertErrorResponse(t, resp, "invalid_request")
}

// TestSSEHandler_StreamAll_ScopedStreamIgnoresAccountPush covers BEC-153: a
// trigger created by the account while a workspace-scoped stream is open must
// not be pushed into that stream when it belongs to another workspace.
func TestSSEHandler_StreamAll_ScopedStreamIgnoresAccountPush(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()
	tenantID := uuid.New()

	ownTrigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), ownTrigger))

	require.NoError(t, testApp.TenantMemberRepo.Create(
		context.Background(),
		domain.NewTenantMember(tenantID, accountID, domain.TenantRoleMember, nil),
	))
	tenantTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), tenantTrigger))

	withStreamAllQuery(t, testApp, sseHandler, jwtAuth(accountID), "owner=personal", func(connected dto.SSEConnectedEvent) {
		assert.Equal(t, []string{ownTrigger.ID.String()}, connected.Subscriptions)

		// Simulate a trigger created by the account while the scoped stream is
		// open: the owner-aware account push must not leak a tenant trigger into
		// the personal-scoped stream.
		manager.SubscribeAccountToTrigger(accountID, tenantTrigger.ID, tenantTrigger.OwnerType, tenantTrigger.OwnerID)

		assert.Equal(t, 0, manager.ClientCountForTrigger(tenantTrigger.ID),
			"the personal-scoped stream must not pick up a tenant trigger via the account push")
		assert.Equal(t, 1, manager.ClientCountForTrigger(ownTrigger.ID))
	})
}
