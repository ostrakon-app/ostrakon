package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// eventMetadataWithSystemKeys is a metadata payload as stored at ingest time.
const eventMetadataWithSystemKeys = `{
	"_source_ip": "203.0.113.7",
	"_user_agent": "curl/8.0",
	"_geo_country": "FR",
	"_geo_city": "Rennes",
	"page": "/home"
}`

func setupEventService(triggerRepo *mock.MockTriggerRepository, accountRepo *mock.MockAccountRepository, eventRepo *mock.MockEventRepository) *EventService {
	return NewEventService(nil, triggerRepo, accountRepo, eventRepo, nil)
}

func unmarshalMetadata(t *testing.T, raw json.RawMessage) map[string]interface{} {
	t.Helper()
	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &metadata))
	return metadata
}

// --- GetEventsPublic ---

func TestEventService_GetEventsPublic_StripsSystemMetadata(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, accountRepo, eventRepo)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.EventsResult = &port.EventsResult{
		TriggerID: trigger.ID,
		Events: []*domain.Event{
			factory.NewEventBuilder().
				WithTriggerID(trigger.ID).
				WithMetadata(json.RawMessage(eventMetadataWithSystemKeys)).
				Build(),
		},
	}

	result, err := svc.GetEventsPublic(context.Background(), trigger.ID, "now-1h", "now", nil, "desc", 100, nil)
	require.NoError(t, err)
	require.Len(t, result.Events, 1)

	metadata := unmarshalMetadata(t, result.Events[0].Metadata)
	assert.Equal(t, map[string]interface{}{"page": "/home"}, metadata)

	// Repository-owned events must not be mutated by the sanitization
	original := unmarshalMetadata(t, eventRepo.EventsResult.Events[0].Metadata)
	assert.Equal(t, "203.0.113.7", original["_source_ip"])
}

// --- GetEvents (authenticated) ---

func TestEventService_GetEvents_KeepsSystemMetadata(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, accountRepo, eventRepo)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.EventsResult = &port.EventsResult{
		TriggerID: trigger.ID,
		Events: []*domain.Event{
			factory.NewEventBuilder().
				WithTriggerID(trigger.ID).
				WithMetadata(json.RawMessage(eventMetadataWithSystemKeys)).
				Build(),
		},
	}

	result, err := svc.GetEvents(context.Background(), account.ID, trigger.ID, "now-1h", "now", nil, "desc", 100, nil)
	require.NoError(t, err)
	require.Len(t, result.Events, 1)

	metadata := unmarshalMetadata(t, result.Events[0].Metadata)
	assert.Equal(t, "203.0.113.7", metadata["_source_ip"])
	assert.Equal(t, "curl/8.0", metadata["_user_agent"])
	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.Equal(t, "Rennes", metadata["_geo_city"])
	assert.Equal(t, "/home", metadata["page"])
}

// --- Public filter guard ---

func TestEventService_PublicEndpoints_RejectSystemMetadataFilter(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), eventRepo)

	filter := map[string]interface{}{"_source_ip": "203.0.113.7"}

	_, err := svc.GetEventsPublic(context.Background(), uuid.New(), "now-1h", "now", filter, "desc", 100, nil)
	assert.ErrorIs(t, err, ErrReservedMetadataFilter)

	_, err = svc.GetStatsPublic(context.Background(), uuid.New(), "now-1h", "now", "1m", filter)
	assert.ErrorIs(t, err, ErrReservedMetadataFilter)
}

func TestEventService_PublicEndpoints_AllowUserMetadataFilter(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), eventRepo)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	filter := map[string]interface{}{"page": "/home"}

	_, err := svc.GetEventsPublic(context.Background(), trigger.ID, "now-1h", "now", filter, "desc", 100, nil)
	require.NoError(t, err)
	assert.Equal(t, filter, eventRepo.LastEventsQuery.Filter)

	_, err = svc.GetStatsPublic(context.Background(), trigger.ID, "now-1h", "now", "1m", filter)
	require.NoError(t, err)
	assert.Equal(t, filter, eventRepo.LastStatsQuery.Filter)
}

