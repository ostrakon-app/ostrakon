package sse_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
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
		SourceClientID:  "tab-0123456789",
	}
	payload, err := json.Marshal(domain.NewBroadcastMessage(event))
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	publicPayload := <-publicClient.Messages()
	assert.NotContains(t, string(publicPayload), "account_id")
	assert.NotContains(t, string(publicPayload), "auth_type")
	assert.NotContains(t, string(publicPayload), "client_id")
	var publicMsg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(publicPayload, &publicMsg))
	assert.Equal(t, domain.SourceTypePublic, publicMsg.Source.Type)
	assert.Nil(t, publicMsg.Source.AccountID)
	assert.Empty(t, publicMsg.Source.AuthType)

	var ownerMsg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(<-ownerClient.Messages(), &ownerMsg))
	require.NotNil(t, ownerMsg.Source.AccountID)
	assert.Equal(t, accountID, *ownerMsg.Source.AccountID)
	assert.Equal(t, "tab-0123456789", ownerMsg.Source.ClientID)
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
		ClientID:  "tab-0123456789",
	})
	payload, err := json.Marshal(batch)
	require.NoError(t, err)

	mgr.Distribute(triggerID, payload)

	publicPayload := <-publicClient.Messages()
	assert.NotContains(t, string(publicPayload), "account_id")
	assert.NotContains(t, string(publicPayload), "auth_type")
	assert.NotContains(t, string(publicPayload), "client_id")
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
	assert.Equal(t, "tab-0123456789", ownerMsg.Source.ClientID)
}

// TestManager_Distribute_AfterShutdownDoesNotPanic covers the send-on-closed
// channel bug: Shutdown used to close the message channel, so the next
// Distribute panicked on a send to a closed channel.
func TestManager_Distribute_AfterShutdownDoesNotPanic(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	client := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))
	payload := broadcastPayload(t, triggerID)

	require.NoError(t, mgr.Shutdown(context.Background()))

	assert.NotPanics(t, func() {
		mgr.Distribute(triggerID, payload)
	})
}

// TestManager_Shutdown_ConcurrentWithDistributeDoesNotPanic runs the shutdown
// against active distributors. A panic in any goroutine fails the test binary.
func TestManager_Shutdown_ConcurrentWithDistributeDoesNotPanic(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	client := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))
	payload := broadcastPayload(t, triggerID)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 2000; j++ {
				mgr.Distribute(triggerID, payload)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		_ = mgr.Shutdown(context.Background())
	}()

	close(start)
	wg.Wait()
}

// TestManager_SubscribeAccountToTrigger covers BEC-118: a stream that connected
// before the trigger existed must receive its events without reconnecting.
func TestManager_SubscribeAccountToTrigger(t *testing.T) {
	mgr := newTestManager()
	newTrigger := uuid.New()
	accountID, otherAccountID := uuid.New(), uuid.New()

	// Both clients connected while the account had no trigger: they subscribe
	// to nothing.
	client := sse.NewClient(&accountID, nil, 4)
	otherClient := sse.NewClient(&otherAccountID, nil, 4)
	require.NoError(t, mgr.RegisterClient(client))
	require.NoError(t, mgr.RegisterClient(otherClient))

	payload := broadcastPayload(t, newTrigger)

	mgr.Distribute(newTrigger, payload)
	select {
	case <-client.Messages():
		t.Fatal("client received an event before being subscribed to the trigger")
	default:
	}

	assert.Equal(t, 1, mgr.SubscribeAccountToTrigger(accountID, newTrigger, domain.OwnerTypeAccount, accountID))
	assert.Equal(t, 1, mgr.ClientCountForTrigger(newTrigger))

	mgr.Distribute(newTrigger, payload)
	select {
	case got := <-client.Messages():
		assert.Equal(t, newTrigger, triggerIDOf(t, got))
	default:
		t.Fatal("the subscribed client did not receive the new trigger's event")
	}

	select {
	case <-otherClient.Messages():
		t.Fatal("another account's stream must not be subscribed")
	default:
	}
}

func TestManager_UnsubscribeAccountFromTrigger(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	accountID := uuid.New()

	client := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))
	require.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))

	assert.Equal(t, 1, mgr.UnsubscribeAccountFromTrigger(accountID, triggerID))
	assert.Equal(t, 0, mgr.ClientCountForTrigger(triggerID))

	mgr.Distribute(triggerID, broadcastPayload(t, triggerID))
	select {
	case got := <-client.Messages():
		t.Fatalf("client received an event for the unsubscribed trigger: %s", got)
	default:
	}
}

