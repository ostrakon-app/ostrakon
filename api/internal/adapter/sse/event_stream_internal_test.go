package sse

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func TestEventLimiter_RefusesAboveTheRateAndRefills(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	l := newEventLimiter(3, clock.Now)

	for i := 0; i < 3; i++ {
		ok, _ := l.allow()
		require.True(t, ok, "burst of %d", i)
	}
	ok, _ := l.allow()
	assert.False(t, ok)

	clock.Advance(time.Second)
	ok, _ = l.allow()
	assert.True(t, ok, "tokens refill with time")
}

func TestEventLimiter_ReportsSustainedOverCap(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	l := newEventLimiter(1, clock.Now)
	l.allow()

	for elapsed := time.Duration(0); elapsed < eventOverCapGrace; elapsed += 500 * time.Millisecond {
		_, sustained := l.allow()
		assert.False(t, sustained, "still within the grace at %s", elapsed)
		clock.Advance(500 * time.Millisecond)
		l.tokens = 0 // keep the consumer over the cap
	}
	_, sustained := l.allow()
	assert.True(t, sustained)
}

func TestEventLimiter_QuietGapEndsTheEpisode(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	l := newEventLimiter(1, clock.Now)
	l.allow()
	l.allow() // refused: episode starts

	clock.Advance(eventOverCapGrace)
	l.tokens = 0
	_, sustained := l.allow()
	assert.False(t, sustained, "a refusal after a quiet gap starts a new episode")
}

func TestClient_SendEventClosesAClientStayingOverTheCap(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	c := NewClient(nil, nil, 1000)
	c.SetEventMode(1)
	c.limiter = newEventLimiter(1, clock.Now)

	require.True(t, c.SendEvent([]byte("a")))
	for i := 0; i < 70; i++ {
		clock.Advance(500 * time.Millisecond)
		c.limiter.tokens = 0
		assert.False(t, c.SendEvent([]byte("b")))
	}

	select {
	case <-c.Done():
	default:
		t.Fatal("client over the cap for longer than the grace must be closed")
	}
	assert.EqualValues(t, 61, c.TakeEventDropped(), "refused until the 30s grace ran out, then closed")
	assert.EqualValues(t, 0, c.TakeEventDropped(), "the counter resets")
}

// Memory stays bounded by the client buffer however fast events arrive.
func TestClient_SendEventBufferStaysBounded(t *testing.T) {
	c := NewClient(nil, nil, 4)
	c.SetEventMode(1_000_000)

	accepted := 0
	for i := 0; i < 500; i++ {
		if c.SendEvent([]byte("x")) {
			accepted++
		}
	}

	assert.Equal(t, 4, accepted)
	assert.Equal(t, 4, len(c.Messages()))
	assert.EqualValues(t, 496, c.TakeEventDropped())
}

func eventPayload(t *testing.T, e *domain.Event) []byte {
	t.Helper()
	data, err := json.Marshal(domain.NewBroadcastMessage(e))
	require.NoError(t, err)
	return data
}

func TestManager_EventInterestFollowsEventClients(t *testing.T) {
	m := NewManager(config.SSEConfig{MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 4})
	trigger := uuid.New()

	batch := NewClient(nil, []uuid.UUID{trigger}, 4)
	require.NoError(t, m.RegisterClient(batch))
	assert.False(t, m.HasEventSubscribers(trigger), "a batch client is no interest")
	select {
	case <-m.EventInterestChanged():
		t.Fatal("a batch client must not signal")
	default:
	}

	account := uuid.New()
	ev := NewClient(&account, []uuid.UUID{trigger}, 4)
	ev.SetEventMode(10)
	require.NoError(t, m.RegisterClient(ev))
	assert.True(t, m.HasEventSubscribers(trigger))
	assert.Equal(t, []uuid.UUID{trigger}, m.EventInterestTriggers())
	<-m.EventInterestChanged()

	m.UnregisterClient(ev.ID())
	assert.False(t, m.HasEventSubscribers(trigger))
	assert.Empty(t, m.EventInterestTriggers())
	<-m.EventInterestChanged()
}

func TestManager_EventInterestFollowsSubscriptionUpdates(t *testing.T) {
	m := NewManager(config.SSEConfig{MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 4})
	account := uuid.New()
	ev := NewClient(&account, nil, 4)
	ev.SetEventMode(10)
	require.NoError(t, m.RegisterClient(ev))

	trigger := uuid.New()
	m.SubscribeAccountToTrigger(account, trigger, domain.OwnerTypeAccount, account)
	assert.True(t, m.HasEventSubscribers(trigger))

	m.UnsubscribeAccountFromTrigger(account, trigger)
	assert.False(t, m.HasEventSubscribers(trigger))
}

