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
	// DeviceStatusIssuing: approved, and a poller is minting the session.
	DeviceStatusIssuing DeviceStatus = "issuing"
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
	// Decide records the single decision of a user code, atomically: it needs a
	// pending grant and consumes the user code only on success. It returns false
	// when the code is unknown, expired or already decided.
	Decide(ctx context.Context, userHash string, status DeviceStatus, accountID uuid.UUID) (bool, error)
	// Poll reads the grant of a device code for the token endpoint. A denied grant
	// is deleted and returned once. An approved one is claimed (marked issuing, and
	// returned approved) so only one poller can mint the session: the caller then
	// ends with Finish, or Release when minting failed. For the other states
	// slowDown reports a poll faster than interval. A nil grant means unknown or
	// expired.
	Poll(ctx context.Context, deviceHash string, interval time.Duration) (grant *DeviceGrant, slowDown bool, err error)
	// Finish deletes a claimed grant once the session is minted.
	Finish(ctx context.Context, deviceHash string) error
	// Release puts a claimed grant back to approved so the next poll retries.
	Release(ctx context.Context, deviceHash string) error
}
