package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// Error codes of the OIDC flows, each mapped 1:1 to the string the handler
// redirects or answers with.
var (
	ErrOIDCFailed               = errors.New("oidc_failed")
	ErrOIDCSignupDisabled       = errors.New("oidc_signup_disabled")
	ErrOIDCEmailRequired        = errors.New("oidc_email_required")
	ErrOIDCRegistrationConflict = errors.New("registration_conflict")
	ErrOIDCAlreadyLinked        = errors.New("oidc_already_linked")
	ErrOIDCProviderLinked       = errors.New("oidc_provider_already_linked")
	ErrOIDCStepUpFailed         = errors.New("oidc_stepup_failed")
	ErrStepUpRequired           = errors.New("stepup_required")
	ErrLastLoginMethod          = errors.New("last_login_method")
	// ErrPasswordAccount: step-up only exists for accounts without a password.
	ErrPasswordAccount = errors.New("password_account")
	// ErrCLIGrantInvalid: the CLI code is unknown, expired, used, or does not match
	// the verifier or redirect URI it was issued for (RFC 6749 invalid_grant).
	ErrCLIGrantInvalid = errors.New("invalid_grant")
	// ErrCLIStoreUnavailable: the code store failed, nothing is issued.
	ErrCLIStoreUnavailable = errors.New("cli code store unavailable")
	// ErrCLIRequestNotFound: the pending CLI approval is unknown, expired, decided,
	// or the cookie of the browser does not match it.
	ErrCLIRequestNotFound = errors.New("cli_request_not_found")
)

// InvalidCLIRequestError is a refused CLI login start: Message says which input.
type InvalidCLIRequestError struct{ Message string }

func (e *InvalidCLIRequestError) Error() string { return "invalid cli request: " + e.Message }

const (
	// oidcFlowTTL is how long a started flow stays valid.
	oidcFlowTTL = 10 * time.Minute
	// oidcStepUpTTL is how long a step-up mark lets sensitive actions through.
	oidcStepUpTTL = 5 * time.Minute
	// oidcAuthTimeWindow is how fresh the provider's auth_time must be for a step-up.
	oidcAuthTimeWindow = 2 * time.Minute
	// oidcCLICodeTTL is how long a one-time CLI code can be traded for a session.
	oidcCLICodeTTL = 60 * time.Second
	// oidcCLIPendingTTL is how long the user has to confirm a CLI login in the browser.
	oidcCLIPendingTTL = 5 * time.Minute
)

var (
	// cliChallengeRe is a base64url SHA-256 (43 chars, no padding).
	cliChallengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	cliVerifierRe  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
	cliStateRe     = regexp.MustCompile(`^[A-Za-z0-9._~-]{16,128}$`)
)

// OIDCService holds the OIDC login, signup, link and step-up rules.
type OIDCService struct {
	providers  []port.OIDCProvider
	byID       map[string]port.OIDCProvider
	flows      port.OIDCFlowStore
	accounts   port.AccountRepository
	identities port.AuthIdentityRepository
	tokens     port.RefreshTokenRepository
	auth       *AuthService
	events     *LoginEventService
	now        func() time.Time
	// signupClosed mirrors signup.enabled=false.
	signupClosed bool
}

// NewOIDCService creates the OIDC service. events may be nil (no audit log).
func NewOIDCService(
	providers []port.OIDCProvider,
	flows port.OIDCFlowStore,
	accounts port.AccountRepository,
	identities port.AuthIdentityRepository,
	refreshTokens port.RefreshTokenRepository,
	auth *AuthService,
	events *LoginEventService,
) *OIDCService {
	byID := make(map[string]port.OIDCProvider, len(providers))
	for _, p := range providers {
		byID[p.ID()] = p
	}
	return &OIDCService{
		providers:  providers,
		byID:       byID,
		flows:      flows,
		accounts:   accounts,
		identities: identities,
		tokens:     refreshTokens,
		auth:       auth,
		events:     events,
		now:        time.Now,
	}
}

// WithSignupClosed refuses every SSO signup (signup.enabled=false), whatever the
// provider's ALLOW_SIGNUP says.
func (s *OIDCService) WithSignupClosed() *OIDCService {
	s.signupClosed = true
	return s
}

// Providers returns the configured providers in config order.
func (s *OIDCService) Providers() []port.OIDCProvider { return s.providers }

// Provider returns a configured provider by id.
func (s *OIDCService) Provider(id string) (port.OIDCProvider, bool) {
	p, ok := s.byID[id]
	return p, ok
}

