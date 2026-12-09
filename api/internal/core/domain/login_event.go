package domain

import (
	"time"

	"github.com/google/uuid"
)

// LoginEventType is the kind of authentication event recorded in the audit log.
type LoginEventType string

const (
	LoginEventRegister       LoginEventType = "register"
	LoginEventLogin          LoginEventType = "login"
	LoginEventLogout         LoginEventType = "logout"
	LoginEventRotate         LoginEventType = "rotate"
	LoginEventPasswordChange LoginEventType = "password_change"
	LoginEventRevoke         LoginEventType = "revoke"
)

// ValidateLoginEventType checks if an event type value is valid.
func ValidateLoginEventType(eventType string) bool {
	switch LoginEventType(eventType) {
	case LoginEventRegister, LoginEventLogin, LoginEventLogout, LoginEventRotate, LoginEventPasswordChange, LoginEventRevoke:
		return true
	default:
		return false
	}
}

// LoginEvent is one entry of an account's authentication audit log.
type LoginEvent struct {
	ID        uuid.UUID      `json:"id"`
	AccountID uuid.UUID      `json:"account_id"`
	EventType LoginEventType `json:"event_type"`
	Success   bool           `json:"success"`
	IP        string         `json:"ip"`
	UserAgent string         `json:"user_agent"`
	CreatedAt time.Time      `json:"created_at"`
}

// NewLoginEvent creates a login event for an account. The credential itself is
// never passed here: the audit log records what happened, not the secret.
func NewLoginEvent(accountID uuid.UUID, eventType LoginEventType, success bool, client ClientInfo) *LoginEvent {
	return &LoginEvent{
		ID:        uuid.New(),
		AccountID: accountID,
		EventType: eventType,
		Success:   success,
		IP:        client.IP,
		UserAgent: truncateRunes(client.UserAgent, SessionMaxUserAgentLen),
		CreatedAt: time.Now(),
	}
}

// LoginEventCursor is the keyset position of a login history page. The pair is
// used because created_at alone is not unique and would drop events sharing a
// timestamp.
type LoginEventCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}