// --- GetMetadataSchemaPublic ---

func TestEventService_GetMetadataSchemaPublic_DropsSystemFields(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), eventRepo)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.MetadataSchema = []port.MetadataField{
		{Key: "_source_ip", Type: "string"},
		{Key: "_user_agent", Type: "string"},
		{Key: "_geo_country", Type: "string"},
		{Key: "_geo_city", Type: "string"},
		{Key: "page", Type: "string"},
	}
	eventRepo.MetadataTotal = 42

	fields, total, err := svc.GetMetadataSchemaPublic(context.Background(), trigger.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []port.MetadataField{{Key: "page", Type: "string"}}, fields)
}

// --- GetMetadataSchema (authenticated) ---

func TestEventService_GetMetadataSchema_KeepsSystemFields(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, accountRepo, eventRepo)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.MetadataSchema = []port.MetadataField{
		{Key: "_source_ip", Type: "string"},
		{Key: "page", Type: "string"},
	}

	fields, _, _, err := svc.GetMetadataSchema(context.Background(), account.ID, trigger.ID)
	require.NoError(t, err)
	assert.Equal(t, []port.MetadataField{
		{Key: "_source_ip", Type: "string"},
		{Key: "page", Type: "string"},
	}, fields)
}

// --- GetGeo (authenticated) ---

func TestEventService_GetGeo_ForwardsQueryAndReturnsAggregates(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, accountRepo, eventRepo)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.GeoResult = &port.GeoStatsResult{
		Countries: map[string]int64{"FR": 12, "US": 3},
		Cities: []port.GeoCityCount{
			{Name: "Rennes", Lat: 48.1173, Lon: -1.6778, Count: 9},
		},
	}

	filter := map[string]interface{}{"page": "/home"}
	result, err := svc.GetGeo(context.Background(), account.ID, trigger.ID, "now-24h", "now", filter)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, int64(12), result.Countries["FR"])
	require.Len(t, result.Cities, 1)
	assert.Equal(t, "Rennes", result.Cities[0].Name)

	assert.Equal(t, trigger.ID, eventRepo.LastGeoQuery.TriggerIDs[0])
	assert.Equal(t, "now-24h", eventRepo.LastGeoQuery.From)
	assert.Equal(t, "/home", eventRepo.LastGeoQuery.Filter["page"])
}

func TestEventService_GetGeo_ForbiddenForNonOwner(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	svc := setupEventService(triggerRepo, accountRepo, mock.NewMockEventRepository())

	owner := seedAccount(accountRepo, domain.PlanFree)
	other := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(owner.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	_, err := svc.GetGeo(context.Background(), other.ID, trigger.ID, "now-24h", "now", nil)
	assert.ErrorIs(t, err, ErrTriggerForbidden)
}

func TestEventService_GetGeo_NotFound(t *testing.T) {
	svc := setupEventService(mock.NewMockTriggerRepository(), mock.NewMockAccountRepository(), mock.NewMockEventRepository())

	_, err := svc.GetGeo(context.Background(), uuid.New(), uuid.New(), "now-24h", "now", nil)
	assert.ErrorIs(t, err, ErrTriggerNotFound)
}

// --- GetGeoPublic ---

func TestEventService_GetGeoPublic_ReturnsAggregates(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), eventRepo)

	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.GeoResult = &port.GeoStatsResult{
		Countries: map[string]int64{"FR": 5},
		Cities:    []port.GeoCityCount{{Name: "Rennes", Lat: 48.1173, Lon: -1.6778, Count: 5}},
	}

	result, err := svc.GetGeoPublic(context.Background(), trigger.ID, "now-24h", "now", nil)
	require.NoError(t, err)
	assert.Equal(t, int64(5), result.Countries["FR"])
	assert.Equal(t, trigger.ID, eventRepo.LastGeoQuery.TriggerIDs[0])
}