// TestManager_SubscribeAccountToTrigger_ScopedStreamsFollowTheirOwner covers
// BEC-157: a workspace-scoped stream must pick up a trigger created in its
// workspace and skip a trigger from another workspace, while the unscoped
// stream follows every trigger.
func TestManager_SubscribeAccountToTrigger_ScopedStreamsFollowTheirOwner(t *testing.T) {
	mgr := newTestManager()
	accountID := uuid.New()
	tenantA, tenantB := uuid.New(), uuid.New()

	scopedA := sse.NewClient(&accountID, nil, 4)
	scopedA.SetOwnerScope(domain.OwnerTypeTenant, tenantA)
	scopedB := sse.NewClient(&accountID, nil, 4)
	scopedB.SetOwnerScope(domain.OwnerTypeTenant, tenantB)
	unscoped := sse.NewClient(&accountID, nil, 4)
	require.NoError(t, mgr.RegisterClient(scopedA))
	require.NoError(t, mgr.RegisterClient(scopedB))
	require.NoError(t, mgr.RegisterClient(unscoped))

	// A trigger created in tenant A reaches the tenant-A stream and the
	// unscoped stream, but not the tenant-B stream.
	triggerA := uuid.New()
	assert.Equal(t, 2, mgr.SubscribeAccountToTrigger(accountID, triggerA, domain.OwnerTypeTenant, tenantA))
	assert.Contains(t, scopedA.Triggers(), triggerA)
	assert.Contains(t, unscoped.Triggers(), triggerA)
	assert.NotContains(t, scopedB.Triggers(), triggerA)

	mgr.Distribute(triggerA, broadcastPayload(t, triggerA))
	select {
	case got := <-scopedA.Messages():
		assert.Equal(t, triggerA, triggerIDOf(t, got))
	default:
		t.Fatal("the tenant-A scoped stream must receive the tenant-A trigger's event")
	}
	select {
	case got := <-unscoped.Messages():
		assert.Equal(t, triggerA, triggerIDOf(t, got))
	default:
		t.Fatal("the unscoped stream must receive the tenant-A trigger's event")
	}
	select {
	case got := <-scopedB.Messages():
		t.Fatalf("the tenant-B scoped stream must not receive the tenant-A trigger's event: %s", got)
	default:
	}

	// A personal trigger reaches the unscoped stream only.
	personal := uuid.New()
	assert.Equal(t, 1, mgr.SubscribeAccountToTrigger(accountID, personal, domain.OwnerTypeAccount, accountID))
	assert.Contains(t, unscoped.Triggers(), personal)
	assert.NotContains(t, scopedA.Triggers(), personal)
	assert.NotContains(t, scopedB.Triggers(), personal)
}

func TestManager_UnsubscribeAccountFromTrigger_SkipsScopedClients(t *testing.T) {
	mgr := newTestManager()
	accountID := uuid.New()
	triggerID := uuid.New()

	scoped := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	scoped.SetOwnerScope(domain.OwnerTypeTenant, uuid.New())
	unscoped := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(scoped))
	require.NoError(t, mgr.RegisterClient(unscoped))
	require.Equal(t, 2, mgr.ClientCountForTrigger(triggerID))

	assert.Equal(t, 1, mgr.UnsubscribeAccountFromTrigger(accountID, triggerID))
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))
	assert.Contains(t, scoped.Triggers(), triggerID)
	assert.NotContains(t, unscoped.Triggers(), triggerID)
}

// TestManager_RefreshClientSubscriptions covers the connect-time race: the
// subscription set is resolved before the client is registered, so it is
// re-applied once the client exists.
func TestManager_RefreshClientSubscriptions(t *testing.T) {
	mgr := newTestManager()
	accountID := uuid.New()
	triggerID := uuid.New()

	client := sse.NewClient(&accountID, nil, 4)
	require.NoError(t, mgr.RegisterClient(client))

	assert.True(t, mgr.RefreshClientSubscriptions(client.ID(), []uuid.UUID{triggerID}))
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))

	mgr.Distribute(triggerID, broadcastPayload(t, triggerID))
	select {
	case got := <-client.Messages():
		assert.Equal(t, triggerID, triggerIDOf(t, got))
	default:
		t.Fatal("the refreshed subscription did not receive the event")
	}

	// A trigger the refresh drops must stop receiving events.
	otherTrigger := uuid.New()
	assert.True(t, mgr.RefreshClientSubscriptions(client.ID(), []uuid.UUID{otherTrigger}))
	assert.Equal(t, 0, mgr.ClientCountForTrigger(triggerID))
	assert.Equal(t, 1, mgr.ClientCountForTrigger(otherTrigger))

	assert.False(t, mgr.RefreshClientSubscriptions("unknown-client", nil),
		"a disconnected client must not be resurrected")
}

