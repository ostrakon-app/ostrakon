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

	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/adapter/sse"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// rawStream is an open SSE connection whose lines are kept verbatim (newline
// included) so a test can check the exact bytes of a frame.
type rawStream struct {
	lines chan string
}

// openRawStream opens a real SSE connection on path, waits for the `connected`
// frame so the client is registered, and returns the lines that follow.
func openRawStream(t *testing.T, testApp *testutil.TestApp, register func(app *fiber.App), auth *domain.AuthContext, path string) *rawStream {
	t.Helper()

	app := fiber.New()
	register(app)

	ln := fasthttputil.NewInmemoryListener()
	t.Cleanup(func() { _ = ln.Close() })
	go func() { _ = app.Listener(ln) }()

	testApp.SetAuthContext(auth)

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return ln.Dial()
			},
		},
	}

	resp, err := client.Get("http://becounted.test" + path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	s := &rawStream{lines: make(chan string, 64)}
	go func() {
		defer close(s.lines)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			s.lines <- line
		}
	}()

	// connected frame: event line, data line, blank line.
	for i := 0; i < 3; i++ {
		select {
		case <-s.lines:
		case <-time.After(2 * time.Second):
			t.Fatal("no connected frame")
		}
	}
	return s
}

// frame reads lines up to the blank line that ends the next frame.
func (s *rawStream) frame(t *testing.T) []string {
	t.Helper()
	var out []string
	timeout := time.After(2 * time.Second)
	for {
		select {
		case line, ok := <-s.lines:
			require.True(t, ok, "stream closed before a frame")
			if line == "\n" {
				return out
			}
			out = append(out, line)
		case <-timeout:
			t.Fatal("no frame received")
		}
	}
}

// expectNoFrame fails when any line arrives within the wait.
func (s *rawStream) expectNoFrame(t *testing.T, wait time.Duration) {
	t.Helper()
	select {
	case line := <-s.lines:
		t.Fatalf("unexpected line %q", line)
	case <-time.After(wait):
	}
}

func newEventStreamHandler(testApp *testutil.TestApp, maxRate int) (*handler.SSEHandler, *sse.Manager) {
	manager := sse.NewManager(config.SSEConfig{
		MaxClients:         10,
		MaxClientsPerUser:  10,
		ClientBufferSize:   64,
		HeartbeatInterval:  time.Hour,
		EventStreamMaxRate: maxRate,
	})
	triggerService := service.NewTriggerService(testApp.TriggerRepo, testApp.AccountRepo)
	triggerService.WithTriggerAccessRepo(testApp.TriggerAccessRepo)
	triggerService.WithTenantMemberRepo(testApp.TenantMemberRepo)
	authzService := service.NewAuthorizationService(testApp.TriggerRepo, testApp.TriggerAccessRepo).
		WithTenantMemberRepo(testApp.TenantMemberRepo)
	triggerService.WithAuthorizationService(authzService)
	return handler.NewSSEHandler(manager, triggerService, authzService), manager
}

func registerStreamTrigger(testApp *testutil.TestApp, h *handler.SSEHandler) func(*fiber.App) {
	return func(app *fiber.App) {
		app.Get("/events/stream/:id", testApp.MockAuthRequired(), h.StreamTrigger)
	}
}

func eventMessage(triggerID uuid.UUID, metadata string) (id string, payload []byte) {
	id = uuid.New().String()
	data, _ := json.Marshal(domain.BroadcastMessage{
		ID:        id,
		Type:      "event",
		TriggerID: triggerID,
		EventTime: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC),
		Metadata:  json.RawMessage(metadata),
		Source:    domain.EventSource{Type: domain.SourceTypePublic},
	})
	return id, data
}

func ownTrigger(t *testing.T, testApp *testutil.TestApp, accountID uuid.UUID) *domain.Trigger {
	t.Helper()
	trigger := factory.NewTriggerBuilder().WithAccountID(accountID).Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	return trigger
}

