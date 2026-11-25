package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/geoip"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// eventMetadataWithSystemKeys is a metadata payload as stored at ingest time.
const eventMetadataWithSystemKeys = `{
	"_source_ip": "203.0.113.7",
	"_user_agent": "curl/8.0",
	"_geo_country": "FR",
	"page": "/home"
}`

// setupEventHandler creates an event handler wired to the test app mock repositories.
func setupEventHandler(testApp *testutil.TestApp) *handler.EventHandler {
	eventService := service.NewEventService(
		nil,
		testApp.TriggerRepo,
		testApp.AccountRepo,
		testApp.EventRepo,
		nil,
	)
	return handler.NewEventHandler(eventService)
}

func seedEventResult(eventRepo *mock.MockEventRepository, triggerID uuid.UUID) {
	eventRepo.EventsResult = &port.EventsResult{
		TriggerID: triggerID,
		Events: []*domain.Event{
			factory.NewEventBuilder().
				WithTriggerID(triggerID).
				WithMetadata(json.RawMessage(eventMetadataWithSystemKeys)).
				Build(),
		},
	}
}

func metadataOfFirstEvent(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()

	var body dto.EventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 1)

	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(body.Events[0].Metadata, &metadata))
	return metadata
}

func TestEventHandler_GetEventsPublic_StripsSystemMetadata(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	seedEventResult(testApp.EventRepo, trigger.ID)

	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/events", eventHandler.GetEventsPublic)

	req := testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/events")
	resp := testApp.PerformRequestNoError(req)

	testutil.AssertStatus(t, http.StatusOK, resp)
	metadata := metadataOfFirstEvent(t, resp)
	assert.Equal(t, map[string]interface{}{"page": "/home"}, metadata)
}

// TestEventHandler_PublicFilter_RejectsSystemMetadataKeys covers the attribution
// oracle: filtering public stats/events on _source_ip (or any other "_"-prefixed
// key) would let an anonymous caller confirm whether a given IP hit the trigger.
func TestEventHandler_PublicFilter_RejectsSystemMetadataKeys(t *testing.T) {
	filters := map[string]string{
		"source_ip":   `{"_source_ip":"203.0.113.7"}`,
		"user_agent":  `{"_user_agent":"curl/8.0"}`,
		"geo_country": `{"_geo_country":"FR"}`,
	}

	for name, filter := range filters {
		t.Run(name, func(t *testing.T) {
			testApp := testutil.NewTestApp()
			eventHandler := setupEventHandler(testApp)

			trigger := factory.PublicTrigger(uuid.New())
			require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

			testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/events", eventHandler.GetEventsPublic)
			testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/stats", eventHandler.GetStatsPublic)

			for _, endpoint := range []string{"events", "stats"} {
				req := testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/" + endpoint +
					"?filter=" + url.QueryEscape(filter))
				resp := testApp.PerformRequestNoError(req)

				testutil.AssertStatus(t, http.StatusBadRequest, resp)
				testutil.AssertErrorResponse(t, resp, "invalid_request")
			}
		})
	}
}

func TestEventHandler_GetEventsPublic_AllowsUserMetadataFilter(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	seedEventResult(testApp.EventRepo, trigger.ID)

	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/events", eventHandler.GetEventsPublic)

	req := testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/events" +
		"?filter=" + url.QueryEscape(`{"page":"/home"}`))
	resp := testApp.PerformRequestNoError(req)

	testutil.AssertStatus(t, http.StatusOK, resp)
}

