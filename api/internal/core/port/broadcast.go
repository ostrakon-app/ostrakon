package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
)

// Broadcaster defines the interface for publishing events to connected clients
type Broadcaster interface {
	// PublishEvent publishes a single event to all interested subscribers
	// The event's SourceAccountID and SourceAuthType are used for the SSE source info
	PublishEvent(ctx context.Context, event *domain.Event) error
	// PublishBatch publishes a batch of events individually (N messages for N events)
	PublishBatch(ctx context.Context, events []*domain.Event) error
	// PublishBatchAggregated publishes one aggregated message per trigger
	// instead of individual messages for each event (reduces SSE traffic)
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