func TestSSEEventStream_FrameCarriesIDAndMetadata(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	accountID := uuid.New()
	trigger := ownTrigger(t, testApp, accountID)

	s := openRawStream(t, testApp, registerStreamTrigger(testApp, h), jwtAuth(accountID),
		"/events/stream/"+trigger.ID.String()+"?mode=events")

	id, payload := eventMessage(trigger.ID, `{"marker":"abc-123"}`)
	manager.DistributeEvent(trigger.ID, payload)

	frame := s.frame(t)
	require.Len(t, frame, 3)
	assert.Equal(t, "id: "+id+"\n", frame[0])
	assert.Equal(t, "event: event\n", frame[1])
	var msg struct {
		ID        string          `json:"id"`
		Type      string          `json:"type"`
		TriggerID string          `json:"trigger_id"`
		EventTime time.Time       `json:"event_time"`
		Metadata  json.RawMessage `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(frame[2], "data: ")), &msg))
	assert.Equal(t, id, msg.ID)
	assert.Equal(t, "event", msg.Type)
	assert.Equal(t, trigger.ID.String(), msg.TriggerID)
	assert.False(t, msg.EventTime.IsZero())
	assert.JSONEq(t, `{"marker":"abc-123"}`, string(msg.Metadata))
}

// The default mode is what the web dashboard consumes: the bytes of a frame must
// not change, and an event message never reaches a batch client.
func TestSSEEventStream_DefaultModeFramesAreUnchanged(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	accountID := uuid.New()
	trigger := ownTrigger(t, testApp, accountID)

	for _, query := range []string{"", "?mode=batch"} {
		s := openRawStream(t, testApp, registerStreamTrigger(testApp, h), jwtAuth(accountID),
			"/events/stream/"+trigger.ID.String()+query)

		batch := domain.NewBatchBroadcastMessage(trigger.ID, 3, time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC),
			&domain.EventSource{Type: domain.SourceTypePublic})
		payload, err := json.Marshal(batch)
		require.NoError(t, err)

		manager.DistributeEvent(trigger.ID, []byte(`{"id":"x","type":"event"}`))
		manager.Distribute(trigger.ID, payload)

		frame := s.frame(t)
		assert.Equal(t, []string{"event: event\n", "data: " + string(payload) + "\n"}, frame,
			"no id: line, one data line, the message untouched")
	}
}

func TestSSEEventStream_EventClientDoesNotGetBatchFrames(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	accountID := uuid.New()
	trigger := ownTrigger(t, testApp, accountID)

	s := openRawStream(t, testApp, registerStreamTrigger(testApp, h), jwtAuth(accountID),
		"/events/stream/"+trigger.ID.String()+"?mode=events")

	payload, _ := json.Marshal(domain.NewBatchBroadcastMessage(trigger.ID, 3, time.Now(), nil))
	manager.Distribute(trigger.ID, payload)

	s.expectNoFrame(t, 300*time.Millisecond)
}

func TestSSEEventStream_InvalidModeIsRejected(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, _ := newEventStreamHandler(testApp, 100)
	accountID := uuid.New()
	trigger := ownTrigger(t, testApp, accountID)

	testApp.SetAuthContext(jwtAuth(accountID))
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream/:id", h.StreamTrigger)
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream", h.StreamAll)

	for _, path := range []string{"/events/stream/" + trigger.ID.String() + "?mode=bogus", "/events/stream?mode=bogus"} {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(path))
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		_ = resp.Body.Close()
	}
}

// A per-event stream follows the same access rules as the aggregated one.
func TestSSEEventStream_ForeignPrivateTriggerIsForbidden(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	other := ownTrigger(t, testApp, uuid.New())

	testApp.SetAuthContext(jwtAuth(uuid.New()))
	testApp.RegisterProtectedRoute(http.MethodGet, "/events/stream/:id", h.StreamTrigger)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/events/stream/" + other.ID.String() + "?mode=events"))
	defer resp.Body.Close()

	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.StatusCode)
	assert.Equal(t, 0, manager.ClientCountForTrigger(other.ID), "no subscription was created")
	assert.False(t, manager.HasEventSubscribers(other.ID))
}

// The all-triggers stream still needs the stats-all scope in event mode.
func TestSSEEventStream_StreamAllNeedsStatsAllScope(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, _ := newEventStreamHandler(testApp, 100)

	testApp.SetAPIKeyAuth(uuid.New(), []string{domain.ScopeTriggerReadAll()})
	app := fiber.New()
	app.Get("/events/stream", testApp.MockAuthRequired(), middleware.RequireScope(domain.ScopeTriggerStatsAll()), h.StreamAll)

	req := testutil.NewGetRequest("/events/stream?mode=events")
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// No leak across accounts: an event of another account's trigger never reaches
// the stream, even when it is pushed straight to the manager.
func TestSSEEventStream_StreamAllIsolatesAccounts(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	accountID := uuid.New()
	mine := ownTrigger(t, testApp, accountID)
	foreign := ownTrigger(t, testApp, uuid.New())

	s := openRawStream(t, testApp, func(app *fiber.App) {
		app.Get("/events/stream", testApp.MockAuthRequired(), h.StreamAll)
	}, jwtAuth(accountID), "/events/stream?mode=events")

	assert.True(t, manager.HasEventSubscribers(mine.ID))
	assert.False(t, manager.HasEventSubscribers(foreign.ID), "no interest in a foreign trigger")

	_, foreignPayload := eventMessage(foreign.ID, `{"secret":"other-tenant"}`)
	manager.DistributeEvent(foreign.ID, foreignPayload)
	s.expectNoFrame(t, 200*time.Millisecond)

	_, minePayload := eventMessage(mine.ID, `{"marker":"mine"}`)
	manager.DistributeEvent(mine.ID, minePayload)
	frame := s.frame(t)
	assert.Contains(t, frame[len(frame)-1], `"marker":"mine"`)
	assert.NotContains(t, strings.Join(frame, ""), "other-tenant")
}

func TestSSEEventStream_PublicOnlyReaderIsSanitized(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 100)
	ownerID, foreignID, emitter := uuid.New(), uuid.New(), uuid.New()
	trigger := factory.NewTriggerBuilder().WithAccountID(ownerID).AsPublic().Build()
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	s := openRawStream(t, testApp, registerStreamTrigger(testApp, h), jwtAuth(foreignID),
		"/events/stream/"+trigger.ID.String()+"?mode=events")

	manager.DistributeEvent(trigger.ID, leakyEvent(trigger.ID, emitter))

	raw := strings.Join(s.frame(t), "")
	assert.NotContains(t, raw, "_source_ip")
	assert.NotContains(t, raw, "_user_agent")
	assert.NotContains(t, raw, "_geo_")
	assert.NotContains(t, raw, emitter.String())
	assert.NotContains(t, raw, "auth_type")
	assert.Contains(t, raw, `"plan":"pro"`)
}

func TestSSEEventStream_OverCapEventsAreCountedInADroppedFrame(t *testing.T) {
	testApp := testutil.NewTestApp()
	h, manager := newEventStreamHandler(testApp, 1)
	accountID := uuid.New()
	trigger := ownTrigger(t, testApp, accountID)

	s := openRawStream(t, testApp, registerStreamTrigger(testApp, h), jwtAuth(accountID),
		"/events/stream/"+trigger.ID.String()+"?mode=events")

	// Cap of 1 event/s: the first goes through, the next two are refused.
	for i := 0; i < 3; i++ {
		_, payload := eventMessage(trigger.ID, `{"n":1}`)
		manager.DistributeEvent(trigger.ID, payload)
	}
	time.Sleep(1100 * time.Millisecond)
	_, payload := eventMessage(trigger.ID, `{"n":2}`)
	manager.DistributeEvent(trigger.ID, payload)

	// The notice rides in front of a delivered event, wherever the handler
	// reached it: count what the frames add up to.
	events, dropped := 0, 0
	for events < 2 {
		frame := s.frame(t)
		name := frame[len(frame)-2]
		data := strings.TrimPrefix(frame[len(frame)-1], "data: ")
		switch name {
		case "event: event\n":
			events++
		case "event: dropped\n":
			var d struct {
				Type    string `json:"type"`
				Dropped int    `json:"dropped"`
			}
			require.NoError(t, json.Unmarshal([]byte(data), &d))
			assert.Equal(t, "dropped", d.Type)
			dropped += d.Dropped
		default:
			t.Fatalf("unexpected frame %q", frame)
		}
	}
	assert.Equal(t, 2, dropped)
}
