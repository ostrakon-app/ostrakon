package sse_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/sse"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
)

func newTestManager() *sse.Manager {
	return sse.NewManager(config.SSEConfig{
		MaxClients:        10,
		MaxClientsPerUser: 10,
		ClientBufferSize:  4,
	})
}

// broadcastPayload serializes a BroadcastMessage carrying server-generated metadata.
func broadcastPayload(t *testing.T, triggerID uuid.UUID) []byte {
	t.Helper()

	event := &domain.Event{
		TriggerID: triggerID,
		Metadata: json.RawMessage(`{
			"_source_ip": "203.0.113.7",
			"_user_agent": "curl/8.0",
			"_geo_country": "FR",
			"page": "/home"
		}`),
	}

	payload, err := json.Marshal(domain.NewBroadcastMessage(event))
	require.NoError(t, err)
	return payload
}

func metadataOf(t *testing.T, payload []byte) map[string]interface{} {
	t.Helper()

	var msg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(payload, &msg))

	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(msg.Metadata, &metadata))
	return metadata
}

func TestManager_Distribute_StripsSystemMetadataForPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	ownerClient := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))
	require.NoError(t, mgr.RegisterClient(ownerClient))

	mgr.Distribute(triggerID, broadcastPayload(t, triggerID))

	assert.Equal(t, map[string]interface{}{"page": "/home"}, metadataOf(t, <-publicClient.Messages()))

	ownerMetadata := metadataOf(t, <-ownerClient.Messages())
	assert.Equal(t, "203.0.113.7", ownerMetadata["_source_ip"])
	assert.Equal(t, "curl/8.0", ownerMetadata["_user_agent"])
	assert.Equal(t, "FR", ownerMetadata["_geo_country"])
	assert.Equal(t, "/home", ownerMetadata["page"])
}

func TestManager_Distribute_ZeroTriggerClientReceivesNothing(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	// An account with no accessible triggers subscribes to nothing: the empty
	// subscription list must never be interpreted as "all triggers".
	client := sse.NewClient(&accountID, nil, 4)
	require.NoError(t, mgr.RegisterClient(client))

	mgr.Distribute(triggerID, broadcastPayload(t, triggerID))

	select {
	case payload := <-client.Messages():
		t.Fatalf("zero-trigger client received event for trigger %s: %s", triggerID, payload)
	default:
	}
}

func TestManager_Distribute_PublicZeroTriggerClientReceivesNothing(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()

	publicClient := sse.NewClient(nil, nil, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))

	mgr.Distribute(triggerID, broadcastPayload(t, triggerID))

	select {
	case payload := <-publicClient.Messages():
		t.Fatalf("zero-trigger public client received event for trigger %s: %s", triggerID, payload)
	default:
	}
}

func TestManager_Distribute_DeliversOnlyToSubscribedTrigger(t *testing.T) {
	mgr := newTestManager()
	ownTrigger := uuid.New()
	otherTrigger := uuid.New()
	accountID := uuid.New()

	client := sse.NewClient(&accountID, []uuid.UUID{ownTrigger}, 4)
	require.NoError(t, mgr.RegisterClient(client))

	mgr.Distribute(otherTrigger, broadcastPayload(t, otherTrigger))

	select {
	case payload := <-client.Messages():
		t.Fatalf("client received event for trigger %s it is not subscribed to", triggerIDOf(t, payload))
	default:
	}

	mgr.Distribute(ownTrigger, broadcastPayload(t, ownTrigger))

	select {
	case payload := <-client.Messages():
		assert.Equal(t, ownTrigger, triggerIDOf(t, payload))
	default:
		t.Fatal("client did not receive the event for its own trigger")
	}
}

func TestManager_Distribute_DropsUnsanitizablePayloadForPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	ownerClient := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))
	require.NoError(t, mgr.RegisterClient(ownerClient))

	mgr.Distribute(triggerID, []byte("not-json"))

	select {
	case payload := <-publicClient.Messages():
		t.Fatalf("public client received unsanitizable payload %q", payload)
	default:
	}

	select {
	case payload := <-ownerClient.Messages():
		assert.Equal(t, "not-json", string(payload))
	default:
		t.Fatal("authenticated client did not receive the raw payload")
	}
}

