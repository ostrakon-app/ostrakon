package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// SSEEvent represents a Server-Sent Event message
type SSEEvent struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	TriggerID uuid.UUID       `json:"trigger_id,omitempty"`
	Timestamp time.Time       `json:"timestamp"`
	Data      json.RawMessage `json:"data,omitempty"`
	Source    *SSEEventSource `json:"source,omitempty"`
}

// SSEEventSource identifies who triggered the event
type SSEEventSource struct {
	Type      string     `json:"type"`
	AccountID *uuid.UUID `json:"account_id,omitempty"`
	AuthType  string     `json:"auth_type,omitempty"` // "jwt" or "api_key" for authenticated events
	ClientID  string     `json:"client_id,omitempty"` // emitting web tab, JWT events only, never on public streams
}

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

// SSEErrorEvent is sent when an error occurs
type SSEErrorEvent struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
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

// NewSSEErrorEvent creates an error event
func NewSSEErrorEvent(code, message string) *SSEErrorEvent {
	return &SSEErrorEvent{
		Type:    "error",
		Code:    code,
		Message: message,
	}
}

// NewSSEEventFromBroadcast converts a BroadcastMessage to SSEEvent
func NewSSEEventFromBroadcast(msg *domain.BroadcastMessage) *SSEEvent {
	var source *SSEEventSource
	if msg.Source.Type != "" {
		source = &SSEEventSource{
			Type:      string(msg.Source.Type),
			AccountID: msg.Source.AccountID,
			AuthType:  string(msg.Source.AuthType),
			ClientID:  msg.Source.ClientID,
		}
	}

	return &SSEEvent{
		ID:        msg.ID,
		Type:      msg.Type,
		TriggerID: msg.TriggerID,
		Timestamp: msg.EventTime,
		Data:      msg.Metadata,
		Source:    source,
	}
}

// SSESubscribeRequest represents query parameters for SSE subscription
type SSESubscribeRequest struct {
	// Token is an optional JWT for EventSource API (when headers can't be set)
	Token string `query:"token"`
}
