package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

const (
	channelPrefix     = "sse:events:"
	channelTriggerFmt = channelPrefix + "trigger:"

	// channelRawTriggerFmt carries the individual events of a trigger for the
	// per-event streams (?mode=events). Unlike the aggregated channel, an
	// instance subscribes to it only while it has a per-event client for the
	// trigger, and the publisher only publishes to it while some instance is
	// subscribed. It is deliberately outside the sse:events: pattern.
	channelRawTriggerFmt = "sse:rawevents:trigger:"

	// Control channels carry stream management commands instead of events. The
	// payload is empty: the channel itself carries the command.
	controlChannelPrefix   = "sse:control:"
	controlCloseAccountFmt = controlChannelPrefix + "close-account:"
	controlCloseTenantFmt  = controlChannelPrefix + "close-tenant:"
	controlSubscribeFmt    = controlChannelPrefix + "subscribe:"
	controlUnsubscribeFmt  = controlChannelPrefix + "unsubscribe:"
	// unsubscribe-trigger carries {trigger}:{owner-type}:{owner-id}, the new owner
	// of a trigger that changed hands. Its colon after "unsubscribe" keeps it
	// distinct from the account-level unsubscribe prefix above.
	controlUnsubscribeTriggerFmt = controlChannelPrefix + "unsubscribe-trigger:"
)

// Publisher publishes events to Redis Pub/Sub for cross-instance distribution
type Publisher struct {
	redis    *redis.Client
	config   config.SSEConfig
	degraded bool
	mu       sync.RWMutex

	// Batching
	batchMu     sync.Mutex
	batch       []*batchItem
	batchTicker *time.Ticker
	done        chan struct{}

	// Buffer pool for JSON encoding
	bufferPool sync.Pool
}

type batchItem struct {
	event *domain.Event
}

// NewPublisher creates a new Redis publisher
func NewPublisher(redisClient *redis.Client, cfg config.SSEConfig) *Publisher {
	p := &Publisher{
		redis:  redisClient,
		config: cfg,
		batch:  make([]*batchItem, 0, cfg.BatchSize),
		done:   make(chan struct{}),
		bufferPool: sync.Pool{
			New: func() interface{} {
				return new(bytes.Buffer)
			},
		},
	}

	// Start batch flusher if batching is enabled
	if cfg.BatchDelay > 0 {
		p.batchTicker = time.NewTicker(cfg.BatchDelay)
		go p.batchFlusher()
	}

	return p
}

// PublishEvent publishes a single event to Redis
// The event's SourceAccountID and SourceAuthType are used for the SSE source info
func (p *Publisher) PublishEvent(ctx context.Context, event *domain.Event) error {
	p.mu.RLock()
	degraded := p.degraded
	p.mu.RUnlock()

	if degraded {
		slog.Debug("SSE publisher in degraded mode, skipping publish")
		return nil
	}

	// If batching is enabled, add to batch
	if p.config.BatchDelay > 0 {
		p.addToBatch(event)
		return nil
	}

	// Direct publish
	return p.publishSingle(ctx, event)
}

// PublishBatch publishes multiple events at once
func (p *Publisher) PublishBatch(ctx context.Context, events []*domain.Event) error {
	p.mu.RLock()
	degraded := p.degraded
	p.mu.RUnlock()

	if degraded {
		slog.Debug("SSE publisher in degraded mode, skipping batch publish")
		return nil
	}

	if len(events) == 0 {
		return nil
	}

	// Events now carry SourceAccountID and SourceAuthType from creation time
	pipe := p.redis.Pipeline()

	for _, event := range events {
		msg, err := p.serializeEvent(event)
		if err != nil {
			slog.Error("failed to serialize event for broadcast", "error", err)
			continue
		}

		// Publish to trigger-specific channel
		triggerChannel := channelTriggerFmt + event.TriggerID.String()
		pipe.Publish(ctx, triggerChannel, msg)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		slog.Error("failed to publish event batch to Redis", "error", err, "count", len(events))
		p.SetDegraded(true)
		return err
	}

	slog.Debug("published event batch to Redis", "count", len(events))
	return nil
}

