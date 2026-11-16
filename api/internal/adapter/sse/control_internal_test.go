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

	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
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
