// Package oidc adapts an OpenID Connect identity provider to port.OIDCProvider.
package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

var _ port.OIDCProvider = (*Provider)(nil)

// Provider is one configured OIDC provider. Discovery runs lazily on first use
// and is retried on the next call after a failure, so an unreachable provider
// never blocks the boot.
type Provider struct {
	cfg        config.OIDCProvider
	httpClient *http.Client
	oauth      oauth2.Config

	mu       sync.Mutex
	provider *gooidc.Provider
	verifier *gooidc.IDTokenVerifier
}

// defaultHTTPTimeout bounds every call to the provider when the caller passes no client.
const defaultHTTPTimeout = 10 * time.Second

// New builds a provider. The callback URL registered at the provider is
// redirectBaseURL + /api/v1/auth/oidc/<id>/callback.
func New(cfg config.OIDCProvider, redirectBaseURL string, httpClient *http.Client) *Provider {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Provider{
		cfg:        cfg,
		httpClient: httpClient,
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  redirectBaseURL + "/api/v1/auth/oidc/" + cfg.ID + "/callback",
			Scopes:       []string{gooidc.ScopeOpenID, "email", "profile"},
		},
	}
}

func (p *Provider) ID() string        { return p.cfg.ID }
func (p *Provider) Name() string      { return p.cfg.Name }
func (p *Provider) Issuer() string    { return p.cfg.Issuer }
func (p *Provider) AllowSignup() bool { return p.cfg.AllowSignup }

// discover returns the cached discovery result, running it when needed. The
// discovery context carries only the HTTP client: the key set it builds outlives
// the request.
func (p *Provider) discover() (*gooidc.Provider, *gooidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.provider != nil {
		return p.provider, p.verifier, nil
	}
	ctx := gooidc.ClientContext(context.Background(), p.httpClient)
	provider, err := gooidc.NewProvider(ctx, p.cfg.Issuer)
	if err != nil {
		return nil, nil, fmt.Errorf("oidc discovery for %s: %w: %w", p.cfg.ID, port.ErrOIDCUnavailable, err)
	}
	p.provider = provider
	p.verifier = provider.Verifier(&gooidc.Config{ClientID: p.cfg.ClientID})
	return p.provider, p.verifier, nil
}

func (p *Provider) AuthURL(_ context.Context, req port.OIDCAuthRequest) (string, error) {
	provider, _, err := p.discover()
	if err != nil {
		return "", err
	}
	oc := p.oauth
	oc.Endpoint = provider.Endpoint()
	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(req.CodeVerifier),
		oauth2.SetAuthURLParam("nonce", req.Nonce),
	}
	if req.ForceLogin {
		opts = append(opts,
			oauth2.SetAuthURLParam("prompt", "login"),
			oauth2.SetAuthURLParam("max_age", "0"),
		)
	}
	return oc.AuthCodeURL(req.State, opts...), nil
}

func (p *Provider) Exchange(ctx context.Context, code, codeVerifier, nonce string) (*port.OIDCClaims, error) {
	// An empty expected nonce would accept a token that carries none.
	if nonce == "" {
		return nil, fmt.Errorf("oidc %s: empty nonce: %w", p.cfg.ID, port.ErrOIDCInvalidToken)
	}
	provider, verifier, err := p.discover()
	if err != nil {
		return nil, err
	}
	oc := p.oauth
	oc.Endpoint = provider.Endpoint()

	tok, err := oc.Exchange(gooidc.ClientContext(ctx, p.httpClient), code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return nil, fmt.Errorf("oidc code exchange for %s: %w", p.cfg.ID, classifyExchangeError(err))
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok || rawID == "" {
		return nil, fmt.Errorf("oidc %s: no id_token in response: %w", p.cfg.ID, port.ErrOIDCInvalidToken)
	}

	idToken, err := verifier.Verify(gooidc.ClientContext(ctx, p.httpClient), rawID)
	if err != nil {
		return nil, fmt.Errorf("oidc %s: %w: %w", p.cfg.ID, port.ErrOIDCInvalidToken, err)
	}
	if idToken.Nonce != nonce {
		return nil, fmt.Errorf("oidc %s: nonce mismatch: %w", p.cfg.ID, port.ErrOIDCInvalidToken)
	}

	var extra struct {
		Email             string  `json:"email"`
		EmailVerified     bool    `json:"email_verified"`
		PreferredUsername string  `json:"preferred_username"`
		AuthTime          float64 `json:"auth_time"`
	}
	if err := idToken.Claims(&extra); err != nil {
		return nil, fmt.Errorf("oidc %s: read claims: %w: %w", p.cfg.ID, port.ErrOIDCInvalidToken, err)
	}

	claims := &port.OIDCClaims{
		Issuer:            idToken.Issuer,
		Subject:           idToken.Subject,
		PreferredUsername: extra.PreferredUsername,
	}
	if extra.EmailVerified {
		claims.Email = extra.Email
	}
	if extra.AuthTime > 0 {
		claims.AuthTime = time.Unix(int64(extra.AuthTime), 0)
	}
	return claims, nil
}

// classifyExchangeError wraps network failures and 5xx answers with
// port.ErrOIDCUnavailable. A refusal by the token endpoint (4xx) stays as is.
func classifyExchangeError(err error) error {
	var retrieve *oauth2.RetrieveError
	if errors.As(err, &retrieve) {
		if retrieve.Response != nil && retrieve.Response.StatusCode >= http.StatusInternalServerError {
			return fmt.Errorf("%w: %w", port.ErrOIDCUnavailable, err)
		}
		return err
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("%w: %w", port.ErrOIDCUnavailable, err)
	}
	return err
}
