package sse

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

// Client represents a connected SSE client
type Client struct {
	id         string
	accountID  *uuid.UUID
	triggers   map[uuid.UUID]struct{}
	triggersMu sync.RWMutex
	messages   chan []byte
	done       chan struct{}
	closeOnce  sync.Once
	closed     atomic.Bool

	// scoped is true when the client is constrained to a single owner workspace
	// (the authenticated all-events stream with an `owner` filter). A scoped
	// client's trigger set is resolved once at connect, so it must only be
	// updated by owner-aware subscription pushes: an account-level push that
	// does not carry the trigger's owner would leak events from another
	// workspace into it.
	scoped bool
	// ownerType and ownerID describe the workspace a scoped client is
	// constrained to. The zero values are used for unscoped clients.
	ownerType domain.OwnerType
	ownerID   uuid.UUID

	// publicOnly holds the triggers the client reads through their public
	// visibility alone (not owner, member nor grantee). Those get the anonymous
	// payload, like the public stream. Guarded by triggersMu.
	publicOnly map[uuid.UUID]struct{}

	// eventMode marks a per-event stream (?mode=events): the client receives
	// individual event messages only, never batch_event ones. Set before
	// registration and immutable after.
	eventMode bool
	// limiter caps the events per second of an event-mode client.
	limiter *eventLimiter
	// eventDropped counts the events refused since the last drop notice.
	eventDropped atomic.Int64

	// Metrics
	dropped     atomic.Int64
	lastDropped atomic.Value // time.Time
	sent        atomic.Int64
}

// NewClient creates a new SSE client.
// The client is subscribed to exactly the given triggers: an empty list means
// no subscription at all, never a wildcard over every trigger.
func NewClient(accountID *uuid.UUID, triggers []uuid.UUID, bufferSize int) *Client {
	c := &Client{
		id:        uuid.New().String(),
		accountID: accountID,
		triggers:  make(map[uuid.UUID]struct{}),
		messages:  make(chan []byte, bufferSize),
		done:      make(chan struct{}),
	}

	for _, t := range triggers {
		c.triggers[t] = struct{}{}
	}

	return c
}

// SetEventMode turns the client into a per-event stream with the given cap in
// events per second. It must be called before the client is registered.
func (c *Client) SetEventMode(maxRate int) {
	c.eventMode = true
	c.limiter = newEventLimiter(maxRate, time.Now)
}

// EventMode reports whether the client is a per-event stream.
func (c *Client) EventMode() bool {
	return c.eventMode
}

// TakeEventDropped returns the number of events refused since the previous call
// and resets it. The stream writes it as a drop notice.
func (c *Client) TakeEventDropped() int64 {
	return c.eventDropped.Swap(0)
}

// SendEvent hands one per-event message to the client under its rate cap. An
// event over the cap or refused by a full buffer is dropped and counted, and a
// client that stays over the cap is closed: memory stays bounded by the buffer.
func (c *Client) SendEvent(data []byte) bool {
	if c.limiter == nil {
		return c.Send(data)
	}
	if c.closed.Load() {
		return false
	}

	ok, sustained := c.limiter.allow()
	if !ok {
		c.eventDropped.Add(1)
		telemetry.RecordSSEMessageDropped()
		if sustained {
			slog.Warn("SSE event stream over its rate cap, closing", "client_id", c.id)
			c.Close()
		}
		return false
	}
	if !c.Send(data) {
		c.eventDropped.Add(1)
		return false
	}
	return true
}

// ID returns the unique client identifier
func (c *Client) ID() string {
	return c.id
}

// AccountID returns the account ID (nil for public clients)
func (c *Client) AccountID() *uuid.UUID {
	return c.accountID
}

// SetOwnerScope marks the client as constrained to a single owner workspace.
func (c *Client) SetOwnerScope(ownerType domain.OwnerType, ownerID uuid.UUID) {
	c.scoped = true
	c.ownerType = ownerType
	c.ownerID = ownerID
}

// OwnerScope returns the workspace the client is constrained to, and whether it
// is scoped at all.
func (c *Client) OwnerScope() (domain.OwnerType, uuid.UUID, bool) {
	return c.ownerType, c.ownerID, c.scoped
}

