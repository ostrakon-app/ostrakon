package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// BroadcastMessage represents a message to be sent via SSE
type BroadcastMessage struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	TriggerID uuid.UUID       `json:"trigger_id"`
	EventTime time.Time       `json:"event_time"`
	Metadata  json.RawMessage `json:"metadata"`
	Source    EventSource     `json:"source"`
}

// EventSource identifies who triggered the event
type EventSource struct {
	Type      SourceType `json:"type"`
	AccountID *uuid.UUID `json:"account_id,omitempty"`
	AuthType  AuthType   `json:"auth_type,omitempty"` // "jwt" or "api_key" for authenticated events
	// ClientID is the web tab that emitted a JWT event, so that tab can skip its own echo.
	// Never forwarded to public streams.
	ClientID string `json:"client_id,omitempty"`
}

// SourceType indicates whether the event was triggered by an authenticated user or anonymously
type SourceType string

const (
	SourceTypeAuthenticated SourceType = "authenticated"
	SourceTypePublic        SourceType = "public"
)

// NewBroadcastMessage creates a BroadcastMessage from an Event
func NewBroadcastMessage(event *Event) *BroadcastMessage {
	source := EventSource{
		Type: SourceTypePublic,
	}
	if event.SourceAccountID != nil {
		source.Type = SourceTypeAuthenticated
		source.AccountID = event.SourceAccountID
		source.AuthType = event.SourceAuthType
		source.ClientID = event.SourceClientID
	}

	return &BroadcastMessage{
		ID:        uuid.New().String(),
		Type:      "event",
		TriggerID: event.TriggerID,
		EventTime: event.Time,
		Metadata:  event.Metadata,
		Source:    source,
	}
}

// BatchBroadcastMessage represents an aggregated batch event notification
// Used to notify clients that multiple events were ingested at once
type BatchBroadcastMessage struct {
	ID         string       `json:"id"`
	Type       string       `json:"type"` // "batch_event"
	TriggerID  uuid.UUID    `json:"trigger_id"`
	EventCount int          `json:"event_count"`
	EventTime  time.Time    `json:"event_time"` // timestamp of the latest event
	Source     *EventSource `json:"source,omitempty"`
}

// NewBatchBroadcastMessage creates a BatchBroadcastMessage for a trigger
func NewBatchBroadcastMessage(triggerID uuid.UUID, count int, latestTime time.Time, source *EventSource) *BatchBroadcastMessage {
	return &BatchBroadcastMessage{
		ID:         uuid.New().String(),
		Type:       "batch_event",
		TriggerID:  triggerID,
		EventCount: count,
		EventTime:  latestTime,
		Source:     source,
	}
}

// SSEHeartbeat represents a keepalive message
type SSEHeartbeat struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
}

// NewSSEHeartbeat creates a new heartbeat message
func NewSSEHeartbeat() *SSEHeartbeat {
	return &SSEHeartbeat{
		Type:      "heartbeat",
		Timestamp: time.Now(),
	}
}

// SSEConnected represents the connection confirmation message
type SSEConnected struct {
	ClientID      string   `json:"client_id"`
	Subscriptions []string `json:"subscriptions"`
}
