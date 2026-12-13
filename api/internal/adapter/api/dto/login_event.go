package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// LoginEventResponse represents one entry of the authentication audit log.
// Device is the user agent string reported by the client.
type LoginEventResponse struct {
	ID        uuid.UUID `json:"id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	EventType string    `json:"event_type" example:"login"`
	Success   bool      `json:"success" example:"true"`
	IP        string    `json:"ip" example:"203.0.113.7"`
	Device    string    `json:"device" example:"Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0"`
	// Metadata carries event details, e.g. the OIDC provider id.
	Metadata  map[string]string `json:"metadata,omitempty" swaggertype:"object,string"`
	CreatedAt time.Time         `json:"created_at" example:"2026-11-15T10:30:00Z" format:"date-time"`
}

// LoginHistoryResponse represents a page of login history, newest first.
// NextCursor is opaque: pass it back as the cursor query parameter.
type LoginHistoryResponse struct {
	Events     []*LoginEventResponse `json:"events"`
	NextCursor *string               `json:"next_cursor,omitempty" example:"2026-11-14T09:12:00Z|3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	HasMore    bool                  `json:"has_more" example:"true"`
}

// NewLoginEventResponse creates a login event response from domain.
func NewLoginEventResponse(event *domain.LoginEvent) *LoginEventResponse {
	return &LoginEventResponse{
		ID:        event.ID,
		EventType: string(event.EventType),
		Success:   event.Success,
		IP:        event.IP,
		Device:    event.UserAgent,
		Metadata:  event.Metadata,
		CreatedAt: event.CreatedAt,
	}
}

// NewLoginHistoryResponse creates a login history page from domain events.
func NewLoginHistoryResponse(events []*domain.LoginEvent, nextCursor *domain.LoginEventCursor, hasMore bool) *LoginHistoryResponse {
	response := &LoginHistoryResponse{
		Events:  make([]*LoginEventResponse, len(events)),
		HasMore: hasMore,
	}
	for i, event := range events {
		response.Events[i] = NewLoginEventResponse(event)
	}
	if nextCursor != nil {
		cursor := nextCursor.CreatedAt.Format(time.RFC3339Nano) + "|" + nextCursor.ID.String()
		response.NextCursor = &cursor
	}
	return response
}
