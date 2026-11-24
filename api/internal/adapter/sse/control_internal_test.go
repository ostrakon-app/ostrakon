package sse

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

func newControlTestManager() *Manager {
	return NewManager(config.SSEConfig{
		MaxClients:        100,
		MaxClientsPerUser: 100,
		ClientBufferSize:  4,
	})
}

// TestSubscriber_HandleControlMessages covers the cross-instance side of stream
// control: the instance that did not handle the delete or the trigger change
// must apply it to its own clients.
func TestSubscriber_HandleControlMessages(t *testing.T) {
	mgr := newControlTestManager()
	sub := NewSubscriber(nil, mgr)

	accountID := uuid.New()
	triggerID := uuid.New()

	client := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))

	newTrigger := uuid.New()
	sub.handleMessage(&goredis.Message{
		Channel: controlSubscribeFmt + accountID.String() + ":" + newTrigger.String() + ":account:" + accountID.String(),
	})
	assert.Equal(t, 1, mgr.ClientCountForTrigger(newTrigger),
		"a subscribe control message must subscribe the account's streams")

	sub.handleMessage(&goredis.Message{
		Channel: controlUnsubscribeFmt + accountID.String() + ":" + newTrigger.String(),
	})
	assert.Equal(t, 0, mgr.ClientCountForTrigger(newTrigger),
		"an unsubscribe control message must drop the trigger")

	sub.handleMessage(&goredis.Message{Channel: controlCloseAccountFmt + accountID.String()})
	select {
	case <-client.Done():
	default:
		t.Fatal("a close control message must close the account's streams")
	}

	assert.NotPanics(t, func() {
		sub.handleMessage(&goredis.Message{Channel: controlSubscribeFmt + "not-a-uuid:also-not"})
		sub.handleMessage(&goredis.Message{Channel: controlCloseAccountFmt + "nope"})
		sub.handleMessage(&goredis.Message{Channel: controlCloseTenantFmt + "nope:still-nope"})
		sub.handleMessage(&goredis.Message{Channel: controlChannelPrefix + "unknown"})
	})
}

// TestSubscriber_HandleCloseTenant covers the cross-instance side of BEC-170:
// the instance that did not handle the membership removal must close the
// member's unscoped stream, which still holds the tenant's triggers, while
// leaving a stream scoped to another workspace open.
func TestSubscriber_HandleCloseTenant(t *testing.T) {
	mgr := newControlTestManager()
	sub := NewSubscriber(nil, mgr)

	accountID := uuid.New()
	tenantID := uuid.New()
	triggerID := uuid.New()

	unscoped := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	personal := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	personal.SetOwnerScope(domain.OwnerTypeAccount, accountID)
	require.NoError(t, mgr.RegisterClient(unscoped))
	require.NoError(t, mgr.RegisterClient(personal))

	sub.handleMessage(&goredis.Message{
		Channel: controlCloseTenantFmt + accountID.String() + ":" + tenantID.String(),
	})

	select {
	case <-unscoped.Done():
	default:
		t.Fatal("a close-tenant control message must close the member's unscoped stream")
	}
	select {
	case <-personal.Done():
		t.Fatal("a close-tenant control message must leave a personal-scoped stream open")
	default:
	}
	assert.Equal(t, 1, mgr.ClientCount(), "only the unscoped stream must be unregistered")
}

// TestPublisher_ControlMessagesReachTheSubscriber guards the channel format
// shared by the publisher and the subscriber.
func TestPublisher_ControlMessagesReachTheSubscriber(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	cfg := config.SSEConfig{
		MaxClients:        100,
		MaxClientsPerUser: 100,
		ClientBufferSize:  4,
	}
	publisher := NewPublisher(client, cfg)
	t.Cleanup(publisher.Shutdown)

	mgr := NewManager(cfg)
	sub := NewSubscriber(client, mgr)

	accountID := uuid.New()
	triggerID := uuid.New()
	sseClient := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(sseClient))

	pubsub := client.PSubscribe(context.Background(), controlChannelPrefix+"*")
	t.Cleanup(func() { _ = pubsub.Close() })
	_, err := pubsub.Receive(context.Background())
	require.NoError(t, err)

	require.NoError(t, publisher.PublishCloseAccountStreams(context.Background(), accountID))

	select {
	case msg := <-pubsub.Channel():
		sub.handleMessage(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("the control message was not published")
	}

	select {
	case <-sseClient.Done():
	default:
		t.Fatal("the published control message must close the account's streams")
	}
}

func TestClusterStreams_AppliesLocallyWithoutPublisher(t *testing.T) {
	mgr := newControlTestManager()
	streams := NewClusterStreams(mgr, nil)
	accountID := uuid.New()
	triggerID := uuid.New()

	client := NewClient(&accountID, nil, 4)
	require.NoError(t, mgr.RegisterClient(client))

	assert.Equal(t, 1, streams.SubscribeAccountToTrigger(accountID, triggerID, domain.OwnerTypeAccount, accountID))
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))

	assert.Equal(t, 1, streams.UnsubscribeAccountFromTrigger(accountID, triggerID))
	assert.Equal(t, 0, mgr.ClientCountForTrigger(triggerID))

	assert.Equal(t, 1, streams.CloseAccountStreams(accountID))
	select {
	case <-client.Done():
	default:
		t.Fatal("the stream must be closed")
	}
}

