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
	LoginEventOIDCLogin      LoginEventType = "oidc_login"
	LoginEventOIDCSignup     LoginEventType = "oidc_signup"
	LoginEventOIDCLink       LoginEventType = "oidc_link"
	LoginEventOIDCUnlink     LoginEventType = "oidc_unlink"
)

// ValidateLoginEventType checks if an event type value is valid.
func ValidateLoginEventType(eventType string) bool {
	switch LoginEventType(eventType) {
	case LoginEventRegister, LoginEventLogin, LoginEventLogout, LoginEventRotate, LoginEventPasswordChange, LoginEventRevoke,
		LoginEventOIDCLogin, LoginEventOIDCSignup, LoginEventOIDCLink, LoginEventOIDCUnlink:
		return true
	default:
		return false
	}
}

// LoginEvent is one entry of an account's authentication audit log.
type LoginEvent struct {
	ID        uuid.UUID         `json:"id"`
	AccountID uuid.UUID         `json:"account_id"`
	EventType LoginEventType    `json:"event_type"`
	Success   bool              `json:"success"`
	IP        string            `json:"ip"`
	UserAgent string            `json:"user_agent"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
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

// WithMetadata attaches event details (e.g. the OIDC provider id) and returns
// the event for chaining. Metadata must never carry a secret.
func (e *LoginEvent) WithMetadata(m map[string]string) *LoginEvent {
	e.Metadata = m
	return e
}

// LoginEventCursor is the keyset position of a login history page. The pair is
// used because created_at alone is not unique and would drop events sharing a
// timestamp.
type LoginEventCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}