// Start creates a flow and returns its state and the provider's authorization
// URL. accountID and sessionID are zero for login; link and step-up need both.
func (s *OIDCService) Start(ctx context.Context, providerID string, mode port.OIDCFlowMode, accountID, sessionID uuid.UUID) (string, string, error) {
	return s.start(ctx, providerID, mode, port.OIDCReturnSecurity, accountID, sessionID, nil)
}

// StartCLI starts a login flow for the ostra CLI. redirectURI must be a loopback
// URL (RFC 8252), challenge the PKCE S256 challenge, cliState the CLI's own state.
// An *InvalidCLIRequestError says which input is refused.
func (s *OIDCService) StartCLI(ctx context.Context, providerID, redirectURI, challenge, cliState string, client domain.ClientInfo) (string, string, error) {
	if err := validateLoopbackRedirect(redirectURI); err != nil {
		return "", "", err
	}
	if !cliChallengeRe.MatchString(challenge) {
		return "", "", &InvalidCLIRequestError{Message: "code_challenge must be a 43 character base64url SHA-256"}
	}
	if !cliStateRe.MatchString(cliState) {
		return "", "", &InvalidCLIRequestError{Message: "state must be 16 to 128 URL-safe characters"}
	}
	return s.start(ctx, providerID, port.OIDCModeCLI, port.OIDCReturnSecurity, uuid.Nil, uuid.Nil, func(f *port.OIDCFlow) {
		f.RedirectURI = redirectURI
		f.CodeChallenge = challenge
		f.CLIState = cliState
		f.ClientIP = client.IP
		f.ClientUserAgent = client.UserAgent
	})
}

// validateLoopbackRedirect accepts http://127.0.0.1:<port>/ and http://[::1]:<port>/
// only: no localhost (RFC 8252 section 8.3), no userinfo, query or fragment.
func validateLoopbackRedirect(raw string) error {
	bad := func(msg string) error { return &InvalidCLIRequestError{Message: "redirect_uri " + msg} }
	// url.Parse accepts a bare "#" or "?"; the raw string must not carry them at all.
	if !strings.HasPrefix(raw, "http://") || len(raw) > 64 || strings.ContainsAny(raw, "?#@\\") {
		return bad("must be http://127.0.0.1:<port>/ or http://[::1]:<port>/")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return bad("must be http://127.0.0.1:<port>/ or http://[::1]:<port>/")
	}
	if h := u.Hostname(); h != "127.0.0.1" && h != "::1" {
		return bad("host must be 127.0.0.1 or [::1]")
	}
	// The host:port form must be canonical: "[::1]" or "127.0.0.1" plus a plain port.
	n, err := strconv.Atoi(u.Port())
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != u.Port() || u.Host != hostPort(u.Hostname(), u.Port()) {
		return bad("needs a port between 1 and 65535")
	}
	if u.Path != "/" {
		return bad("path must be /")
	}
	return nil
}

func hostPort(host, p string) string {
	if host == "::1" {
		host = "[::1]"
	}
	return host + ":" + p
}

func (s *OIDCService) start(ctx context.Context, providerID string, mode port.OIDCFlowMode, ret port.OIDCReturn, accountID, sessionID uuid.UUID, decorate func(*port.OIDCFlow)) (string, string, error) {
	provider, ok := s.Provider(providerID)
	if !ok {
		return "", "", ErrOIDCFailed
	}
	if mode != port.OIDCModeLogin && mode != port.OIDCModeCLI && (accountID == uuid.Nil || sessionID == uuid.Nil) {
		return "", "", ErrStepUpRequired
	}

	state, err := randomURLToken()
	if err != nil {
		return "", "", fmt.Errorf("oidc.Start: %w", err)
	}
	nonce, err := randomURLToken()
	if err != nil {
		return "", "", fmt.Errorf("oidc.Start: %w", err)
	}
	verifier := oauth2.GenerateVerifier()

	// Build the URL first: an unreachable provider must not leave a pending flow.
	authURL, err := provider.AuthURL(ctx, port.OIDCAuthRequest{
		State:        state,
		Nonce:        nonce,
		CodeVerifier: verifier,
		ForceLogin:   mode == port.OIDCModeStepUp,
	})
	if err != nil {
		return "", "", fmt.Errorf("oidc.Start: %w", err)
	}

	flow := port.OIDCFlow{
		Provider:     providerID,
		Mode:         mode,
		Nonce:        nonce,
		CodeVerifier: verifier,
		AccountID:    accountID,
		SessionID:    sessionID,
		Return:       ret,
	}
	if decorate != nil {
		decorate(&flow)
	}
	if err := s.flows.SaveFlow(ctx, state, flow, oidcFlowTTL); err != nil {
		return "", "", fmt.Errorf("oidc.Start: %w", err)
	}
	return state, authURL, nil
}

