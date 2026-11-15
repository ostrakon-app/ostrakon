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

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/handler"
	"github.com/hoka/becounted/internal/adapter/sse"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/testutil"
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

	authzService := service.NewAuthorizationService(testApp.TriggerRepo, testApp.TriggerAccessRepo).
		WithTenantMemberRepo(testApp.TenantMemberRepo)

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

	resp, err := client.Get("http://becounted.test/events/stream")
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
