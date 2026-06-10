package sse

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/hoka/becounted/internal/core/domain"
)

// Subscriber subscribes to Redis Pub/Sub and distributes messages to local clients
type Subscriber struct {
	redis   *redis.Client
	manager *Manager
	pubsub  *redis.PubSub

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewSubscriber creates a new Redis subscriber
func NewSubscriber(redisClient *redis.Client, manager *Manager) *Subscriber {
	ctx, cancel := context.WithCancel(context.Background())
	return &Subscriber{
		redis:   redisClient,
		manager: manager,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start starts listening to Redis Pub/Sub
func (s *Subscriber) Start() error {
	// Subscribe to pattern for all SSE events
	s.pubsub = s.redis.PSubscribe(s.ctx, channelPrefix+"*")

	// Wait for subscription confirmation
	_, err := s.pubsub.Receive(s.ctx)
	if err != nil {
		return err
	}

	slog.Info("SSE subscriber started", "pattern", channelPrefix+"*")

	// Start message processor
	s.wg.Add(1)
	go s.processMessages()

	return nil
}

func (s *Subscriber) processMessages() {
	defer s.wg.Done()

	ch := s.pubsub.Channel()

	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				slog.Info("SSE subscriber channel closed")
				return
			}
			s.handleMessage(msg)

		case <-s.ctx.Done():
			slog.Info("SSE subscriber context cancelled")
			return
		}
	}
}

func (s *Subscriber) handleMessage(msg *redis.Message) {
	// Parse the channel to determine message type
	// Channel format: sse:events:trigger:{uuid}

	slog.Debug("SSE subscriber received message", "channel", msg.Channel)

	// Check if it's a trigger-specific channel
	if strings.HasPrefix(msg.Channel, channelTriggerFmt) {
		triggerIDStr := strings.TrimPrefix(msg.Channel, channelTriggerFmt)
		triggerID, err := uuid.Parse(triggerIDStr)
		if err != nil {
			slog.Error("failed to parse trigger ID from channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		slog.Debug("SSE subscriber distributing to trigger", "trigger_id", triggerID)
		s.manager.Distribute(triggerID, []byte(msg.Payload))
		return
	}

	slog.Warn("received message on unknown channel", "channel", msg.Channel)
}

// Stop stops the subscriber
func (s *Subscriber) Stop() error {
	s.cancel()

	if s.pubsub != nil {
		if err := s.pubsub.Close(); err != nil {
			slog.Error("failed to close pubsub", "error", err)
		}
	}

	s.wg.Wait()
	slog.Info("SSE subscriber stopped")
	return nil
}

// FormatSSEMessage formats a BroadcastMessage as an SSE message
func FormatSSEMessage(msg *domain.BroadcastMessage) ([]byte, error) {
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	return data, nil
}