// Triggers returns the list of trigger IDs this client is subscribed to
func (c *Client) Triggers() []uuid.UUID {
	c.triggersMu.RLock()
	defer c.triggersMu.RUnlock()

	triggers := make([]uuid.UUID, 0, len(c.triggers))
	for t := range c.triggers {
		triggers = append(triggers, t)
	}
	return triggers
}

// setTriggers replaces the client's trigger set and returns the previous one.
func (c *Client) setTriggers(triggers []uuid.UUID) []uuid.UUID {
	c.triggersMu.Lock()
	defer c.triggersMu.Unlock()

	previous := make([]uuid.UUID, 0, len(c.triggers))
	for t := range c.triggers {
		previous = append(previous, t)
	}

	c.triggers = make(map[uuid.UUID]struct{}, len(triggers))
	for _, t := range triggers {
		c.triggers[t] = struct{}{}
	}

	return previous
}

// addTrigger subscribes the client to a trigger.
func (c *Client) addTrigger(triggerID uuid.UUID) {
	c.triggersMu.Lock()
	defer c.triggersMu.Unlock()

	c.triggers[triggerID] = struct{}{}
}

// removeTrigger unsubscribes the client from a trigger.
func (c *Client) removeTrigger(triggerID uuid.UUID) {
	c.triggersMu.Lock()
	defer c.triggersMu.Unlock()

	delete(c.triggers, triggerID)
	delete(c.publicOnly, triggerID)
}

// SetPublicOnly records whether the client reads the trigger through its public
// visibility alone. A public-only client receives the sanitized payload.
func (c *Client) SetPublicOnly(triggerID uuid.UUID, publicOnly bool) {
	c.triggersMu.Lock()
	defer c.triggersMu.Unlock()

	if !publicOnly {
		delete(c.publicOnly, triggerID)
		return
	}
	if c.publicOnly == nil {
		c.publicOnly = make(map[uuid.UUID]struct{})
	}
	c.publicOnly[triggerID] = struct{}{}
}

// isPublicOnly reports whether the client reads the trigger through its public
// visibility alone.
func (c *Client) isPublicOnly(triggerID uuid.UUID) bool {
	c.triggersMu.RLock()
	defer c.triggersMu.RUnlock()

	_, ok := c.publicOnly[triggerID]
	return ok
}

// Send sends a message to the client (non-blocking, returns false if buffer full
// or the client is closed). It is the single point where a message is handed to a
// client, so the sent and dropped metrics are recorded here: sent once the message
// is in the client's buffer, dropped once per message refused because the buffer
// is full. A send to a closed client counts as neither.
func (c *Client) Send(data []byte) bool {
	if c.closed.Load() {
		return false
	}

	select {
	case c.messages <- data:
		c.sent.Add(1)
		telemetry.RecordSSEMessageSent()
		return true
	default:
		dropped := c.dropped.Add(1)
		telemetry.RecordSSEMessageDropped()
		c.lastDropped.Store(time.Now())
		// Log warning for visibility - silent drops can cause data loss
		// Only log every 100 drops to avoid log spam
		if dropped%100 == 1 {
			slog.Warn("SSE client buffer full, dropping messages",
				"client_id", c.id,
				"total_dropped", dropped,
				"buffer_cap", cap(c.messages),
			)
		}
		return false
	}
}

// Messages returns the channel for receiving messages
func (c *Client) Messages() <-chan []byte {
	return c.messages
}

// Close closes the client connection.
// Only done is closed: messages stays open so a concurrent Send can never panic
// on a closed channel. The stream loop exits on Done().
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		close(c.done)
	})
}

// Done returns a channel that's closed when the client disconnects
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Stats returns client statistics
func (c *Client) Stats() ClientStats {
	var lastDropped time.Time
	if v := c.lastDropped.Load(); v != nil {
		lastDropped = v.(time.Time)
	}

	return ClientStats{
		ID:          c.id,
		Sent:        c.sent.Load(),
		Dropped:     c.dropped.Load(),
		LastDropped: lastDropped,
		BufferLen:   len(c.messages),
		BufferCap:   cap(c.messages),
	}
}

// ClientStats contains statistics for a client
type ClientStats struct {
	ID          string
	Sent        int64
	Dropped     int64
	LastDropped time.Time
	BufferLen   int
	BufferCap   int
}
