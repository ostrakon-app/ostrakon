package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/handler"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
	"github.com/hoka/becounted/internal/testing/testutil"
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