func TestEventService_GetGeoPublic_RejectsSystemMetadataFilter(t *testing.T) {
	svc := setupEventService(mock.NewMockTriggerRepository(), mock.NewMockAccountRepository(), mock.NewMockEventRepository())

	for _, key := range []string{"_geo_country", "_geo_city", "_geo_lat", "_source_ip"} {
		t.Run(key, func(t *testing.T) {
			_, err := svc.GetGeoPublic(context.Background(), uuid.New(), "now-24h", "now", map[string]interface{}{key: "x"})
			assert.ErrorIs(t, err, ErrReservedMetadataFilter)
		})
	}
}

func TestEventService_GetGeoPublic_NotFoundForPrivateTrigger(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), mock.NewMockEventRepository())

	trigger := factory.ValidTrigger(uuid.New())
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	_, err := svc.GetGeoPublic(context.Background(), trigger.ID, "now-24h", "now", nil)
	assert.ErrorIs(t, err, ErrTriggerNotFound)
}

// --- Ingest geo enrichment ---

func TestEventService_Ingest_AttachesGeoCoordinatesFromOptions(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	buffer := newCapturingBuffer()
	svc := NewEventService(buffer, triggerRepo, accountRepo, eventRepo, nil)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	lat, lon := 48.1173, -1.6778
	err := svc.Ingest(context.Background(), account.ID, trigger.ID, json.RawMessage(`{"page":"/home"}`), domain.AuthTypeJWT, IngestOptions{
		SourceIP:   "203.0.113.7",
		GeoCountry: "FR",
		GeoCity:    "Rennes",
		GeoLat:     &lat,
		GeoLon:     &lon,
	})
	require.NoError(t, err)
	require.Len(t, buffer.events, 1)

	metadata := unmarshalMetadata(t, buffer.events[0].Metadata)
	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.Equal(t, "Rennes", metadata["_geo_city"])
	assert.Equal(t, 48.1173, metadata["_geo_lat"])
	assert.Equal(t, -1.6778, metadata["_geo_lon"])
}

func TestEventService_Ingest_OmitsCoordinatesWithoutCity(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	buffer := newCapturingBuffer()
	svc := NewEventService(buffer, triggerRepo, accountRepo, mock.NewMockEventRepository(), nil)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	err := svc.Ingest(context.Background(), account.ID, trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{
		SourceIP:   "203.0.113.7",
		GeoCountry: "FR", // country-only lookup: no city, no coordinates
	})
	require.NoError(t, err)
	require.Len(t, buffer.events, 1)

	metadata := unmarshalMetadata(t, buffer.events[0].Metadata)
	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.NotContains(t, metadata, "_geo_city")
	assert.NotContains(t, metadata, "_geo_lat")
	assert.NotContains(t, metadata, "_geo_lon")
}

// capturingBuffer is an IngestBuffer that records pushed events for assertions.
type capturingBuffer struct {
	events []*domain.Event
}

func newCapturingBuffer() *capturingBuffer {
	return &capturingBuffer{}
}

func (b *capturingBuffer) Push(event *domain.Event) error {
	b.events = append(b.events, event)
	return nil
}

func (b *capturingBuffer) BufferLen() int {
	return len(b.events)
}

func TestEventService_GetGeo_InvalidTimeRangeMapsToSentinel(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	eventRepo := mock.NewMockEventRepository()
	svc := setupEventService(triggerRepo, accountRepo, eventRepo)

	account := seedAccount(accountRepo, domain.PlanFree)
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	eventRepo.GetGeoStatsErr = port.ErrInvalidTimeRange

	_, err := svc.GetGeo(context.Background(), account.ID, trigger.ID, "garbage", "now", nil)
	assert.ErrorIs(t, err, ErrInvalidTimeRange)
}

// --- PrepareEventsExport ---