// StartStepUp starts a step-up flow for an account without a password, through a
// provider the account is linked to; ret is the page the callback comes back to.
// ErrPasswordAccount when it has a password;
// a wrapped port.ErrIdentityNotFound when it is not linked to that provider.
func (s *OIDCService) StartStepUp(ctx context.Context, accountID, sessionID uuid.UUID, providerID string, ret port.OIDCReturn) (string, string, error) {
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return "", "", fmt.Errorf("oidc.StartStepUp: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return "", "", ErrAccountNotFound
	}
	if account.HasPassword() {
		return "", "", ErrPasswordAccount
	}
	identities, err := s.identities.ListByAccount(ctx, accountID)
	if err != nil {
		return "", "", fmt.Errorf("oidc.StartStepUp: %w", err)
	}
	linked := false
	for _, identity := range identities {
		if identity.Provider == providerID {
			linked = true
			break
		}
	}
	if !linked {
		return "", "", fmt.Errorf("oidc.StartStepUp: %w", port.ErrIdentityNotFound)
	}
	return s.start(ctx, providerID, port.OIDCModeStepUp, ret, accountID, sessionID, nil)
}

// CallbackInput is what the callback handler read from the request.
type CallbackInput struct {
	ProviderID, CookieState, QueryState, Code, IdPError string
	// CLICookieState is the state cookie of CLI flows, apart from CookieState so
	// that a CLI flow never replaces the browser's own.
	CLICookieState string
	// RefreshToken is the raw refresh cookie, may be empty.
	RefreshToken string
	Client       domain.ClientInfo
}

// CallbackResult is the outcome of a successful callback.
type CallbackResult struct {
	Mode port.OIDCFlowMode
	// Login is set on a login success.
	Login *LoginResult
	// Silent is set when the user declined at the provider (access_denied): the
	// handler returns to where the flow started without an error.
	Silent bool
	// Return is the page a step-up flow came from.
	Return port.OIDCReturn
	// CLI is set for a cli flow, on success and when the user declined (Silent).
	CLI *CLICallback
}

// CLICallback tells the handler what to do with a cli flow. When the user declined
// at the provider (Silent), the browser goes back to RedirectURI with State. On
// success the login waits for the user's confirmation in the SPA: Req is the id of
// the pending approval, Binder the secret that goes in a cookie of this browser.
type CLICallback struct {
	RedirectURI, State string
	Req, Binder        string
}

// OIDCFlowError is a callback failure once the flow has been taken from the
// store: Mode tells the handler where the flow started. Failures before that
// point (no cookie, unknown state) are returned bare.
type OIDCFlowError struct {
	Mode port.OIDCFlowMode
	// Return is the page a step-up flow came from.
	Return port.OIDCReturn
	// RedirectURI and CLIState are set for a cli flow: the failure goes to the CLI.
	RedirectURI, CLIState string
	Err                   error
}

func (e *OIDCFlowError) Error() string { return e.Err.Error() }
func (e *OIDCFlowError) Unwrap() error { return e.Err }

// Callback completes a flow. The order of the checks is part of the contract: a
// request without the matching state cookie never reaches the store, and nothing
// reaches the provider's token endpoint before the state is consumed. An error
// after the flow was taken is an *OIDCFlowError.
func (s *OIDCService) Callback(ctx context.Context, in CallbackInput) (*CallbackResult, error) {
	var taken *port.OIDCFlow
	res, err := s.callback(ctx, in, &taken)
	if err != nil && taken != nil {
		return nil, &OIDCFlowError{
			Mode: taken.Mode, Return: flowReturn(taken), RedirectURI: taken.RedirectURI, CLIState: taken.CLIState, Err: err,
		}
	}
	return res, err
}

