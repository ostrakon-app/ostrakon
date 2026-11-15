package port

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// APIKeyCachePurger drops every cached API key of an account. Account deletion
// removes the key rows, so their hashes cannot be looked up anymore: the cache
// must be purged by account instead.
type APIKeyCachePurger interface {
	InvalidateAPIKeysByAccount(ctx context.Context, accountID uuid.UUID) error
}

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
