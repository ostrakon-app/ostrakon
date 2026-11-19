package dto

import (
	"time"

	"github.com/google/uuid"
)

// Wire format of the SSE stream, by event name:
//   - "connected" and "heartbeat": the types declared in this file.
//   - "event": the JSON of domain.BroadcastMessage (id, type, trigger_id,
//     event_time, metadata, source). A single event, with its metadata.
//     Never emitted by the ingest path today.
//   - "batch_event": the JSON of domain.BatchBroadcastMessage (id, type,
//     trigger_id, event_count, event_time, source). What ingest emits. No
//     "timestamp" or "data" field exists on any message.
//
// The "event" and "batch_event" payloads are marshalled straight from the
// domain types, so those types are the single source of their format. The
// sse adapter tests pin the exact field sets.

// SSEConnectedEvent is sent when a client successfully connects
type SSEConnectedEvent struct {
	Type          string   `json:"type"`
	ClientID      string   `json:"client_id"`
	Subscriptions []string `json:"subscriptions"`
}

// SSEHeartbeatEvent is a keepalive message
type SSEHeartbeatEvent struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
}

// NewSSEConnectedEvent creates a connected event response.
// An empty trigger list means the client is subscribed to nothing and is
// reported as such, never as a wildcard.
func NewSSEConnectedEvent(clientID string, triggers []uuid.UUID) *SSEConnectedEvent {
	subs := make([]string, 0, len(triggers))
	for _, t := range triggers {
		subs = append(subs, t.String())
	}
	return &SSEConnectedEvent{
		Type:          "connected",
		ClientID:      clientID,
		Subscriptions: subs,
	}
}

// NewSSEHeartbeatEvent creates a heartbeat event
func NewSSEHeartbeatEvent() *SSEHeartbeatEvent {
	return &SSEHeartbeatEvent{
		Type:      "heartbeat",
		Timestamp: time.Now(),
	}
}

// SSESubscribeRequest represents query parameters for SSE subscription
type SSESubscribeRequest struct {
	// Token is an optional JWT for EventSource API (when headers can't be set)
	Token string `query:"token"`
}
