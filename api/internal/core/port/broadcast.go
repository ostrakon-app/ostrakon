package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// Broadcaster defines the interface for publishing events to connected clients
type Broadcaster interface {
	// PublishEvent publishes a single event to all interested subscribers
	// The event's SourceAccountID and SourceAuthType are used for the SSE source info
	PublishEvent(ctx context.Context, event *domain.Event) error
	// PublishBatch publishes a batch of events individually (N messages for N events)
	PublishBatch(ctx context.Context, events []*domain.Event) error
	// PublishBatchAggregated publishes one aggregated message per trigger and
	// source instead of individual messages for each event (reduces SSE traffic)
	PublishBatchAggregated(ctx context.Context, events []*domain.Event) error
}

// SSEClient represents a connected SSE client
type SSEClient interface {
	// ID returns the unique client identifier
	ID() string
	// AccountID returns the account ID (nil for public clients)
	AccountID() *uuid.UUID
	// Triggers returns the list of trigger IDs this client is subscribed to
	Triggers() []uuid.UUID
	// Send sends a message to the client (non-blocking, returns false if buffer full)
	Send(data []byte) bool
	// Close closes the client connection
	Close()
	// Done returns a channel that's closed when the client disconnects
	Done() <-chan struct{}
}

// StreamRegistry closes live SSE streams. Subscriptions are resolved when a
// stream connects, so a stream whose owner is gone must be closed.
type StreamRegistry interface {
	// CloseAccountStreams closes every stream owned by the account and returns
	// how many were closed.
	CloseAccountStreams(accountID uuid.UUID) int
	// CloseTenantStreams closes the account's streams that must stop receiving
	// the tenant's events — the streams scoped to the tenant and the account's
	// unscoped streams — and returns how many were closed.
	CloseTenantStreams(accountID, tenantID uuid.UUID) int
	// RevokeTriggerAccess removes a trigger that changed owner from the streams
	// whose account no longer has access to it under the new owner, without
	// closing them. It returns how many streams were updated, or 0 when the
	// update runs in the background.
	RevokeTriggerAccess(triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int
}

// StreamSubscriptions updates the trigger subscriptions of live streams.
// Subscriptions are resolved when a stream connects, so a trigger created or
// deleted while the account is connected must be pushed to the open streams.
type StreamSubscriptions interface {
	// SubscribeAccountToTrigger subscribes every stream owned by the account to
	// the trigger and returns how many streams were updated. The trigger's owner
	// is carried so scoped streams only pick up triggers from their workspace.
	SubscribeAccountToTrigger(accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int
	// UnsubscribeAccountFromTrigger removes the trigger from every stream owned
	// by the account and returns how many streams were updated.
	UnsubscribeAccountFromTrigger(accountID, triggerID uuid.UUID) int
}

// SSEManager manages SSE client connections and message distribution
type SSEManager interface {
	// RegisterClient registers a new SSE client
	RegisterClient(client SSEClient) error
	// UnregisterClient removes an SSE client
	UnregisterClient(clientID string)
	// Distribute sends a message to all clients subscribed to the given trigger
	Distribute(triggerID uuid.UUID, message []byte)
	// ClientCount returns the total number of connected clients
	ClientCount() int
	// ClientCountForTrigger returns the number of clients subscribed to a trigger
	ClientCountForTrigger(triggerID uuid.UUID) int
	// Shutdown gracefully shuts down the manager
	Shutdown(ctx context.Context) error
}
