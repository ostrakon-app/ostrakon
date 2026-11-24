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

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// withStreamTrigger opens a real SSE connection to StreamTrigger and runs fn
// once the `connected` event was read. next returns the payload of the next
// `event: event` frame.
func withStreamTrigger(
	t *testing.T,
	testApp *testutil.TestApp,
	sseHandler interface {
		StreamTrigger(*fiber.Ctx) error
	},
	auth *domain.AuthContext,
	triggerID uuid.UUID,
	fn func(next func() string),
) {
	t.Helper()

	app := fiber.New()
	app.Get("/events/stream/:id", testApp.MockAuthRequired(), sseHandler.StreamTrigger)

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

	resp, err := client.Get("http://becounted.test/events/stream/" + triggerID.String())
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	lines := make(chan string, 16)
	go func() {
		defer close(lines)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			lines <- strings.TrimSpace(line)
		}
	}()

	// Wait for the connected frame so the client is registered.
	for line := range lines {
		if strings.HasPrefix(line, "data: ") {
			break
		}
	}

	next := func() string {
		sawEvent := false
		timeout := time.After(2 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				require.True(t, ok, "stream closed before an event")
				if line == "event: event" {
					sawEvent = true
				} else if sawEvent && strings.HasPrefix(line, "data: ") {
					return strings.TrimPrefix(line, "data: ")
				}
			case <-timeout:
				t.Fatal("no event received")
			}
		}
	}

	fn(next)
}

func leakyEvent(triggerID, emitter uuid.UUID) []byte {
	msg := domain.BroadcastMessage{
		ID:        uuid.New().String(),
		Type:      "event",
		TriggerID: triggerID,
		EventTime: time.Now(),
		Metadata:  json.RawMessage(`{"_source_ip":"203.0.113.7","_user_agent":"curl","_geo_country":"FR","plan":"pro"}`),
		Source:    domain.EventSource{Type: domain.SourceTypeAuthenticated, AccountID: &emitter, AuthType: domain.AuthTypeAPIKey},
	}
	data, _ := json.Marshal(msg)
	return data
}

func leakyBatch(triggerID, emitter uuid.UUID) []byte {
	msg := domain.NewBatchBroadcastMessage(triggerID, 3, time.Now(), &domain.EventSource{
		Type: domain.SourceTypeAuthenticated, AccountID: &emitter, AuthType: domain.AuthTypeAPIKey,
	})
	data, _ := json.Marshal(msg)
	return data
}

// TestSSEHandler_StreamTrigger_PublicOnlyReaderIsSanitized covers BEC-222: an
// authenticated account that reads a third party's public trigger only through
// its public visibility must get the anonymous payload.
func TestSSEHandler_StreamTrigger_PublicOnlyReaderIsSanitized(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	ownerID, foreignID, emitter := uuid.New(), uuid.New(), uuid.New()

	trigger := factory.NewTriggerBuilder().WithAccountID(ownerID).AsPublic().Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	withStreamTrigger(t, testApp, sseHandler, jwtAuth(foreignID), trigger.ID, func(next func() string) {
		manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
		raw := next()
		assert.NotContains(t, raw, "_source_ip")
		assert.NotContains(t, raw, "_user_agent")
		assert.NotContains(t, raw, "_geo_")
		assert.NotContains(t, raw, emitter.String())
		assert.NotContains(t, raw, "auth_type")
		assert.Contains(t, raw, `"plan":"pro"`, "user metadata stays")

		manager.Distribute(trigger.ID, leakyBatch(trigger.ID, emitter))
		raw = next()
		assert.NotContains(t, raw, emitter.String())
		assert.NotContains(t, raw, "auth_type")
		assert.Contains(t, raw, `"event_count":3`)
	})
}

// TestSSEHandler_StreamTrigger_OwnerKeepsRawPayload pins that the owner of the
// trigger is not sanitized.
func TestSSEHandler_StreamTrigger_OwnerKeepsRawPayload(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	ownerID, emitter := uuid.New(), uuid.New()

	trigger := factory.NewTriggerBuilder().WithAccountID(ownerID).AsPublic().Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	withStreamTrigger(t, testApp, sseHandler, jwtAuth(ownerID), trigger.ID, func(next func() string) {
		manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
		raw := next()
		assert.Contains(t, raw, "_source_ip")
		assert.Contains(t, raw, emitter.String())

		manager.Distribute(trigger.ID, leakyBatch(trigger.ID, emitter))
		assert.Contains(t, next(), emitter.String())
	})
}

// TestSSEHandler_StreamTrigger_GrantAndMemberKeepRawPayload pins that a grantee
// and a tenant member reading a public trigger are not public-only readers.
func TestSSEHandler_StreamTrigger_GrantAndMemberKeepRawPayload(t *testing.T) {
	t.Run("grantee", func(t *testing.T) {
		testApp := testutil.NewTestApp()
		sseHandler, manager := newSSETestHandler(testApp)
		granteeID, emitter := uuid.New(), uuid.New()

		trigger := factory.NewTriggerBuilder().AsPublic().Build()
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
		require.NoError(t, testApp.TriggerAccessRepo.Grant(context.Background(),
			domain.NewTriggerAccess(trigger.ID, domain.SubjectTypeAccount, granteeID, []string{domain.PermissionStats}, trigger.CreatedBy)))

		withStreamTrigger(t, testApp, sseHandler, jwtAuth(granteeID), trigger.ID, func(next func() string) {
			manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			assert.Contains(t, next(), "_source_ip")
		})
	})

	t.Run("tenant member", func(t *testing.T) {
		testApp := testutil.NewTestApp()
		sseHandler, manager := newSSETestHandler(testApp)
		memberID, tenantID, emitter := uuid.New(), uuid.New(), uuid.New()

		require.NoError(t, testApp.TenantMemberRepo.Create(context.Background(),
			domain.NewTenantMember(tenantID, memberID, domain.TenantRoleMember, nil)))
		trigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().Build()
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

		withStreamTrigger(t, testApp, sseHandler, jwtAuth(memberID), trigger.ID, func(next func() string) {
			manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			assert.Contains(t, next(), "_source_ip")
		})
	})
}

// TestSSEHandler_StreamAll_ExcludesForeignPublicTrigger pins that a third
// party's public trigger never enters the global stream, scoped or not.
func TestSSEHandler_StreamAll_ExcludesForeignPublicTrigger(t *testing.T) {
	testApp := testutil.NewTestApp()
	sseHandler, manager := newSSETestHandler(testApp)
	accountID := uuid.New()

	own := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	foreign := factory.NewTriggerBuilder().AsPublic().Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), own))
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), foreign))

	for _, query := range []string{"", "owner=personal"} {
		withStreamAllQuery(t, testApp, sseHandler, jwtAuth(accountID), query, func(connected dto.SSEConnectedEvent) {
			assert.Equal(t, []string{own.ID.String()}, connected.Subscriptions)
			assert.Equal(t, 0, manager.ClientCountForTrigger(foreign.ID))
		})
	}
}