// TestEventHandler_AuthenticatedFilter_AllowsSystemMetadataKeys guards the
// authenticated routes: owners may still filter on server-generated fields, and
// the filter must still reach the repository.
func TestEventHandler_AuthenticatedFilter_AllowsSystemMetadataKeys(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	seedEventResult(testApp.EventRepo, trigger.ID)

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events", eventHandler.GetEvents)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/stats", eventHandler.GetStats)

	filter := url.QueryEscape(`{"_source_ip":"203.0.113.7"}`)

	eventsResp := testApp.PerformRequestNoError(
		testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events?filter=" + filter))
	testutil.AssertStatus(t, http.StatusOK, eventsResp)
	assert.Equal(t, "203.0.113.7", testApp.EventRepo.LastEventsQuery.Filter["_source_ip"])
	assert.Equal(t, "203.0.113.7", metadataOfFirstEvent(t, eventsResp)["_source_ip"])

	statsResp := testApp.PerformRequestNoError(
		testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/stats?filter=" + filter))
	testutil.AssertStatus(t, http.StatusOK, statsResp)
	assert.Equal(t, "203.0.113.7", testApp.EventRepo.LastStatsQuery.Filter["_source_ip"])
}

func TestEventHandler_GetEvents_KeepsSystemMetadata(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	seedEventResult(testApp.EventRepo, trigger.ID)

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events", eventHandler.GetEvents)

	req := testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events")
	resp := testApp.PerformRequestNoError(req)

	testutil.AssertStatus(t, http.StatusOK, resp)
	metadata := metadataOfFirstEvent(t, resp)
	assert.Equal(t, "203.0.113.7", metadata["_source_ip"])
	assert.Equal(t, "curl/8.0", metadata["_user_agent"])
	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.Equal(t, "/home", metadata["page"])
}

// --- Geo aggregation ---

func TestEventHandler_GetGeo_ReturnsAggregates(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.EventRepo.GeoResult = &port.GeoStatsResult{
		Countries: map[string]int64{"FR": 12, "US": 3},
		Cities: []port.GeoCityCount{
			{Name: "Rennes", Lat: 48.1173, Lon: -1.6778, Count: 9},
		},
	}

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/geo", eventHandler.GetGeo)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/geo"))
	testutil.AssertStatus(t, http.StatusOK, resp)

	var body dto.GeoStatsResponse
	testutil.ParseJSONResponse(t, resp, &body)

	assert.Equal(t, trigger.ID, body.TriggerID)
	assert.Equal(t, int64(12), body.Countries["FR"])
	require.Len(t, body.Cities, 1)
	assert.Equal(t, "Rennes", body.Cities[0].Name)
	assert.Equal(t, 48.1173, body.Cities[0].Lat)
	assert.Equal(t, int64(9), body.Cities[0].Count)
	assert.Equal(t, trigger.ID, testApp.EventRepo.LastGeoQuery.TriggerIDs[0])
}

func TestEventHandler_GetGeo_ForbiddenForNonOwner(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	owner := factory.ValidAccount()
	other := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), owner))
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), other))

	trigger := factory.ValidTrigger(owner.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.SetJWTAuth(other.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/geo", eventHandler.GetGeo)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/geo"))
	testutil.AssertStatus(t, http.StatusForbidden, resp)
}

func TestEventHandler_GetGeoPublic_NotFoundForPrivateTrigger(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	trigger := factory.ValidTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/geo", eventHandler.GetGeoPublic)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/geo"))
	testutil.AssertStatus(t, http.StatusNotFound, resp)
	testutil.AssertErrorResponse(t, resp, "not_found")
}

func TestEventHandler_GetGeoPublic_RejectsSystemMetadataFilter(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/geo", eventHandler.GetGeoPublic)

	req := testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/geo" +
		"?filter=" + url.QueryEscape(`{"_geo_country":"FR"}`))
	resp := testApp.PerformRequestNoError(req)

	testutil.AssertStatus(t, http.StatusBadRequest, resp)
	testutil.AssertErrorResponse(t, resp, "invalid_request")
}

// --- Ingest geo enrichment through the middleware ---

type handlerTestBuffer struct {
	events []*domain.Event
}

func (b *handlerTestBuffer) Push(event *domain.Event) error {
	b.events = append(b.events, event)
	return nil
}

func (b *handlerTestBuffer) BufferLen() int {
	return len(b.events)
}

type fakeGeoResolver struct {
	info geoip.Info
}

func (f fakeGeoResolver) Lookup(ip string) geoip.Info {
	return f.info
}

