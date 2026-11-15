package sse

import (
	"context"
	"encoding/json"
	"fmt"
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
	// Subscribe to all SSE events and to the stream control channels
	s.pubsub = s.redis.PSubscribe(s.ctx, channelPrefix+"*", controlChannelPrefix+"*")

	// Wait for subscription confirmation
	_, err := s.pubsub.Receive(s.ctx)
	if err != nil {
		return err
	}

	slog.Info("SSE subscriber started",
		"patterns", []string{channelPrefix + "*", controlChannelPrefix + "*"})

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
	// Event channels:   sse:events:trigger:{uuid}
	// Control channels: sse:control:close-account:{uuid}
	//                   sse:control:subscribe:{account-uuid}:{trigger-uuid}
	//                   sse:control:unsubscribe:{account-uuid}:{trigger-uuid}

	slog.Debug("SSE subscriber received message", "channel", msg.Channel)

	switch {
	case strings.HasPrefix(msg.Channel, channelTriggerFmt):
		triggerID, err := uuid.Parse(strings.TrimPrefix(msg.Channel, channelTriggerFmt))
		if err != nil {
			slog.Error("failed to parse trigger ID from channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		slog.Debug("SSE subscriber distributing to trigger", "trigger_id", triggerID)
		s.manager.Distribute(triggerID, []byte(msg.Payload))

	case strings.HasPrefix(msg.Channel, controlCloseAccountFmt):
		accountID, err := uuid.Parse(strings.TrimPrefix(msg.Channel, controlCloseAccountFmt))
		if err != nil {
			slog.Error("failed to parse account ID from control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		closed := s.manager.CloseAccountStreams(accountID)
		slog.Debug("SSE subscriber closed account streams",
			"account_id", accountID, "streams_closed", closed)

	case strings.HasPrefix(msg.Channel, controlSubscribeFmt):
		accountID, triggerID, err := parseControlPair(msg.Channel, controlSubscribeFmt)
		if err != nil {
			slog.Error("failed to parse subscription control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		updated := s.manager.SubscribeAccountToTrigger(accountID, triggerID)
		slog.Debug("SSE subscriber subscribed account streams",
			"account_id", accountID, "trigger_id", triggerID, "streams_updated", updated)

	case strings.HasPrefix(msg.Channel, controlUnsubscribeFmt):
		accountID, triggerID, err := parseControlPair(msg.Channel, controlUnsubscribeFmt)
		if err != nil {
			slog.Error("failed to parse subscription control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		updated := s.manager.UnsubscribeAccountFromTrigger(accountID, triggerID)
		slog.Debug("SSE subscriber unsubscribed account streams",
			"account_id", accountID, "trigger_id", triggerID, "streams_updated", updated)

	default:
		slog.Warn("received message on unknown channel", "channel", msg.Channel)
	}
}

// parseControlPair extracts the account and trigger IDs from a
// {prefix}{account-uuid}:{trigger-uuid} control channel.
func parseControlPair(channel, prefix string) (uuid.UUID, uuid.UUID, error) {
	parts := strings.Split(strings.TrimPrefix(channel, prefix), ":")
	if len(parts) != 2 {
		return uuid.Nil, uuid.Nil, fmt.Errorf("malformed control channel %q", channel)
	}

	accountID, err := uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("invalid account ID in control channel %q: %w", channel, err)
	}

	triggerID, err := uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("invalid trigger ID in control channel %q: %w", channel, err)
	}

	return accountID, triggerID, nil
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