func TestEventService_PrepareEventsExport(t *testing.T) {
	ctx := context.Background()
	newSvc := func(t *testing.T) (*EventService, *mock.MockEventRepository, *domain.Trigger, uuid.UUID) {
		t.Helper()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		svc := setupEventService(triggerRepo, mock.NewMockAccountRepository(), eventRepo)
		owner := uuid.New()
		trigger := factory.ValidTrigger(owner)
		require.NoError(t, triggerRepo.Create(ctx, trigger))
		return svc, eventRepo, trigger, owner
	}

	t.Run("rejects a range over 31 days", func(t *testing.T) {
		svc, _, trigger, owner := newSvc(t)
		_, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "2026-01-01T00:00:00Z", "2026-02-02T00:00:00Z", nil)
		assert.ErrorIs(t, err, ErrExportRangeTooLarge)
	})

	t.Run("accepts exactly 31 days and relays absolute bounds", func(t *testing.T) {
		svc, eventRepo, trigger, owner := newSvc(t)
		export, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z", map[string]interface{}{"a": 1})
		require.NoError(t, err)
		require.NoError(t, export.Stream(ctx, func(*domain.Event) error { return nil }))
		assert.Equal(t, "2026-01-01T00:00:00Z", eventRepo.LastEventsQuery.From)
		assert.Equal(t, "2026-02-01T00:00:00Z", eventRepo.LastEventsQuery.To)
		assert.Equal(t, 1, eventRepo.LastEventsQuery.Filter["a"])
	})

	t.Run("rejects an inverted range", func(t *testing.T) {
		svc, _, trigger, owner := newSvc(t)
		_, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "2026-02-01T00:00:00Z", "2026-01-01T00:00:00Z", nil)
		assert.ErrorIs(t, err, ErrInvalidTimeRange)
	})

	t.Run("forbids an account without stats access", func(t *testing.T) {
		svc, _, trigger, _ := newSvc(t)
		_, err := svc.PrepareEventsExport(ctx, uuid.New(), trigger.ID, "now-1h", "now", nil)
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("unknown trigger", func(t *testing.T) {
		svc, _, _, owner := newSvc(t)
		_, err := svc.PrepareEventsExport(ctx, owner, uuid.New(), "now-1h", "now", nil)
		assert.ErrorIs(t, err, ErrTriggerNotFound)
	})

	t.Run("caps concurrent exports per account and frees the slot after Stream", func(t *testing.T) {
		svc, _, trigger, owner := newSvc(t)
		var held []*EventsExport
		for i := 0; i < MaxConcurrentExports; i++ {
			e, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "now-1h", "now", nil)
			require.NoError(t, err)
			held = append(held, e)
		}
		_, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "now-1h", "now", nil)
		assert.ErrorIs(t, err, ErrTooManyExports)

		require.NoError(t, held[0].Stream(ctx, func(*domain.Event) error { return nil }))
		held[1].Close()
		held[1].Close() // idempotent: must not free a slot twice
		e, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "now-1h", "now", nil)
		require.NoError(t, err)
		e.Close()
	})

	t.Run("a failing callback stops the stream and frees the slot", func(t *testing.T) {
		svc, eventRepo, trigger, owner := newSvc(t)
		eventRepo.EventsResult = &port.EventsResult{Events: []*domain.Event{
			factory.NewEventBuilder().WithTriggerID(trigger.ID).Build(),
			factory.NewEventBuilder().WithTriggerID(trigger.ID).Build(),
		}}
		export, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "now-1h", "now", nil)
		require.NoError(t, err)
		calls := 0
		err = export.Stream(ctx, func(*domain.Event) error { calls++; return assert.AnError })
		assert.ErrorIs(t, err, assert.AnError)
		assert.Equal(t, 1, calls)
		for i := 0; i < MaxConcurrentExports; i++ {
			e, err := svc.PrepareEventsExport(ctx, owner, trigger.ID, "now-1h", "now", nil)
			require.NoError(t, err)
			defer e.Close()
		}
	})
}