func (s *OIDCService) callback(ctx context.Context, in CallbackInput, taken **port.OIDCFlow) (*CallbackResult, error) {
	// 1. A state cookie binds the flow to the browser that started it. One of the
	// two must match before the store is read; which one is checked once the mode is known.
	browserOK := in.CookieState != "" && subtle.ConstantTimeCompare([]byte(in.CookieState), []byte(in.QueryState)) == 1
	cliOK := in.CLICookieState != "" && subtle.ConstantTimeCompare([]byte(in.CLICookieState), []byte(in.QueryState)) == 1
	if !browserOK && !cliOK {
		return nil, ErrOIDCFailed
	}

	// 2. A state works once.
	flow, err := s.flows.TakeFlow(ctx, in.QueryState)
	if err != nil {
		slog.Warn("oidc callback: flow store failed", "provider", in.ProviderID, "error", err)
		return nil, ErrOIDCFailed
	}
	if flow == nil {
		return nil, ErrOIDCFailed
	}
	*taken = flow
	if (flow.Mode == port.OIDCModeCLI && !cliOK) || (flow.Mode != port.OIDCModeCLI && !browserOK) {
		return nil, ErrOIDCFailed
	}
	if flow.Provider != in.ProviderID {
		return nil, ErrOIDCFailed
	}
	provider, ok := s.Provider(flow.Provider)
	if !ok {
		return nil, ErrOIDCFailed
	}

	// 3. The user declined, or the provider refused.
	if in.IdPError == "access_denied" {
		res := &CallbackResult{Mode: flow.Mode, Return: flowReturn(flow), Silent: true}
		if flow.Mode == port.OIDCModeCLI {
			res.CLI = &CLICallback{RedirectURI: flow.RedirectURI, State: flow.CLIState}
		}
		return res, nil
	}
	if in.IdPError != "" {
		slog.Warn("oidc callback: provider returned an error", "provider", provider.ID(), "error", in.IdPError)
		return nil, ErrOIDCFailed
	}

	// 4. Code exchange and ID token checks.
	claims, err := provider.Exchange(ctx, in.Code, flow.CodeVerifier, flow.Nonce)
	if err != nil {
		slog.Warn("oidc callback: exchange failed", "provider", provider.ID(), "error", err)
		return nil, ErrOIDCFailed
	}
	if claims.Subject == "" || claims.Issuer != provider.Issuer() {
		slog.Error("oidc callback: unexpected claims", "provider", provider.ID(), "issuer", claims.Issuer)
		return nil, ErrOIDCFailed
	}

	switch flow.Mode {
	case port.OIDCModeLogin:
		login, err := s.completeLogin(ctx, provider, claims, in)
		if err != nil {
			return nil, err
		}
		return &CallbackResult{Mode: flow.Mode, Login: login}, nil
	case port.OIDCModeCLI:
		req, binder, err := s.completeCLI(ctx, provider, claims, flow)
		if err != nil {
			return nil, err
		}
		return &CallbackResult{Mode: flow.Mode, CLI: &CLICallback{RedirectURI: flow.RedirectURI, State: flow.CLIState, Req: req, Binder: binder}}, nil
	case port.OIDCModeLink, port.OIDCModeStepUp:
		if err := s.checkFlowSession(ctx, flow, in.RefreshToken); err != nil {
			return nil, err
		}
		if flow.Mode == port.OIDCModeLink {
			err = s.completeLink(ctx, provider, claims, flow, in.Client)
		} else {
			err = s.completeStepUp(ctx, provider, claims, flow)
		}
		if err != nil {
			return nil, err
		}
		return &CallbackResult{Mode: flow.Mode, Return: flowReturn(flow)}, nil
	default:
		return nil, ErrOIDCFailed
	}
}

// flowReturn is the page a flow came back to: security unless it says otherwise,
// and for flows stored before the field existed.
func flowReturn(flow *port.OIDCFlow) port.OIDCReturn {
	if flow.Return.Valid() {
		return flow.Return
	}
	return port.OIDCReturnSecurity
}

// completeLogin logs in the account of a known identity, or signs a new one up.
func (s *OIDCService) completeLogin(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims, in CallbackInput) (*LoginResult, error) {
	account, event, err := s.resolveAccount(ctx, provider, claims)
	if err != nil {
		return nil, err
	}
	return s.issueIdentitySession(ctx, provider, account, event, in)
}

// resolveAccount finds the account of a verified identity, or signs a new one up,
// and says which event the login is. It issues nothing.
func (s *OIDCService) resolveAccount(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims) (*domain.Account, domain.LoginEventType, error) {
	identity, err := s.identities.GetByProviderSubject(ctx, provider.ID(), claims.Subject)
	if err != nil {
		slog.Warn("oidc login: identity lookup failed", "provider", provider.ID(), "error", err)
		return nil, "", ErrOIDCFailed
	}
	if identity != nil {
		account, err := s.identityAccount(ctx, provider, identity)
		return account, domain.LoginEventOIDCLogin, err
	}

	account, identity, err := s.signup(ctx, provider, claims)
	if err != nil {
		if errors.Is(err, port.ErrIdentityTaken) {
			// A concurrent callback created the identity first: log that account in.
			identity, err = s.identities.GetByProviderSubject(ctx, provider.ID(), claims.Subject)
			if err != nil || identity == nil {
				return nil, "", ErrOIDCFailed
			}
			account, err := s.identityAccount(ctx, provider, identity)
			return account, domain.LoginEventOIDCLogin, err
		}
		return nil, "", err
	}
	return account, domain.LoginEventOIDCSignup, nil
}

