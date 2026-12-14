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

// SessionDenylist revokes the access tokens of a revoked session before they
// expire on their own. An access token carries the refresh token family of its
// session as the sid claim, so denying the family makes every token issued for
// it unusable at once.
type SessionDenylist interface {
	// DenySession marks the access tokens of the session as revoked for ttl.
	DenySession(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error
	// IsSessionDenied reports whether the session's access tokens are revoked.
	IsSessionDenied(ctx context.Context, sessionID uuid.UUID) (bool, error)
}