func TestEventHandler_Create_AttachesGeoMetadataFromMiddleware(t *testing.T) {
	testApp := testutil.NewTestApp()
	buffer := &handlerTestBuffer{}
	eventService := service.NewEventService(buffer, testApp.TriggerRepo, testApp.AccountRepo, testApp.EventRepo, nil)
	eventHandler := handler.NewEventHandler(eventService)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	lat, lon := 48.1173, -1.6778
	resolver := fakeGeoResolver{info: geoip.Info{
		CountryCode: "FR",
		City:        "Rennes",
		Latitude:    &lat,
		Longitude:   &lon,
	}}

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterRoute(http.MethodPost, "/triggers/:id/events",
		testApp.MockAuthRequired(), middleware.GeoIP(resolver), eventHandler.Create)

	req := testutil.NewPostRequest(t, "/triggers/"+trigger.ID.String()+"/events", dto.CreateEventRequest{
		Metadata: json.RawMessage(`{"page":"/home"}`),
	})
	resp := testApp.PerformRequestNoError(req)
	testutil.AssertStatus(t, http.StatusAccepted, resp)

	require.Len(t, buffer.events, 1)
	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(buffer.events[0].Metadata, &metadata))

	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.Equal(t, "Rennes", metadata["_geo_city"])
	assert.Equal(t, 48.1173, metadata["_geo_lat"])
	assert.Equal(t, -1.6778, metadata["_geo_lon"])
	assert.Equal(t, "/home", metadata["page"])
}

func TestEventHandler_GetGeo_InvalidTimeRangeReturns400(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.EventRepo.GetGeoStatsErr = port.ErrInvalidTimeRange

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/geo", eventHandler.GetGeo)

	resp := testApp.PerformRequestNoError(
		testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/geo?from=garbage"))
	testutil.AssertStatus(t, http.StatusBadRequest, resp)
	testutil.AssertErrorResponse(t, resp, "invalid_request")
}

func TestEventHandler_GetGeoPublic_InvalidTimeRangeReturns400(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.EventRepo.GetGeoStatsErr = port.ErrInvalidTimeRange

	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/geo", eventHandler.GetGeoPublic)

	resp := testApp.PerformRequestNoError(
		testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/geo?to=garbage"))
	testutil.AssertStatus(t, http.StatusBadRequest, resp)
	testutil.AssertErrorResponse(t, resp, "invalid_request")
}

// --- Events cursor (BEC-202) ---

func TestEventHandler_GetEvents_Cursor(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events", eventHandler.GetEvents)
	path := "/triggers/" + trigger.ID.String() + "/events?cursor="

	t.Run("time and id cursor reaches the repository", func(t *testing.T) {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(path + url.QueryEscape("2026-01-15T10:30:00.5Z|48213")))
		testutil.AssertStatus(t, http.StatusOK, resp)
		c := testApp.EventRepo.LastEventsQuery.Cursor
		require.NotNil(t, c)
		require.NotNil(t, c.ID)
		assert.Equal(t, int64(48213), *c.ID)
		assert.Equal(t, 500000000, c.Time.Nanosecond())
	})

	t.Run("legacy timestamp cursor has no id", func(t *testing.T) {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(path + url.QueryEscape("2026-01-15T10:30:00Z")))
		testutil.AssertStatus(t, http.StatusOK, resp)
		c := testApp.EventRepo.LastEventsQuery.Cursor
		require.NotNil(t, c)
		assert.Nil(t, c.ID)
	})

	for _, bad := range []string{"garbage", "2026-01-15T10:30:00Z|abc", "2026-01-15T10:30:00Z|"} {
		t.Run("rejects "+bad, func(t *testing.T) {
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest(path + url.QueryEscape(bad)))
			testutil.AssertStatus(t, http.StatusBadRequest, resp)
		})
	}

	t.Run("next_cursor is time|id", func(t *testing.T) {
		id := int64(9)
		testApp.EventRepo.EventsResult = &port.EventsResult{
			TriggerID:  trigger.ID,
			Events:     []*domain.Event{factory.NewEventBuilder().WithTriggerID(trigger.ID).Build()},
			NextCursor: &domain.EventCursor{Time: time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC), ID: &id},
			HasMore:    true,
		}
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events"))
		var body dto.EventsListResponse
		testutil.ParseJSONResponse(t, resp, &body)
		require.NotNil(t, body.NextCursor)
		assert.Equal(t, "2026-01-15T10:30:00Z|9", *body.NextCursor)
	})
}

