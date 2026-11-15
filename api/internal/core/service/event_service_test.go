package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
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

	fields, _, err := svc.GetMetadataSchema(context.Background(), account.ID, trigger.ID)
	require.NoError(t, err)
	assert.Equal(t, []port.MetadataField{
		{Key: "_source_ip", Type: "string"},
		{Key: "page", Type: "string"},
	}, fields)
}
