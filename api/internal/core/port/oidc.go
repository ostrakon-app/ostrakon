package port

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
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
	// OIDCModeCLI is a login for the ostra CLI: the callback hands a one-time code to
	// the CLI's loopback redirect and never touches the browser's session.
	OIDCModeCLI OIDCFlowMode = "cli"
)

// OIDCReturn is the page a step-up flow comes back to. It is a closed set: the
// callback maps it to a fixed path, nothing from the client is ever a URL.
type OIDCReturn string

const (
	OIDCReturnSecurity OIDCReturn = "security"
	OIDCReturnDanger   OIDCReturn = "danger"
)

// Valid reports whether r is one of the known pages.
func (r OIDCReturn) Valid() bool { return r == OIDCReturnSecurity || r == OIDCReturnDanger }

// OIDCFlow is a pending authorization flow, stored under its state.
type OIDCFlow struct {
	Provider     string       `json:"provider"`
	Mode         OIDCFlowMode `json:"mode"`
	Nonce        string       `json:"nonce"`
	CodeVerifier string       `json:"code_verifier"`
	AccountID    uuid.UUID    `json:"account_id,omitempty"`
	SessionID    uuid.UUID    `json:"session_id,omitempty"`
	// Return is the page the callback comes back to (used by step-up flows); empty
	// reads as OIDCReturnSecurity.
	Return OIDCReturn `json:"return,omitempty"`
	// RedirectURI, CodeChallenge (PKCE S256) and CLIState are set on a cli flow only.
	RedirectURI   string `json:"redirect_uri,omitempty"`
	CodeChallenge string `json:"code_challenge,omitempty"`
	CLIState      string `json:"cli_state,omitempty"`
	// ClientIP and ClientUserAgent are the CLI's, from the start request (cli flows only).
	ClientIP        string `json:"client_ip,omitempty"`
	ClientUserAgent string `json:"client_user_agent,omitempty"`
}

// OIDCCLIPending is a CLI login the browser has authenticated and that waits for
// the user's confirmation, stored under the hash of its id. BinderHash is the hash
// of a secret kept in a cookie of that browser.
type OIDCCLIPending struct {
	AccountID       uuid.UUID             `json:"account_id"`
	Provider        string                `json:"provider"`
	RedirectURI     string                `json:"redirect_uri"`
	CLIState        string                `json:"cli_state"`
	Challenge       string                `json:"challenge"`
	Event           domain.LoginEventType `json:"event"`
	CreatedAt       time.Time             `json:"created_at"`
	ClientIP        string                `json:"client_ip,omitempty"`
	ClientUserAgent string                `json:"client_user_agent,omitempty"`
	BinderHash      string                `json:"binder_hash"`
}

// OIDCCLICode is what a one-time CLI code stands for, stored under the hash of the code.
type OIDCCLICode struct {
	AccountID   uuid.UUID             `json:"account_id"`
	Provider    string                `json:"provider"`
	Challenge   string                `json:"challenge"`
	RedirectURI string                `json:"redirect_uri"`
	Event       domain.LoginEventType `json:"event"`
}

// OIDCFlowStore keeps pending flows and step-up marks. Every error must be treated
// as a refusal: the callers fail closed.
type OIDCFlowStore interface {
	SaveFlow(ctx context.Context, state string, flow OIDCFlow, ttl time.Duration) error
	// TakeFlow reads and deletes the flow in one step. It returns nil, nil when the
	// state is unknown, expired or already taken.
	TakeFlow(ctx context.Context, state string) (*OIDCFlow, error)
	// SavePendingCLI stores a pending CLI approval under the hash of its id.
	SavePendingCLI(ctx context.Context, idHash string, p OIDCCLIPending, ttl time.Duration) error
	// GetPendingCLI reads a pending approval without consuming it. It returns
	// nil, nil when unknown or expired.
	GetPendingCLI(ctx context.Context, idHash string) (*OIDCCLIPending, error)
	// TakePendingCLI reads and deletes the approval in one step (nil, nil when absent).
	TakePendingCLI(ctx context.Context, idHash string) (*OIDCCLIPending, error)
	// SaveCLICode stores a CLI code under its hash.
	SaveCLICode(ctx context.Context, codeHash string, code OIDCCLICode, ttl time.Duration) error
	// TakeCLICode reads and deletes the code in one step. It returns nil, nil when
	// the hash is unknown, expired or already taken.
	TakeCLICode(ctx context.Context, codeHash string) (*OIDCCLICode, error)
	// MarkStepUp rejects uuid.Nil.
	MarkStepUp(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error
	// HasStepUp returns false, nil for uuid.Nil.
	HasStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error)
}