func TestLocalPublisher_PerEventOnlyWhenSomeoneFollows(t *testing.T) {
	m := NewManager(config.SSEConfig{MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 8})
	pub := NewLocalPublisher(m)
	trigger := uuid.New()
	event := &domain.Event{Time: time.Now(), TriggerID: trigger, Metadata: json.RawMessage(`{"k":"v"}`)}

	account := uuid.New()
	ev := NewClient(&account, []uuid.UUID{trigger}, 8)
	ev.SetEventMode(10)
	batch := NewClient(&account, []uuid.UUID{trigger}, 8)
	require.NoError(t, m.RegisterClient(batch))

	// Nobody follows per event yet: only the aggregated message goes out.
	require.NoError(t, pub.PublishBatchAggregated(context.Background(), []*domain.Event{event}))
	assert.Equal(t, 1, len(batch.Messages()))
	assert.Equal(t, 0, len(ev.Messages()))

	require.NoError(t, m.RegisterClient(ev))
	require.NoError(t, pub.PublishBatchAggregated(context.Background(), []*domain.Event{event}))
	assert.Equal(t, 2, len(batch.Messages()), "the batch client still gets exactly one batch message per flush")
	require.Equal(t, 1, len(ev.Messages()))

	var msg struct {
		Type     string          `json:"type"`
		Metadata json.RawMessage `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal(<-ev.Messages(), &msg))
	assert.Equal(t, "event", msg.Type)
	assert.JSONEq(t, `{"k":"v"}`, string(msg.Metadata))
}

// redisHarness wires a Publisher and a Subscriber to a miniredis, as one instance.
func redisHarness(t *testing.T, mr *miniredis.Miniredis) (*Manager, *Publisher, *goredis.Client) {
	t.Helper()
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	cfg := config.SSEConfig{MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 8, BatchSize: 10}
	m := NewManager(cfg)
	sub := NewSubscriber(client, m)
	require.NoError(t, sub.Start())
	t.Cleanup(func() { _ = sub.Stop() })
	return m, NewPublisher(client, cfg), client
}

func numSub(t *testing.T, client *goredis.Client, trigger uuid.UUID) int64 {
	t.Helper()
	counts, err := client.PubSubNumSub(context.Background(), channelRawTriggerFmt+trigger.String()).Result()
	require.NoError(t, err)
	return counts[channelRawTriggerFmt+trigger.String()]
}

func TestRedis_PerEventChannelIsSubscribedOnlyWhileAClientFollows(t *testing.T) {
	mr := miniredis.RunT(t)
	m, pub, client := redisHarness(t, mr)
	trigger := uuid.New()
	account := uuid.New()

	assert.EqualValues(t, 0, numSub(t, client, trigger), "no per-event client, no subscription")

	ev := NewClient(&account, []uuid.UUID{trigger}, 8)
	ev.SetEventMode(10)
	require.NoError(t, m.RegisterClient(ev))
	require.Eventually(t, func() bool { return numSub(t, client, trigger) == 1 }, 2*time.Second, 10*time.Millisecond)

	event := &domain.Event{Time: time.Now(), TriggerID: trigger, Metadata: json.RawMessage(`{"marker":"m-1"}`)}
	require.NoError(t, pub.PublishBatchAggregated(context.Background(), []*domain.Event{event}))
	select {
	case msg := <-ev.Messages():
		assert.Contains(t, string(msg), `"marker":"m-1"`)
		assert.Contains(t, string(msg), `"type":"event"`)
	case <-time.After(2 * time.Second):
		t.Fatal("per-event client got nothing through Redis")
	}

	m.UnregisterClient(ev.ID())
	require.Eventually(t, func() bool { return numSub(t, client, trigger) == 0 }, 2*time.Second, 10*time.Millisecond)
}

// Metadata never goes on Redis pub/sub while nobody follows the trigger per event.
func TestRedis_NoPerEventPublishWithoutListener(t *testing.T) {
	mr := miniredis.RunT(t)
	_, pub, client := redisHarness(t, mr)
	trigger := uuid.New()

	// A pattern listener sees every PUBLISH on the raw channels, subscribed or not.
	spy := client.PSubscribe(context.Background(), "sse:rawevents:*")
	t.Cleanup(func() { _ = spy.Close() })
	_, err := spy.Receive(context.Background())
	require.NoError(t, err)

	event := &domain.Event{Time: time.Now(), TriggerID: trigger, Metadata: json.RawMessage(`{"marker":"secret"}`)}
	require.NoError(t, pub.PublishBatchAggregated(context.Background(), []*domain.Event{event}))

	select {
	case msg := <-spy.Channel():
		t.Fatalf("published a per-event message without a listener: %s", msg.Payload)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRedis_PerEventMessagesDoNotReachBatchClients(t *testing.T) {
	mr := miniredis.RunT(t)
	m, _, client := redisHarness(t, mr)
	trigger := uuid.New()

	batch := NewClient(nil, []uuid.UUID{trigger}, 8)
	require.NoError(t, m.RegisterClient(batch))
	account := uuid.New()
	ev := NewClient(&account, []uuid.UUID{trigger}, 8)
	ev.SetEventMode(10)
	require.NoError(t, m.RegisterClient(ev))
	require.Eventually(t, func() bool { return numSub(t, client, trigger) == 1 }, 2*time.Second, 10*time.Millisecond)

	e := &domain.Event{Time: time.Now(), TriggerID: trigger, Metadata: json.RawMessage(`{}`)}
	require.NoError(t, client.Publish(context.Background(), channelRawTriggerFmt+trigger.String(), eventPayload(t, e)).Err())

	require.Eventually(t, func() bool { return len(ev.Messages()) == 1 }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, 0, len(batch.Messages()))
}