// PublishBatchAggregated publishes one aggregated message per trigger and source
// instead of individual messages for each event (reduces SSE traffic significantly)
func (p *Publisher) PublishBatchAggregated(ctx context.Context, events []*domain.Event) error {
	p.mu.RLock()
	degraded := p.degraded
	p.mu.RUnlock()

	if degraded {
		slog.Debug("SSE publisher in degraded mode, skipping batch aggregated publish")
		return nil
	}

	if len(events) == 0 {
		return nil
	}

	// Group events by trigger and source so a mixed flush (public + authenticated)
	// is not attributed to the first event's source.
	messages := buildBatchBroadcasts(events)

	pipe := p.redis.Pipeline()

	for _, msg := range messages {
		buf := p.bufferPool.Get().(*bytes.Buffer)
		buf.Reset()

		encoder := json.NewEncoder(buf)
		if err := encoder.Encode(msg); err != nil {
			p.bufferPool.Put(buf)
			slog.Error("failed to serialize batch broadcast message", "error", err)
			continue
		}

		msgBytes := make([]byte, buf.Len())
		copy(msgBytes, buf.Bytes())
		p.bufferPool.Put(buf)

		// Publish one message per trigger/source group (instead of N events).
		triggerChannel := channelTriggerFmt + msg.TriggerID.String()
		pipe.Publish(ctx, triggerChannel, msgBytes)
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		slog.Error("failed to publish aggregated batch to Redis", "error", err, "messages", len(messages))
		p.SetDegraded(true)
		return err
	}

	slog.Debug("published aggregated batch to Redis", "events", len(events), "messages", len(messages))

	p.publishEventStreams(ctx, events)
	return nil
}

// publishEventStreams publishes the individual events of a flush, only for the
// triggers some instance follows per event: one PUBSUB NUMSUB round trip finds
// them, and nothing is serialized when nobody listens. An instance that
// subscribes right after the NUMSUB misses the events of this flush, which is
// expected of a live tail. Failures are logged only: the events are stored and
// the aggregated message is out, a debug stream must not degrade the publisher.
func (p *Publisher) publishEventStreams(ctx context.Context, events []*domain.Event) {
	seen := make(map[uuid.UUID]struct{})
	channels := make([]string, 0, 4)
	for _, event := range events {
		if _, ok := seen[event.TriggerID]; ok {
			continue
		}
		seen[event.TriggerID] = struct{}{}
		channels = append(channels, channelRawTriggerFmt+event.TriggerID.String())
	}

	counts, err := p.redis.PubSubNumSub(ctx, channels...).Result()
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		slog.Warn("failed to look up per-event stream subscribers", "error", err)
		return
	}

	var pipe redis.Pipeliner
	for _, event := range events {
		channel := channelRawTriggerFmt + event.TriggerID.String()
		if counts[channel] < 1 {
			continue
		}
		msg, err := p.serializeEvent(event)
		if err != nil {
			slog.Error("failed to serialize event for per-event stream", "error", err)
			continue
		}
		if pipe == nil {
			pipe = p.redis.Pipeline()
		}
		pipe.Publish(ctx, channel, msg)
	}
	if pipe == nil {
		return
	}

	if _, err := pipe.Exec(ctx); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		slog.Warn("failed to publish per-event stream messages", "error", err)
	}
}

// PublishCloseAccountStreams asks every instance to close the account's
// streams. A deletion handled by one instance must not leave the account's
// streams open on the others.
func (p *Publisher) PublishCloseAccountStreams(ctx context.Context, accountID uuid.UUID) error {
	return p.publishControl(ctx, controlCloseAccountFmt+accountID.String())
}

// PublishCloseTenantStreams asks every instance to close the account's streams
// scoped to the tenant. A membership removal handled by one instance must not
// leave the member's tenant-scoped streams open on the others.
func (p *Publisher) PublishCloseTenantStreams(ctx context.Context, accountID, tenantID uuid.UUID) error {
	return p.publishControl(ctx, controlCloseTenantFmt+accountID.String()+":"+tenantID.String())
}

// PublishSubscribeAccountToTrigger asks every instance to subscribe the
// account's streams to the trigger. The owner is carried so the other instances
// can apply the same owner-aware scoping.
func (p *Publisher) PublishSubscribeAccountToTrigger(ctx context.Context, accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) error {
	return p.publishControl(ctx, controlSubscribeFmt+accountID.String()+":"+triggerID.String()+":"+string(ownerType)+":"+ownerID.String())
}

// PublishUnsubscribeAccountFromTrigger asks every instance to unsubscribe the
// account's streams from the trigger.
func (p *Publisher) PublishUnsubscribeAccountFromTrigger(ctx context.Context, accountID, triggerID uuid.UUID) error {
	return p.publishControl(ctx, controlUnsubscribeFmt+accountID.String()+":"+triggerID.String())
}

