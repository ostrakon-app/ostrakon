package port

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DeviceStatus is where a device grant stands.
type DeviceStatus string

const (
	DeviceStatusPending  DeviceStatus = "pending"
	DeviceStatusApproved DeviceStatus = "approved"
	DeviceStatusDenied   DeviceStatus = "denied"
)

// DeviceGrant is a pending device authorization request: what the confirm page
// shows, and once decided, who approved it. Neither code is part of it.
type DeviceGrant struct {
	Status    DeviceStatus `json:"status"`
	AccountID uuid.UUID    `json:"account_id,omitempty"`
	IP        string       `json:"ip"`
	UserAgent string       `json:"user_agent"`
	CreatedAt time.Time    `json:"created_at"`
	ExpiresAt time.Time    `json:"expires_at"`
}

// DeviceGrantStore keeps device grants. Both codes are passed as hashes, the
// store never sees them in clear. Every error means "could not tell" and callers
// fail closed.
type DeviceGrantStore interface {
	// Create stores a pending grant under the device code hash and the user code
	// hash, both for ttl.
	Create(ctx context.Context, deviceHash, userHash string, grant DeviceGrant, ttl time.Duration) error
	// PeekByUserCode returns the pending grant of a user code, or nil when the
	// code is unknown, expired or already decided.
	PeekByUserCode(ctx context.Context, userHash string) (*DeviceGrant, error)
	// Decide records the single decision of a user code (GETDEL on the user code,
	// so only one caller wins). It returns false when the code is unknown,
	// expired or already decided.
	Decide(ctx context.Context, userHash string, status DeviceStatus, accountID uuid.UUID) (bool, error)
	// Poll reads the grant of a device code for the token endpoint. A decided grant
	// is taken (deleted) and returned once. Otherwise slowDown reports a poll
	// faster than interval. A nil grant with no slowDown means unknown or expired.
	Poll(ctx context.Context, deviceHash string, interval time.Duration) (grant *DeviceGrant, slowDown bool, err error)
}