func TestEventHandler_Ingest_CarriesTabClientIDForJWTOnly(t *testing.T) {
	const tabID = "tab-0123456789abcdef"
	ctx := context.Background()

	tests := []struct {
		name     string
		apiKey   bool
		header   string
		legacy   string // value of the pre-rename X-Becounted-Client-Id header
		batch    bool
		expected string
	}{
		{name: "single JWT with valid header", header: tabID, expected: tabID},
		{name: "JWT with only the legacy header", legacy: tabID, expected: tabID},
		{name: "batch JWT with only the legacy header", legacy: tabID, batch: true, expected: tabID},
		{name: "new header wins over the legacy one", header: tabID, legacy: "legacy-0123456789", expected: tabID},
		{name: "API key ignores the legacy header", apiKey: true, legacy: tabID, expected: ""},
		{name: "batch JWT with valid header", header: tabID, batch: true, expected: tabID},
		{name: "JWT without header", header: "", expected: ""},
		{name: "JWT with too short header", header: "abc", expected: ""},
		{name: "JWT with oversized header", header: strings.Repeat("a", 65), expected: ""},
		{name: "JWT with illegal characters", header: "tab id/with spaces", expected: ""},
		{name: "API key ignores the header", apiKey: true, header: tabID, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testApp := testutil.NewTestApp()
			buffer := &handlerTestBuffer{}
			eventService := service.NewEventService(buffer, testApp.TriggerRepo, testApp.AccountRepo, testApp.EventRepo, nil)
			eventHandler := handler.NewEventHandler(eventService)

			account := factory.ValidAccount()
			require.NoError(t, testApp.AccountRepo.Create(ctx, account))
			trigger := factory.ValidTrigger(account.ID)
			require.NoError(t, testApp.TriggerRepo.Create(ctx, trigger))

			if tt.apiKey {
				testApp.SetAPIKeyAuth(account.ID, []string{"trigger:hit:*"})
			} else {
				testApp.SetJWTAuth(account.ID)
			}
			testApp.RegisterRoute(http.MethodPost, "/triggers/:id/events", testApp.MockAuthRequired(), eventHandler.Create)
			testApp.RegisterRoute(http.MethodPost, "/triggers/:id/events/batch", testApp.MockAuthRequired(), eventHandler.CreateBatch)

			url := "/triggers/" + trigger.ID.String() + "/events"
			var req *http.Request
			if tt.batch {
				req = testutil.NewPostRequest(t, url+"/batch", dto.CreateBatchEventRequest{
					Events: []dto.CreateEventRequest{{Metadata: json.RawMessage(`{"a":1}`)}, {Metadata: json.RawMessage(`{"a":2}`)}},
				})
			} else {
				req = testutil.NewPostRequest(t, url, dto.CreateEventRequest{Metadata: json.RawMessage(`{"a":1}`)})
			}
			if tt.header != "" {
				req.Header.Set("X-Ostrakon-Client-Id", tt.header)
			}
			if tt.legacy != "" {
				req.Header.Set("X-Becounted-Client-Id", tt.legacy)
			}
			resp := testApp.PerformRequestNoError(req)
			testutil.AssertStatus(t, http.StatusAccepted, resp)

			require.NotEmpty(t, buffer.events)
			for _, e := range buffer.events {
				assert.Equal(t, tt.expected, e.SourceClientID)
			}
		})
	}
}

// failingBuffer refuses every event with a fixed error.
type failingBuffer struct{ err error }

func (b *failingBuffer) Push(*domain.Event) error { return b.err }
func (b *failingBuffer) BufferLen() int           { return 0 }