// TestManager_ConcurrentSubscriptionUpdatesAndRegistration exercises the
// triggersMu serialization: a subscription update racing a registration or an
// unregistration must not leave a subscriber behind.
func TestManager_ConcurrentSubscriptionUpdatesAndRegistration(t *testing.T) {
	mgr := sse.NewManager(config.SSEConfig{
		MaxClients:        1000,
		MaxClientsPerUser: 1000,
		ClientBufferSize:  4,
	})
	accountID := uuid.New()
	triggerID := uuid.New()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			client := sse.NewClient(&accountID, nil, 4)
			if err := mgr.RegisterClient(client); err != nil {
				return
			}
			mgr.SubscribeAccountToTrigger(accountID, triggerID, domain.OwnerTypeAccount, accountID)
			mgr.UnsubscribeAccountFromTrigger(accountID, triggerID)
			mgr.UnregisterClient(client.ID())
		}()
	}
	wg.Wait()

	assert.Equal(t, 0, mgr.ClientCount())
	assert.Equal(t, 0, mgr.ClientCountForTrigger(triggerID),
		"no subscriber may be left behind after every stream unregistered")
}

func TestManager_CloseAccountStreams(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	target, other := uuid.New(), uuid.New()

	targetClient := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	otherClient := sse.NewClient(&other, []uuid.UUID{triggerID}, 4)
	publicClient := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(targetClient))
	require.NoError(t, mgr.RegisterClient(otherClient))
	require.NoError(t, mgr.RegisterClient(publicClient))

	assert.Equal(t, 1, mgr.CloseAccountStreams(target))

	select {
	case <-targetClient.Done():
	default:
		t.Fatal("the account's stream must be closed")
	}
	assertStreamOpen(t, otherClient)
	assertStreamOpen(t, publicClient)

	assert.Equal(t, 2, mgr.ClientCount(), "the closed stream must be unregistered")
	assert.Equal(t, 2, mgr.ClientCountForTrigger(triggerID))
	assert.Equal(t, 0, mgr.CloseAccountStreams(target), "closing twice must not report the stream again")
}

func TestManager_CloseTenantStreams(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	target, other := uuid.New(), uuid.New()
	tenantA, tenantB := uuid.New(), uuid.New()

	scopedA := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	scopedA.SetOwnerScope(domain.OwnerTypeTenant, tenantA)
	scopedOtherTenant := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	scopedOtherTenant.SetOwnerScope(domain.OwnerTypeTenant, tenantB)
	personal := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	personal.SetOwnerScope(domain.OwnerTypeAccount, target)
	otherAccount := sse.NewClient(&other, []uuid.UUID{triggerID}, 4)
	otherAccount.SetOwnerScope(domain.OwnerTypeTenant, tenantA)
	require.NoError(t, mgr.RegisterClient(scopedA))
	require.NoError(t, mgr.RegisterClient(scopedOtherTenant))
	require.NoError(t, mgr.RegisterClient(personal))
	require.NoError(t, mgr.RegisterClient(otherAccount))

	assert.Equal(t, 1, mgr.CloseTenantStreams(target, tenantA))

	select {
	case <-scopedA.Done():
	default:
		t.Fatal("the account's tenant-A stream must be closed")
	}
	assertStreamOpen(t, scopedOtherTenant)
	assertStreamOpen(t, personal)
	assertStreamOpen(t, otherAccount)

	assert.Equal(t, 3, mgr.ClientCount(), "only the matching tenant stream must be unregistered")
	assert.Equal(t, 0, mgr.CloseTenantStreams(target, tenantA), "closing twice must not report the stream again")
}

// TestManager_CloseTenantStreams_ClosesUnscopedStreams covers BEC-170: an
// unscoped stream resolved its subscription set at connect and still holds the
// tenant's triggers, so it must be closed when the membership ends. Streams
// scoped to another workspace and other accounts' streams stay open.
func TestManager_CloseTenantStreams_ClosesUnscopedStreams(t *testing.T) {
	mgr := newTestManager()
	triggerID := uuid.New()
	target, other := uuid.New(), uuid.New()
	tenantA := uuid.New()

	unscoped := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	personal := sse.NewClient(&target, []uuid.UUID{triggerID}, 4)
	personal.SetOwnerScope(domain.OwnerTypeAccount, target)
	otherUnscoped := sse.NewClient(&other, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(unscoped))
	require.NoError(t, mgr.RegisterClient(personal))
	require.NoError(t, mgr.RegisterClient(otherUnscoped))

	assert.Equal(t, 1, mgr.CloseTenantStreams(target, tenantA))

	select {
	case <-unscoped.Done():
	default:
		t.Fatal("the removed member's unscoped stream must be closed")
	}
	assertStreamOpen(t, personal)
	assertStreamOpen(t, otherUnscoped)

	assert.Equal(t, 2, mgr.ClientCount(), "only the removed member's unscoped stream must be unregistered")
}

func assertStreamOpen(t *testing.T, client *sse.Client) {
	t.Helper()

	select {
	case <-client.Done():
		t.Fatal("stream must stay open")
	default:
	}
}

func triggerIDOf(t *testing.T, payload []byte) uuid.UUID {
	t.Helper()

	var msg domain.BroadcastMessage
	require.NoError(t, json.Unmarshal(payload, &msg))
	return msg.TriggerID
}
