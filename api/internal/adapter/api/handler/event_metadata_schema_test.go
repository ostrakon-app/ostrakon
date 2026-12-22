package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// BEC-367: GET /triggers/:id/metadata gives field_stats per key, the shape of
// GET /events/schema (BEC-359), and never for a key the caller cannot see in fields.

type metadataSchemaBody struct {
	Fields              map[string]string               `json:"fields"`
	FieldStats          map[string]dto.ScopedFieldStats `json:"field_stats"`
	TotalEventsAnalyzed int64                           `json:"total_events_analyzed"`
}

var schemaWithStats = []port.MetadataField{
	{Key: "_source_ip", Type: "string", Present: 40, Distinct: 31},
	{Key: "id", Type: "string", Present: 1000, Distinct: port.MaxScopedDistinct, DistinctCapped: true},
	{Key: "plan", Type: "string", Present: 12, Distinct: 3},
}

func TestEventHandler_GetMetadataSchema_FieldStats(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)
	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/metadata", eventHandler.GetMetadataSchema)
	testApp.EventRepo.MetadataSchema = schemaWithStats
	testApp.EventRepo.MetadataTotal = 15234

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/metadata"))
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body metadataSchemaBody
	testutil.ParseJSONResponse(t, resp, &body)

	assert.Equal(t, map[string]string{"_source_ip": "string", "id": "string", "plan": "string"}, body.Fields, "fields unchanged")
	assert.Equal(t, int64(15234), body.TotalEventsAnalyzed)
	assert.Equal(t, map[string]dto.ScopedFieldStats{
		"_source_ip": {Present: 40, Distinct: 31},
		"id":         {Present: 1000, Distinct: 1000, DistinctCapped: true},
		"plan":       {Present: 12, Distinct: 3},
	}, body.FieldStats)
}

// OST-430: the public schema carries no field_stats.
func TestEventHandler_GetMetadataSchemaPublic_NoFieldStats(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)
	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/metadata", eventHandler.GetMetadataSchemaPublic)
	testApp.EventRepo.MetadataSchema = schemaWithStats

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/public/triggers/" + trigger.ID.String() + "/metadata"))
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body map[string]json.RawMessage
	testutil.ParseJSONResponse(t, resp, &body)

	assert.NotContains(t, body, "field_stats", "anonymous visitors do not learn the cardinality of the data")
	assert.JSONEq(t, `{"id":"string","plan":"string"}`, string(body["fields"]))
}
