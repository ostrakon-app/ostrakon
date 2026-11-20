package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

// Subscriber subscribes to Redis Pub/Sub and distributes messages to local clients
type Subscriber struct {
	redis   *redis.Client
	manager *Manager
	pubsub  *redis.PubSub

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// rawChannels is the set of per-event channels this instance is subscribed
	// to, owned by the watchEventInterest goroutine.
	rawChannels map[string]struct{}
}

// eventInterestResync re-applies the per-event subscriptions on a timer, so a
// failed Subscribe or Unsubscribe is retried without waiting for the next change.
const eventInterestResync = 30 * time.Second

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
		telemetry.RecordRedisError(telemetry.RedisOpPubSub)
		return err
	}

	slog.Info("SSE subscriber started",
		"patterns", []string{channelPrefix + "*", controlChannelPrefix + "*"})

	// Start message processor
	s.wg.Add(1)
	go s.processMessages()

	s.wg.Add(1)
	go s.watchEventInterest()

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

// watchEventInterest keeps the exact-channel subscriptions of the per-event
// streams in line with the manager: a trigger's channel is subscribed while a
// per-event client of this instance follows it, so the publisher's NUMSUB sees
// the instance only then.
func (s *Subscriber) watchEventInterest() {
	defer s.wg.Done()

	s.rawChannels = make(map[string]struct{})
	s.syncEventInterest()

	resync := time.NewTicker(eventInterestResync)
	defer resync.Stop()

	for {
		select {
		case <-s.manager.EventInterestChanged():
			s.syncEventInterest()
		case <-resync.C:
			s.syncEventInterest()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Subscriber) syncEventInterest() {
	desired := make(map[string]struct{})
	for _, triggerID := range s.manager.EventInterestTriggers() {
		desired[channelRawTriggerFmt+triggerID.String()] = struct{}{}
	}

	var add, remove []string
	for channel := range desired {
		if _, ok := s.rawChannels[channel]; !ok {
			add = append(add, channel)
		}
	}
	for channel := range s.rawChannels {
		if _, ok := desired[channel]; !ok {
			remove = append(remove, channel)
		}
	}

	if len(add) > 0 {
		if err := s.pubsub.Subscribe(s.ctx, add...); err != nil {
			telemetry.RecordRedisError(telemetry.RedisOpPubSub)
			slog.Warn("failed to subscribe to per-event channels", "error", err)
		} else {
			for _, channel := range add {
				s.rawChannels[channel] = struct{}{}
			}
		}
	}
	if len(remove) > 0 {
		if err := s.pubsub.Unsubscribe(s.ctx, remove...); err != nil {
			telemetry.RecordRedisError(telemetry.RedisOpPubSub)
			slog.Warn("failed to unsubscribe from per-event channels", "error", err)
		} else {
			for _, channel := range remove {
				delete(s.rawChannels, channel)
			}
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

	case strings.HasPrefix(msg.Channel, channelRawTriggerFmt):
		triggerID, err := uuid.Parse(strings.TrimPrefix(msg.Channel, channelRawTriggerFmt))
		if err != nil {
			slog.Error("failed to parse trigger ID from channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		s.manager.DistributeEvent(triggerID, []byte(msg.Payload))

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

	case strings.HasPrefix(msg.Channel, controlCloseTenantFmt):
		accountID, tenantID, err := parseControlPair(msg.Channel, controlCloseTenantFmt)
		if err != nil {
			slog.Error("failed to parse tenant control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		closed := s.manager.CloseTenantStreams(accountID, tenantID)
		slog.Debug("SSE subscriber closed tenant-scoped streams",
			"account_id", accountID, "tenant_id", tenantID, "streams_closed", closed)

	case strings.HasPrefix(msg.Channel, controlSubscribeFmt):
		accountID, triggerID, ownerType, ownerID, err := parseSubscribeControl(msg.Channel)
		if err != nil {
			slog.Error("failed to parse subscription control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		updated := s.manager.SubscribeAccountToTrigger(accountID, triggerID, ownerType, ownerID)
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

	case strings.HasPrefix(msg.Channel, controlUnsubscribeTriggerFmt):
		triggerID, ownerType, ownerID, err := parseRevokeControl(msg.Channel)
		if err != nil {
			slog.Error("failed to parse trigger revocation control channel",
				"channel", msg.Channel,
				"error", err,
			)
			return
		}

		// Access checks hit the database: run them off the dispatch loop so a slow
		// check cannot delay the close messages queued behind it.
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()

			updated := s.manager.RevokeTriggerAccess(triggerID, ownerType, ownerID)
			slog.Debug("SSE subscriber revoked trigger access",
				"trigger_id", triggerID, "streams_updated", updated)
		}()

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

// parseRevokeControl extracts the trigger and its new owner from a
// {prefix}{trigger}:{owner-type}:{owner-id} unsubscribe-trigger control channel.
func parseRevokeControl(channel string) (uuid.UUID, domain.OwnerType, uuid.UUID, error) {
	parts := strings.Split(strings.TrimPrefix(channel, controlUnsubscribeTriggerFmt), ":")
	if len(parts) != 3 {
		return uuid.Nil, "", uuid.Nil, fmt.Errorf("malformed unsubscribe-trigger control channel %q", channel)
	}

	triggerID, err := uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid trigger ID in control channel %q: %w", channel, err)
	}

	ownerType := domain.OwnerType(parts[1])
	if ownerType != domain.OwnerTypeAccount && ownerType != domain.OwnerTypeTenant {
		return uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid owner type in control channel %q", channel)
	}

	ownerID, err := uuid.Parse(parts[2])
	if err != nil {
		return uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid owner ID in control channel %q: %w", channel, err)
	}

	return triggerID, ownerType, ownerID, nil
}

// parseSubscribeControl extracts the account, trigger, and owner from a
// {prefix}{account}:{trigger}:{owner-type}:{owner-id} subscribe control channel.
//
// It also accepts the pre-BEC-157 two-field form {prefix}{account}:{trigger},
// which carries no owner. That form is an unscoped account-level push: an
// instance from before scoped streams existed subscribes every stream of the
// account, so the owner is left empty and the scoped streams are skipped. This
// keeps subscriptions flowing during a mixed rolling deploy.
func parseSubscribeControl(channel string) (uuid.UUID, uuid.UUID, domain.OwnerType, uuid.UUID, error) {
	parts := strings.Split(strings.TrimPrefix(channel, controlSubscribeFmt), ":")

	if len(parts) == 2 {
		accountID, triggerID, err := parseControlPair(channel, controlSubscribeFmt)
		if err != nil {
			return uuid.Nil, uuid.Nil, "", uuid.Nil, err
		}
		return accountID, triggerID, "", uuid.Nil, nil
	}

	if len(parts) != 4 {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, fmt.Errorf("malformed subscribe control channel %q", channel)
	}

	accountID, err := uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid account ID in subscribe control channel %q: %w", channel, err)
	}

	triggerID, err := uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid trigger ID in subscribe control channel %q: %w", channel, err)
	}

	ownerID, err := uuid.Parse(parts[3])
	if err != nil {
		return uuid.Nil, uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid owner ID in subscribe control channel %q: %w", channel, err)
	}

	return accountID, triggerID, domain.OwnerType(parts[2]), ownerID, nil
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