// TestParseSubscribeControl covers the control-channel wire format across a
// rolling deploy: the current four-field form and the pre-BEC-157 two-field
// form, which carries no owner and is treated as an unscoped account-level push.
func TestParseSubscribeControl(t *testing.T) {
	accountID := uuid.New()
	triggerID := uuid.New()
	tenantID := uuid.New()

	t.Run("four fields carry the owner", func(t *testing.T) {
		channel := controlSubscribeFmt + accountID.String() + ":" + triggerID.String() + ":tenant:" + tenantID.String()
		gotAccount, gotTrigger, ownerType, ownerID, err := parseSubscribeControl(channel)
		require.NoError(t, err)
		assert.Equal(t, accountID, gotAccount)
		assert.Equal(t, triggerID, gotTrigger)
		assert.Equal(t, domain.OwnerTypeTenant, ownerType)
		assert.Equal(t, tenantID, ownerID)
	})

	t.Run("legacy two fields are an unscoped account-level push", func(t *testing.T) {
		channel := controlSubscribeFmt + accountID.String() + ":" + triggerID.String()
		gotAccount, gotTrigger, ownerType, ownerID, err := parseSubscribeControl(channel)
		require.NoError(t, err)
		assert.Equal(t, accountID, gotAccount)
		assert.Equal(t, triggerID, gotTrigger)
		assert.Equal(t, domain.OwnerType(""), ownerType, "a legacy message carries no owner")
		assert.Equal(t, uuid.Nil, ownerID)
	})

	t.Run("malformed channels are rejected", func(t *testing.T) {
		for _, channel := range []string{
			controlSubscribeFmt + accountID.String() + ":" + triggerID.String() + ":tenant",
			controlSubscribeFmt + "not-a-uuid:" + triggerID.String(),
			controlSubscribeFmt + accountID.String() + ":not-a-uuid",
			controlSubscribeFmt + accountID.String() + ":" + triggerID.String() + ":tenant:not-a-uuid",
		} {
			_, _, _, _, err := parseSubscribeControl(channel)
			assert.Error(t, err, "channel %q must be rejected", channel)
		}
	})
}

// TestSubscriber_HandleSubscribeControl_LegacyTwoFields covers the rolling
// deploy path: a two-field subscribe message emitted by a pre-BEC-157 instance
// must subscribe the account's unscoped streams and leave scoped streams alone.
func TestSubscriber_HandleSubscribeControl_LegacyTwoFields(t *testing.T) {
	mgr := newControlTestManager()
	sub := NewSubscriber(nil, mgr)

	accountID := uuid.New()
	tenantID := uuid.New()
	triggerID := uuid.New()

	unscoped := NewClient(&accountID, nil, 4)
	scoped := NewClient(&accountID, nil, 4)
	scoped.SetOwnerScope(domain.OwnerTypeTenant, tenantID)
	require.NoError(t, mgr.RegisterClient(unscoped))
	require.NoError(t, mgr.RegisterClient(scoped))

	sub.handleMessage(&goredis.Message{
		Channel: controlSubscribeFmt + accountID.String() + ":" + triggerID.String(),
	})

	assert.Contains(t, unscoped.Triggers(), triggerID)
	assert.NotContains(t, scoped.Triggers(), triggerID,
		"a legacy message carries no owner, so scoped streams must not pick it up")
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))
}

// TestSubscriber_IgnoresMalformedControlMessages covers the rolling deploy
// tolerance: a message the parser cannot understand is logged and ignored, never
// a panic, and never a side effect on a live client.
func TestSubscriber_IgnoresMalformedControlMessages(t *testing.T) {
	mgr := newControlTestManager()
	sub := NewSubscriber(nil, mgr)

	accountID := uuid.New()
	triggerID := uuid.New()
	client := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))

	assert.NotPanics(t, func() {
		for _, channel := range []string{
			controlSubscribeFmt + "a:b:c",
			controlSubscribeFmt + "not-a-uuid:also-not",
			controlSubscribeFmt + uuid.New().String() + ":x:tenant:y",
			controlCloseTenantFmt + "nope:still-nope",
			controlCloseAccountFmt + "nope",
			controlChannelPrefix + "unknown",
		} {
			sub.handleMessage(&goredis.Message{Channel: channel})
		}
	})

	assert.Equal(t, 1, mgr.ClientCount(), "a malformed message must not unregister a live client")
	select {
	case <-client.Done():
		t.Fatal("a malformed message must not close a live client")
	default:
	}
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID),
		"a malformed message must not alter a live client's subscriptions")
}