// identityAccount returns the account that owns a stored identity.
func (s *OIDCService) identityAccount(ctx context.Context, provider port.OIDCProvider, identity *domain.AuthIdentity) (*domain.Account, error) {
	// The provider id now points at another issuer: the stored sub means nothing.
	if identity.Issuer != provider.Issuer() {
		slog.Error("oidc login: identity issuer differs from the configured issuer",
			"provider", provider.ID(), "stored_issuer", identity.Issuer, "configured_issuer", provider.Issuer())
		return nil, ErrOIDCFailed
	}
	account, err := s.accounts.GetByID(ctx, identity.AccountID)
	if err != nil {
		slog.Warn("oidc login: account lookup failed", "provider", provider.ID(), "error", err)
		return nil, ErrOIDCFailed
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrOIDCFailed
	}
	return account, nil
}

// completeCLI resolves the account like a login and stores a pending approval for
// it: the user confirms in the browser before any code is made. The browser's own
// session is not touched and no session is issued here.
func (s *OIDCService) completeCLI(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims, flow *port.OIDCFlow) (string, string, error) {
	account, event, err := s.resolveAccount(ctx, provider, claims)
	if err != nil {
		return "", "", err
	}
	req, err := randomURLToken()
	if err != nil {
		slog.Error("oidc cli: id generation failed", "provider", provider.ID(), "error", err)
		return "", "", ErrOIDCFailed
	}
	binder, err := randomURLToken()
	if err != nil {
		slog.Error("oidc cli: binder generation failed", "provider", provider.ID(), "error", err)
		return "", "", ErrOIDCFailed
	}
	err = s.flows.SavePendingCLI(ctx, HashSHA256(req), port.OIDCCLIPending{
		AccountID:       account.ID,
		Provider:        provider.ID(),
		RedirectURI:     flow.RedirectURI,
		CLIState:        flow.CLIState,
		Challenge:       flow.CodeChallenge,
		Event:           event,
		CreatedAt:       s.now(),
		ClientIP:        flow.ClientIP,
		ClientUserAgent: flow.ClientUserAgent,
		BinderHash:      HashSHA256(binder),
	}, oidcCLIPendingTTL)
	if err != nil {
		slog.Warn("oidc cli: saving the approval failed", "provider", provider.ID(), "error", err)
		return "", "", ErrOIDCFailed
	}
	return req, binder, nil
}

// CLIApproval is what the confirmation page shows.
type CLIApproval struct {
	Username    string
	DisplayName string
	Provider    string // display name of the provider
	CreatedAt   time.Time
}

// CLIDecision is the outcome of a confirmation: the loopback target of the CLI
// with either a code (approved) or error=access_denied (cancelled).
type CLIDecision struct {
	RedirectURI, State, Code string
	Denied                   bool
}

// pendingCLI reads the pending approval and checks it belongs to the browser that
// holds binder, without consuming it. Anything else is ErrCLIRequestNotFound.
func (s *OIDCService) pendingCLI(ctx context.Context, req, binder string) (*port.OIDCCLIPending, error) {
	if req == "" || binder == "" {
		return nil, ErrCLIRequestNotFound
	}
	p, err := s.flows.GetPendingCLI(ctx, HashSHA256(req))
	if err != nil {
		slog.Warn("oidc cli confirm: store failed", "error", err)
		return nil, ErrCLIStoreUnavailable
	}
	if p == nil || subtle.ConstantTimeCompare([]byte(HashSHA256(binder)), []byte(p.BinderHash)) != 1 {
		return nil, ErrCLIRequestNotFound
	}
	return p, nil
}