func TestManager_Distribute_DropsUnknownMessageTypesForPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	ownerClient := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))
	require.NoError(t, mgr.RegisterClient(ownerClient))

	unknown := domain.BroadcastMessage{
		ID:        uuid.New().String(),
		Type:      "mystery",
		TriggerID: triggerID,
		Metadata:  json.RawMessage(`{"_source_ip":"203.0.113.7"}`),
	}
	payload, err := json.Marshal(&unknown)
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	select {
	case got := <-publicClient.Messages():
		t.Fatalf("public client received unknown message type %q", got)
	default:
	}

	select {
	case got := <-ownerClient.Messages():
		assert.Equal(t, payload, got)
	default:
		t.Fatal("authenticated client did not receive the raw payload")
	}
}

func TestManager_Distribute_DeliversBatchMessagesToPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))

	batch := domain.NewBatchBroadcastMessage(triggerID, 3, time.Now(), &domain.EventSource{Type: domain.SourceTypePublic})
	payload, err := json.Marshal(batch)
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	select {
	case got := <-publicClient.Messages():
		var received domain.BatchBroadcastMessage
		require.NoError(t, json.Unmarshal(got, &received))
		assert.Equal(t, "batch_event", received.Type)
		assert.Equal(t, 3, received.EventCount)
		assert.Equal(t, triggerID, received.TriggerID)
	default:
		t.Fatal("public client did not receive the batch message")
	}
}

func TestManager_Distribute_StripsSourceAccountIDForPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	ownerClient := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))
	require.NoError(t, mgr.RegisterClient(ownerClient))

	event := &domain.Event{
		TriggerID:       triggerID,
		Metadata:        json.RawMessage(`{"page":"/home"}`),
		SourceAccountID: &accountID,
		SourceAuthType:  domain.AuthTypeJWT,
	}
	payload, err := json.Marshal(domain.NewBroadcastMessage(event))
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	publicPayload := <-publicClient.Messages()
	assert.NotContains(t, string(publicPayload), "account_id")
	assert.NotContains(t, string(publicPayload), "auth_type")
	var publicMsg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(publicPayload, &publicMsg))
	assert.Equal(t, domain.SourceTypePublic, publicMsg.Source.Type)
	assert.Nil(t, publicMsg.Source.AccountID)
	assert.Empty(t, publicMsg.Source.AuthType)

	var ownerMsg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(<-ownerClient.Messages(), &ownerMsg))
	require.NotNil(t, ownerMsg.Source.AccountID)
	assert.Equal(t, accountID, *ownerMsg.Source.AccountID)
}

func TestManager_Distribute_StripsBatchSourceAccountIDForPublicClients(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	ownerClient := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(publicClient))
	require.NoError(t, mgr.RegisterClient(ownerClient))

	batch := domain.NewBatchBroadcastMessage(triggerID, 3, time.Now(), &domain.EventSource{
		Type:      domain.SourceTypeAuthenticated,
		AccountID: &accountID,
		AuthType:  domain.AuthTypeJWT,
	})
	payload, err := json.Marshal(batch)
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	publicPayload := <-publicClient.Messages()
	assert.NotContains(t, string(publicPayload), "account_id")
	assert.NotContains(t, string(publicPayload), "auth_type")
	var publicMsg domain.BatchBroadcastMessage
	require.NoError(t, json.Unmarshal(publicPayload, &publicMsg))
	require.NotNil(t, publicMsg.Source)
	assert.Equal(t, domain.SourceTypePublic, publicMsg.Source.Type)
	assert.Nil(t, publicMsg.Source.AccountID)
	assert.Empty(t, publicMsg.Source.AuthType)

	var ownerMsg domain.BatchBroadcastMessage
	require.NoError(t, json.Unmarshal(<-ownerClient.Messages(), &ownerMsg))
	require.NotNil(t, ownerMsg.Source)
	require.NotNil(t, ownerMsg.Source.AccountID)
	assert.Equal(t, accountID, *ownerMsg.Source.AccountID)
}

func triggerIDOf(t *testing.T, payload []byte) uuid.UUID {
	t.Helper()

	var msg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(payload, &msg))
	return msg.TriggerID
}
