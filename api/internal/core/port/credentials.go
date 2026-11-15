package port

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// AccountDenylist revokes the credentials of a deleted account before they
// expire on their own. A JWT stays cryptographically valid until its exp claim,
// so deleting the account row is not enough: the denylist is what makes the
// token unusable immediately.
type AccountDenylist interface {
	// DenyAccount marks every token of the account as revoked for ttl.
	DenyAccount(ctx context.Context, accountID uuid.UUID, ttl time.Duration) error
	// IsAccountDenied reports whether the account's tokens are revoked.
	IsAccountDenied(ctx context.Context, accountID uuid.UUID) (bool, error)
}
