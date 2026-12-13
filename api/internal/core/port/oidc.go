package port

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrOIDCUnavailable is returned when discovery or a call to the identity provider
// fails on the network or at the HTTP level.
var ErrOIDCUnavailable = errors.New("oidc provider unavailable")

// ErrOIDCInvalidToken is returned when the ID token fails verification (signature,
// issuer, audience, expiry or nonce).
var ErrOIDCInvalidToken = errors.New("oidc id token rejected")

// OIDCAuthRequest holds the per-flow values of an authorization request.
type OIDCAuthRequest struct {
	State, Nonce, CodeVerifier string
	// ForceLogin asks the provider for a fresh login (prompt=login, max_age=0).
	ForceLogin bool
}

// OIDCClaims are the verified claims the service uses from an ID token.
type OIDCClaims struct {
	Issuer, Subject string
	// Email is empty unless the provider marked it verified.
	Email             string
	PreferredUsername string
	// AuthTime is zero when the token carries no auth_time.
	AuthTime time.Time
}

// OIDCProvider is one configured OpenID Connect identity provider.
type OIDCProvider interface {
	ID() string
	Name() string
	Issuer() string
	AllowSignup() bool
	// AuthURL builds the authorization URL, running discovery on first use.
	AuthURL(ctx context.Context, req OIDCAuthRequest) (string, error)
	// Exchange trades the code for tokens and verifies the ID token against the nonce.
	Exchange(ctx context.Context, code, codeVerifier, nonce string) (*OIDCClaims, error)
}

// OIDCFlowMode is what a pending OIDC flow does once the provider calls back.
type OIDCFlowMode string

const (
	OIDCModeLogin  OIDCFlowMode = "login"
	OIDCModeLink   OIDCFlowMode = "link"
	OIDCModeStepUp OIDCFlowMode = "stepup"
)

// OIDCFlow is a pending authorization flow, stored under its state.
type OIDCFlow struct {
	Provider     string       `json:"provider"`
	Mode         OIDCFlowMode `json:"mode"`
	Nonce        string       `json:"nonce"`
	CodeVerifier string       `json:"code_verifier"`
	AccountID    uuid.UUID    `json:"account_id,omitempty"`
	SessionID    uuid.UUID    `json:"session_id,omitempty"`
}

// OIDCFlowStore keeps pending flows and step-up marks. Every error must be treated
// as a refusal: the callers fail closed.
type OIDCFlowStore interface {
	SaveFlow(ctx context.Context, state string, flow OIDCFlow, ttl time.Duration) error
	// TakeFlow reads and deletes the flow in one step. It returns nil, nil when the
	// state is unknown, expired or already taken.
	TakeFlow(ctx context.Context, state string) (*OIDCFlow, error)
	// MarkStepUp rejects uuid.Nil.
	MarkStepUp(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error
	// HasStepUp returns false, nil for uuid.Nil.
	HasStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error)
}