// PublishRevokeTriggerAccess asks every instance to remove the trigger from the
// streams of clients that no longer have access to it under its new owner. An
// instance from before BEC-176 treats the channel as unknown and ignores it.
func (p *Publisher) PublishRevokeTriggerAccess(ctx context.Context, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) error {
	return p.publishControl(ctx, controlUnsubscribeTriggerFmt+triggerID.String()+":"+string(ownerType)+":"+ownerID.String())
}

func (p *Publisher) publishControl(ctx context.Context, channel string) error {
	if p.IsDegraded() {
		slog.Debug("SSE publisher in degraded mode, skipping control publish", "channel", channel)
		return nil
	}

	if err := p.redis.Publish(ctx, channel, "").Err(); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		return fmt.Errorf("failed to publish SSE control message: %w", err)
	}

	return nil
}

func (p *Publisher) publishSingle(ctx context.Context, event *domain.Event) error {
	msg, err := p.serializeEvent(event)
	if err != nil {
		return err
	}

	pipe := p.redis.Pipeline()

	// Publish to trigger-specific channel
	triggerChannel := channelTriggerFmt + event.TriggerID.String()
	pipe.Publish(ctx, triggerChannel, msg)

	_, err = pipe.Exec(ctx)
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
	}
	return err
}

func (p *Publisher) addToBatch(event *domain.Event) {
	p.batchMu.Lock()
	defer p.batchMu.Unlock()

	p.batch = append(p.batch, &batchItem{
		event: event,
	})

	// Flush if batch is full
	if len(p.batch) >= p.config.BatchSize {
		p.flushBatchLocked()
	}
}

func (p *Publisher) batchFlusher() {
	for {
		select {
		case <-p.batchTicker.C:
			p.flushBatch()
		case <-p.done:
			p.flushBatch() // Final flush
			return
		}
	}
}

func (p *Publisher) flushBatch() {
	p.batchMu.Lock()
	defer p.batchMu.Unlock()
	p.flushBatchLocked()
}

func (p *Publisher) flushBatchLocked() {
	if len(p.batch) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pipe := p.redis.Pipeline()

	for _, item := range p.batch {
		msg, err := p.serializeEvent(item.event)
		if err != nil {
			slog.Error("failed to serialize event", "error", err)
			continue
		}

		triggerChannel := channelTriggerFmt + item.event.TriggerID.String()
		pipe.Publish(ctx, triggerChannel, msg)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		slog.Error("failed to flush event batch to Redis", "error", err, "count", len(p.batch))
		p.SetDegraded(true)
	} else {
		slog.Debug("flushed event batch to Redis", "count", len(p.batch))
	}

	p.batch = p.batch[:0]
}

func (p *Publisher) serializeEvent(event *domain.Event) ([]byte, error) {
	buf := p.bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer p.bufferPool.Put(buf)

	msg := domain.NewBroadcastMessage(event)

	encoder := json.NewEncoder(buf)
	if err := encoder.Encode(msg); err != nil {
		return nil, err
	}

	// Return a copy since buf will be reused
	result := make([]byte, buf.Len())
	copy(result, buf.Bytes())
	return result, nil
}

// SetDegraded sets the degraded mode (used when Redis is unavailable)
func (p *Publisher) SetDegraded(degraded bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.degraded = degraded

	if degraded {
		slog.Warn("SSE publisher entering degraded mode")
	} else {
		slog.Info("SSE publisher exiting degraded mode")
	}
}

// IsDegraded returns whether the publisher is in degraded mode
func (p *Publisher) IsDegraded() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.degraded
}

// Shutdown stops the publisher
func (p *Publisher) Shutdown() {
	close(p.done)
	if p.batchTicker != nil {
		p.batchTicker.Stop()
	}
}

// StartHealthCheck starts a background goroutine that periodically tests Redis
// connectivity and recovers from degraded mode when Redis becomes available again.
func (p *Publisher) StartHealthCheck(interval time.Duration) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if !p.IsDegraded() {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				err := p.redis.Ping(ctx).Err()
				cancel()
				if err == nil {
					p.SetDegraded(false)
				} else {
					slog.Debug("SSE publisher health check: Redis still unavailable", "error", err)
				}
			case <-p.done:
				return
			}
		}
	}()
}