func TestEventHandler_Ingest_MapsBufferRefusalsTo503(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		batch bool
		code  string
	}{
		{name: "single buffer full", err: service.ErrBufferFull, code: "buffer_full"},
		{name: "single shutting down", err: service.ErrShuttingDown, code: "shutting_down"},
		{name: "batch buffer full", err: service.ErrBufferFull, batch: true, code: "buffer_full"},
		{name: "batch shutting down", err: service.ErrShuttingDown, batch: true, code: "shutting_down"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			testApp := testutil.NewTestApp()
			eventService := service.NewEventService(&failingBuffer{err: tt.err}, testApp.TriggerRepo, testApp.AccountRepo, testApp.EventRepo, nil)
			eventHandler := handler.NewEventHandler(eventService)

			account := factory.ValidAccount()
			require.NoError(t, testApp.AccountRepo.Create(ctx, account))
			trigger := factory.ValidTrigger(account.ID)
			require.NoError(t, testApp.TriggerRepo.Create(ctx, trigger))
			testApp.SetJWTAuth(account.ID)
			testApp.RegisterRoute(http.MethodPost, "/triggers/:id/events", testApp.MockAuthRequired(), eventHandler.Create)
			testApp.RegisterRoute(http.MethodPost, "/triggers/:id/events/batch", testApp.MockAuthRequired(), eventHandler.CreateBatch)

			url := "/triggers/" + trigger.ID.String() + "/events"
			var req *http.Request
			if tt.batch {
				req = testutil.NewPostRequest(t, url+"/batch", dto.CreateBatchEventRequest{
					Events: []dto.CreateEventRequest{{Metadata: json.RawMessage(`{"a":1}`)}},
				})
			} else {
				req = testutil.NewPostRequest(t, url, dto.CreateEventRequest{Metadata: json.RawMessage(`{"a":1}`)})
			}
			resp := testApp.PerformRequestNoError(req)
			testutil.AssertStatus(t, http.StatusServiceUnavailable, resp)
			testutil.AssertErrorResponse(t, resp, tt.code)
		})
	}
}

// BEC-312: GET /triggers/:id/stats?measure=sum:<key> sums the key, any bad measure
// is a 400 with a message.
func TestEventHandler_GetStats_Measure(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/stats", eventHandler.GetStats)
	base := "/triggers/" + trigger.ID.String() + "/stats"

	t.Run("count by default", func(t *testing.T) {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(base))
		testutil.AssertStatus(t, http.StatusOK, resp)
		assert.Empty(t, testApp.EventRepo.LastStatsQuery.SumKey)
		var body dto.StatsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Empty(t, body.Measure)
		assert.Nil(t, body.TotalValue)
	})

	t.Run("sum of a key", func(t *testing.T) {
		v, tv := 1.5, 4.0
		testApp.EventRepo.StatsResult = &port.StatsResult{
			TriggerID:  trigger.ID,
			Total:      2,
			TotalValue: &tv,
			Buckets:    []port.StatsBucket{{Time: "2026-01-01T00:00:00Z", Count: 2, Value: &v}},
		}
		defer func() { testApp.EventRepo.StatsResult = nil }()
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(base + "?measure=" + url.QueryEscape("sum:cost_usd")))
		testutil.AssertStatus(t, http.StatusOK, resp)
		assert.Equal(t, "cost_usd", testApp.EventRepo.LastStatsQuery.SumKey)
		var body dto.StatsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, "sum:cost_usd", body.Measure)
		require.NotNil(t, body.TotalValue)
		assert.Equal(t, 4.0, *body.TotalValue)
		require.Len(t, body.Buckets, 1)
		require.NotNil(t, body.Buckets[0].Value)
		assert.Equal(t, 1.5, *body.Buckets[0].Value)
	})

	t.Run("invalid measure", func(t *testing.T) {
		for _, measure := range []string{"sum:", "avg:cost_usd", "sum:x') OR 1=1; --" + strings.Repeat("a", 200)} {
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest(base + "?measure=" + url.QueryEscape(measure)))
			testutil.AssertStatus(t, http.StatusBadRequest, resp)
			var body dto.ErrorResponse
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
			assert.NotEmpty(t, body.Message)
		}
	})
}