// cliAccount returns the account of an approval, nil when gone or pending deletion.
func (s *OIDCService) cliAccount(ctx context.Context, p *port.OIDCCLIPending) (*domain.Account, error) {
	account, err := s.accounts.GetByID(ctx, p.AccountID)
	if err != nil {
		return nil, fmt.Errorf("oidc.cliAccount: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrCLIRequestNotFound
	}
	return account, nil
}

// LookupCLIApproval returns what the confirmation page shows. It consumes nothing.
func (s *OIDCService) LookupCLIApproval(ctx context.Context, req, binder string) (*CLIApproval, error) {
	p, err := s.pendingCLI(ctx, req, binder)
	if err != nil {
		return nil, err
	}
	account, err := s.cliAccount(ctx, p)
	if err != nil {
		return nil, err
	}
	name := p.Provider
	if provider, ok := s.Provider(p.Provider); ok {
		name = provider.Name()
	}
	approval := &CLIApproval{Provider: name, CreatedAt: p.CreatedAt}
	if account.Username != nil {
		approval.Username = *account.Username
	}
	if account.DisplayName != nil {
		approval.DisplayName = *account.DisplayName
	}
	return approval, nil
}

// DecideCLIApproval settles a pending approval once. Approving creates the
// one-time code (the only place it is made); cancelling hands back access_denied.
// The approval is consumed by the decision. ErrCLIRequestNotFound when it is
// unknown, expired, already decided or the binder does not match,
// ErrCLIStoreUnavailable when the store fails.
func (s *OIDCService) DecideCLIApproval(ctx context.Context, req, binder string, approve bool) (*CLIDecision, error) {
	if _, err := s.pendingCLI(ctx, req, binder); err != nil {
		return nil, err
	}
	// The decision counts once, even when two requests race.
	p, err := s.flows.TakePendingCLI(ctx, HashSHA256(req))
	if err != nil {
		slog.Warn("oidc cli confirm: store failed", "error", err)
		return nil, ErrCLIStoreUnavailable
	}
	if p == nil {
		return nil, ErrCLIRequestNotFound
	}
	if !approve {
		return &CLIDecision{RedirectURI: p.RedirectURI, State: p.CLIState, Denied: true}, nil
	}
	account, err := s.cliAccount(ctx, p)
	if err != nil {
		return nil, err
	}
	code, err := randomURLToken()
	if err != nil {
		return nil, fmt.Errorf("oidc.DecideCLIApproval: %w", err)
	}
	err = s.flows.SaveCLICode(ctx, HashSHA256(code), port.OIDCCLICode{
		AccountID:   account.ID,
		Provider:    p.Provider,
		Challenge:   p.Challenge,
		RedirectURI: p.RedirectURI,
		Event:       p.Event,
	}, oidcCLICodeTTL)
	if err != nil {
		slog.Warn("oidc cli confirm: saving the code failed", "provider", p.Provider, "error", err)
		return nil, ErrCLIStoreUnavailable
	}
	return &CLIDecision{RedirectURI: p.RedirectURI, State: p.CLIState, Code: code}, nil
}

// CLITokenInput is a trade of a CLI code for a session.
type CLITokenInput struct {
	Code, CodeVerifier, RedirectURI string
	// Client is the CLI's own IP and user agent, never the browser's.
	Client domain.ClientInfo
}

// ExchangeCLICode trades a one-time CLI code for a session. The code is spent
// whatever the outcome. ErrCLIGrantInvalid for anything wrong with the grant,
// ErrCLIStoreUnavailable when the store fails.
func (s *OIDCService) ExchangeCLICode(ctx context.Context, in CLITokenInput) (*LoginResult, error) {
	stored, err := s.flows.TakeCLICode(ctx, HashSHA256(in.Code))
	if err != nil {
		slog.Warn("oidc cli token: code store failed", "error", err)
		return nil, ErrCLIStoreUnavailable
	}
	if stored == nil {
		return nil, ErrCLIGrantInvalid
	}
	if !cliVerifierRe.MatchString(in.CodeVerifier) || subtle.ConstantTimeCompare([]byte(in.RedirectURI), []byte(stored.RedirectURI)) != 1 {
		return nil, ErrCLIGrantInvalid
	}
	sum := sha256.Sum256([]byte(in.CodeVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(challenge), []byte(stored.Challenge)) != 1 {
		return nil, ErrCLIGrantInvalid
	}

	account, err := s.accounts.GetByID(ctx, stored.AccountID)
	if err != nil {
		return nil, fmt.Errorf("oidc.ExchangeCLICode: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return nil, ErrCLIGrantInvalid
	}
	result, err := s.auth.issueSession(ctx, account, in.Client)
	if err != nil {
		return nil, fmt.Errorf("oidc.ExchangeCLICode: %w", err)
	}
	if s.events != nil {
		_ = s.events.RecordWithMetadata(ctx, account.ID, stored.Event, true, in.Client,
			map[string]string{"provider": stored.Provider, "client": "ostra"})
	}
	return result, nil
}

// issueIdentitySession replaces the browser's current session, if any, by a new
// one for the account, and records the login event.
func (s *OIDCService) issueIdentitySession(ctx context.Context, provider port.OIDCProvider, account *domain.Account, event domain.LoginEventType, in CallbackInput) (*LoginResult, error) {
	if in.RefreshToken != "" {
		// A session that cannot be checked is not skipped: it could stay alive next
		// to the new one. Fail closed, no session is issued.
		rt, err := s.liveSession(ctx, in.RefreshToken)
		if err != nil {
			slog.Warn("oidc login: previous session lookup failed", "provider", provider.ID(), "error", err)
			return nil, ErrOIDCFailed
		}
		if rt != nil {
			if err := s.auth.Logout(ctx, in.RefreshToken, in.Client); err != nil {
				slog.Warn("oidc login: previous session not revoked", "provider", provider.ID(), "error", err)
			}
		}
	}
	result, err := s.auth.issueSession(ctx, account, in.Client)
	if err != nil {
		slog.Error("oidc login: issuing the session failed", "provider", provider.ID(), "error", err)
		return nil, ErrOIDCFailed
	}
	s.record(ctx, account.ID, event, provider.ID(), in.Client)
	return result, nil
}

// allPlans are every plan an account can be on, to ask whether any account exists.
var allPlans = []domain.PlanTier{domain.PlanFree, domain.PlanPremium, domain.PlanEnterprise, domain.PlanAdmin}

// signup creates an SSO-only account and its identity, in the order of the spec
// checks, with the default plan. It never creates the first account of an empty
// instance: that one is the admin, and must be the owner's (password register).
func (s *OIDCService) signup(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims) (*domain.Account, *domain.AuthIdentity, error) {
	if s.signupClosed || !provider.AllowSignup() {
		return nil, nil, ErrOIDCSignupDisabled
	}
	hasAccount, err := s.accounts.HasAccountOnPlans(ctx, allPlans)
	if err != nil {
		slog.Warn("oidc signup: instance check failed", "provider", provider.ID(), "error", err)
		return nil, nil, ErrOIDCFailed
	}
	if !hasAccount {
		return nil, nil, ErrOIDCSignupDisabled
	}
	email, err := domain.NormalizeEmail(claims.Email)
	if err != nil {
		return nil, nil, ErrOIDCEmailRequired
	}
	taken, err := s.accounts.EmailExists(ctx, email)
	if err != nil {
		slog.Warn("oidc signup: email lookup failed", "provider", provider.ID(), "error", err)
		return nil, nil, ErrOIDCFailed
	}
	if taken {
		return nil, nil, ErrOIDCRegistrationConflict
	}

	// The unique index decides: one retry after a lost username race.
	for attempt := 0; attempt < 2; attempt++ {
		username, err := DeriveUsername(*claims, func(u string) (bool, error) {
			return s.accounts.UsernameExists(ctx, u)
		})
		if err != nil {
			slog.Warn("oidc signup: username derivation failed", "provider", provider.ID(), "error", err)
			return nil, nil, ErrOIDCFailed
		}
		account := domain.NewAccount(username, email, nil)
		identity := domain.NewAuthIdentity(account.ID, provider.ID(), claims.Issuer, claims.Subject, &email)

		err = s.identities.CreateAccountWithIdentity(ctx, account, identity)
		switch {
		case err == nil:
			return account, identity, nil
		case errors.Is(err, port.ErrIdentityTaken):
			return nil, nil, err
		case errors.Is(err, port.ErrEmailTaken):
			return nil, nil, ErrOIDCRegistrationConflict
		case errors.Is(err, port.ErrUsernameTaken):
			continue
		default:
			slog.Warn("oidc signup: account creation failed", "provider", provider.ID(), "error", err)
			return nil, nil, ErrOIDCFailed
		}
	}
	return nil, nil, ErrOIDCFailed
}

// checkFlowSession verifies that the request carries the refresh cookie of the
// live session that started a link or step-up flow.
func (s *OIDCService) checkFlowSession(ctx context.Context, flow *port.OIDCFlow, rawRefresh string) error {
	if flow.AccountID == uuid.Nil || flow.SessionID == uuid.Nil || rawRefresh == "" {
		return ErrOIDCFailed
	}
	rt, err := s.liveSession(ctx, rawRefresh)
	if err != nil || rt == nil {
		return ErrOIDCFailed
	}
	if rt.AccountID != flow.AccountID || rt.FamilyID != flow.SessionID {
		return ErrOIDCFailed
	}
	account, err := s.accounts.GetByID(ctx, flow.AccountID)
	if err != nil || account == nil || account.IsPendingDeletion() {
		return ErrOIDCFailed
	}
	return nil
}

// liveSession returns the refresh token of a usable session, or nil when the
// token is unknown, spent, expired, or its session was revoked.
func (s *OIDCService) liveSession(ctx context.Context, rawRefresh string) (*domain.RefreshToken, error) {
	rt, err := s.tokens.GetByHash(ctx, HashSHA256(rawRefresh))
	if err != nil {
		return nil, fmt.Errorf("oidc.liveSession: %w", err)
	}
	if rt == nil || !rt.IsValid() {
		return nil, nil
	}
	revoked, err := s.auth.isSessionFamilyRevoked(ctx, rt.FamilyID)
	if err != nil {
		return nil, fmt.Errorf("oidc.liveSession: %w", err)
	}
	if revoked {
		return nil, nil
	}
	return rt, nil
}

func (s *OIDCService) completeLink(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims, flow *port.OIDCFlow, client domain.ClientInfo) error {
	existing, err := s.identities.GetByProviderSubject(ctx, provider.ID(), claims.Subject)
	if err != nil {
		slog.Warn("oidc link: identity lookup failed", "provider", provider.ID(), "error", err)
		return ErrOIDCFailed
	}
	if existing != nil {
		if existing.AccountID != flow.AccountID {
			return ErrOIDCAlreadyLinked
		}
		if existing.Issuer != provider.Issuer() {
			slog.Error("oidc link: identity issuer differs from the configured issuer", "provider", provider.ID())
			return ErrOIDCFailed
		}
		return nil // already linked to this account
	}

	// Same rule as signup: the email is stored normalized, and dropped when it is not valid.
	var email *string
	if normalized, err := domain.NormalizeEmail(claims.Email); err == nil {
		email = &normalized
	}
	identity := domain.NewAuthIdentity(flow.AccountID, provider.ID(), claims.Issuer, claims.Subject, email)
	switch err := s.identities.Create(ctx, identity); {
	case err == nil:
	case errors.Is(err, port.ErrIdentityTaken):
		return ErrOIDCAlreadyLinked
	case errors.Is(err, port.ErrProviderAlreadyLinked):
		return ErrOIDCProviderLinked
	default:
		slog.Warn("oidc link: identity creation failed", "provider", provider.ID(), "error", err)
		return ErrOIDCFailed
	}
	s.record(ctx, flow.AccountID, domain.LoginEventOIDCLink, provider.ID(), client)
	return nil
}

func (s *OIDCService) completeStepUp(ctx context.Context, provider port.OIDCProvider, claims *port.OIDCClaims, flow *port.OIDCFlow) error {
	identity, err := s.identities.GetByProviderSubject(ctx, provider.ID(), claims.Subject)
	if err != nil {
		slog.Warn("oidc stepup: identity lookup failed", "provider", provider.ID(), "error", err)
		return ErrOIDCFailed
	}
	if identity == nil || identity.AccountID != flow.AccountID || identity.Issuer != provider.Issuer() {
		return ErrOIDCStepUpFailed
	}
	// The provider must have just authenticated the user: a reused provider
	// session proves nothing about the person holding the access token.
	if claims.AuthTime.IsZero() || s.now().Sub(claims.AuthTime) > oidcAuthTimeWindow || claims.AuthTime.After(s.now().Add(oidcAuthTimeWindow)) {
		return ErrOIDCStepUpFailed
	}
	if err := s.flows.MarkStepUp(ctx, flow.SessionID, oidcStepUpTTL); err != nil {
		slog.Warn("oidc stepup: marking failed", "provider", provider.ID(), "error", err)
		return ErrOIDCFailed
	}
	return nil
}

// Unlink removes the account's identity at a provider. It refuses to remove the
// last usable login method of an account without a password; identities at
// providers no longer configured do not count as usable.
func (s *OIDCService) Unlink(ctx context.Context, accountID uuid.UUID, providerID string, client domain.ClientInfo) error {
	usable := make([]string, 0, len(s.providers))
	for _, p := range s.providers {
		usable = append(usable, p.ID())
	}
	if err := s.identities.DeleteGuarded(ctx, accountID, providerID, usable); err != nil {
		if errors.Is(err, port.ErrLastLoginMethod) {
			return ErrLastLoginMethod
		}
		return fmt.Errorf("oidc.Unlink: %w", err)
	}
	s.record(ctx, accountID, domain.LoginEventOIDCUnlink, providerID, client)
	return nil
}

// RequireConfirmation proves a sensitive action: the password when the account
// has one, else a step-up mark on the current session. Anything that cannot be
// checked is a refusal.
func (s *OIDCService) RequireConfirmation(ctx context.Context, accountID, sessionID uuid.UUID, password string) error {
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("oidc.RequireConfirmation: %w", err)
	}
	if account == nil || account.IsPendingDeletion() {
		return ErrAccountNotFound
	}
	if account.HasPassword() {
		valid, err := VerifyArgon2(password, *account.PasswordHash, s.auth.cfg)
		if err != nil || !valid {
			return ErrInvalidCredentials
		}
		return nil
	}
	if sessionID == uuid.Nil {
		return ErrStepUpRequired
	}
	marked, err := s.flows.HasStepUp(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("oidc.RequireConfirmation: %w", err)
	}
	if !marked {
		return ErrStepUpRequired
	}
	return nil
}

// record writes an OIDC audit event. It is best effort, like the other events.
func (s *OIDCService) record(ctx context.Context, accountID uuid.UUID, event domain.LoginEventType, providerID string, client domain.ClientInfo) {
	if s.events == nil {
		return
	}
	_ = s.events.RecordWithMetadata(ctx, accountID, event, true, client, map[string]string{"provider": providerID})
}

// randomURLToken returns 32 random bytes, base64url without padding.
func randomURLToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
