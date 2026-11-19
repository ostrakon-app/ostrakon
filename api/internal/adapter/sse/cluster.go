package sse

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// controlPublishTimeout bounds the control message broadcast so a slow Redis
// cannot stall the request that triggered it.
const controlPublishTimeout = 2 * time.Second

// ClusterStreams applies stream control changes locally and broadcasts them to
// the other instances. A deletion or a trigger change handled by one instance
// must reach the clients connected to every other instance, otherwise their
// streams keep receiving events they should no longer receive.
type ClusterStreams struct {
	manager   *Manager
	publisher *Publisher
}

// NewClusterStreams creates a cluster-wide stream controller. A nil publisher
// keeps it local (single instance, or Redis unavailable).
func NewClusterStreams(manager *Manager, publisher *Publisher) *ClusterStreams {
	return &ClusterStreams{
		manager:   manager,
		publisher: publisher,
	}
}

// CloseAccountStreams closes the account's streams on this instance and asks
// the other instances to close theirs.
func (c *ClusterStreams) CloseAccountStreams(accountID uuid.UUID) int {
	closed := c.manager.CloseAccountStreams(accountID)

	c.broadcast(func(ctx context.Context) error {
		return c.publisher.PublishCloseAccountStreams(ctx, accountID)
	})

	return closed
}

// CloseTenantStreams closes the account's streams that must stop receiving the
// tenant's events (the tenant-scoped streams and the account's unscoped streams)
// on this instance and asks the other instances to close theirs.
func (c *ClusterStreams) CloseTenantStreams(accountID, tenantID uuid.UUID) int {
	closed := c.manager.CloseTenantStreams(accountID, tenantID)

	c.broadcast(func(ctx context.Context) error {
		return c.publisher.PublishCloseTenantStreams(ctx, accountID, tenantID)
	})

	return closed
}

// SubscribeAccountToTrigger subscribes the account's streams to the trigger on
// this instance and asks the other instances to do the same.
func (c *ClusterStreams) SubscribeAccountToTrigger(accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	updated := c.manager.SubscribeAccountToTrigger(accountID, triggerID, ownerType, ownerID)

	c.broadcast(func(ctx context.Context) error {
		return c.publisher.PublishSubscribeAccountToTrigger(ctx, accountID, triggerID, ownerType, ownerID)
	})

	return updated
}

// UnsubscribeAccountFromTrigger unsubscribes the account's streams from the
// trigger on this instance and asks the other instances to do the same.
func (c *ClusterStreams) UnsubscribeAccountFromTrigger(accountID, triggerID uuid.UUID) int {
	updated := c.manager.UnsubscribeAccountFromTrigger(accountID, triggerID)

	c.broadcast(func(ctx context.Context) error {
		return c.publisher.PublishUnsubscribeAccountFromTrigger(ctx, accountID, triggerID)
	})

	return updated
}

// RevokeTriggerAccess asks the other instances to remove the trigger from the
// streams that no longer have access to it under its new owner, and does the
// same on this instance in the background: the access checks hit the database
// and must not hold up the request that transferred the trigger. It always
// returns 0 because the local update is not done when it returns.
func (c *ClusterStreams) RevokeTriggerAccess(triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	c.broadcast(func(ctx context.Context) error {
		return c.publisher.PublishRevokeTriggerAccess(ctx, triggerID, ownerType, ownerID)
	})

	go c.manager.RevokeTriggerAccess(triggerID, ownerType, ownerID)

	return 0
}

// broadcast publishes a control message with a short timeout. Failures are
// logged: the local instance already applied the change, and a Redis outage
// leaves the other instances stale until their clients reconnect.
func (c *ClusterStreams) broadcast(publish func(ctx context.Context) error) {
	if c.publisher == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), controlPublishTimeout)
	defer cancel()

	if err := publish(ctx); err != nil {
		slog.Warn("failed to broadcast SSE control message", "error", err)
	}
}
