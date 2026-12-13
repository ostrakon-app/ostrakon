package oidc_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/oidc"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/oidctest"
)

const (
	testClientID = "ostrakon"
	testNonce    = "nonce-1"
	testVerifier = "verifier-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func newProvider(t *testing.T, idp *oidctest.IdP) *oidc.Provider {
	t.Helper()
	return oidc.New(config.OIDCProvider{
		ID:           "keycloak",
		Name:         "Keycloak",
		Issuer:       idp.Issuer(),
		ClientID:     testClientID,
		ClientSecret: "s3cret",
		AllowSignup:  true,
	}, "https://ostrakon.example.test", &http.Client{Timeout: 5 * time.Second})
}

func TestProvider_Accessors(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)
	assert.Equal(t, "keycloak", p.ID())
	assert.Equal(t, "Keycloak", p.Name())
	assert.Equal(t, idp.Issuer(), p.Issuer())
	assert.True(t, p.AllowSignup())
}

func TestProvider_AuthURL(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)

	raw, err := p.AuthURL(context.Background(), port.OIDCAuthRequest{State: "st", Nonce: testNonce, CodeVerifier: testVerifier})
	require.NoError(t, err)
	u, err := url.Parse(raw)
	require.NoError(t, err)
	q := u.Query()

	assert.Equal(t, idp.Issuer()+"/authorize", u.Scheme+"://"+u.Host+u.Path)
	assert.Equal(t, "code", q.Get("response_type"))
	assert.Equal(t, testClientID, q.Get("client_id"))
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("code_challenge"))
	assert.NotContains(t, raw, testVerifier, "the verifier never travels in the authorization URL")
	assert.Equal(t, "st", q.Get("state"))
	assert.Equal(t, testNonce, q.Get("nonce"))
	assert.Equal(t, "openid email profile", q.Get("scope"))
	assert.Equal(t, "https://ostrakon.example.test/api/v1/auth/oidc/keycloak/callback", q.Get("redirect_uri"))
	assert.Empty(t, q.Get("prompt"))
	assert.Empty(t, q.Get("max_age"))

	forced, err := p.AuthURL(context.Background(), port.OIDCAuthRequest{State: "st", Nonce: testNonce, CodeVerifier: testVerifier, ForceLogin: true})
	require.NoError(t, err)
	fu, err := url.Parse(forced)
	require.NoError(t, err)
	assert.Equal(t, "login", fu.Query().Get("prompt"))
	assert.Equal(t, "0", fu.Query().Get("max_age"))
}

func TestProvider_Exchange_Valid(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)
	authTime := time.Now().Add(-30 * time.Second).Truncate(time.Second)

	claims := idp.Claims(testClientID, testNonce, "sub-1")
	claims["email"] = "alice@example.com"
	claims["email_verified"] = true
	claims["preferred_username"] = "alice"
	claims["auth_time"] = authTime.Unix()
	idp.NextToken(claims)

	got, err := p.Exchange(context.Background(), "code-1", testVerifier, testNonce)
	require.NoError(t, err)
	assert.Equal(t, idp.Issuer(), got.Issuer)
	assert.Equal(t, "sub-1", got.Subject)
	assert.Equal(t, "alice@example.com", got.Email)
	assert.Equal(t, "alice", got.PreferredUsername)
	assert.True(t, authTime.Equal(got.AuthTime), "auth_time %v want %v", got.AuthTime, authTime)

	reqs := idp.TokenRequests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "code-1", reqs[0].Get("code"))
	assert.Equal(t, testVerifier, reqs[0].Get("code_verifier"), "PKCE verifier is sent to the token endpoint")
}

func TestProvider_Exchange_Claims(t *testing.T) {
	cases := []struct {
		name   string
		extra  map[string]any
		email  string
		isZero bool
	}{
		{"email_verified false drops the email", map[string]any{"email": "a@example.com", "email_verified": false}, "", true},
		{"email_verified absent drops the email", map[string]any{"email": "a@example.com"}, "", true},
		{"email_verified true keeps the email", map[string]any{"email": "a@example.com", "email_verified": true}, "a@example.com", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idp := oidctest.New(t)
			p := newProvider(t, idp)
			claims := idp.Claims(testClientID, testNonce, "sub-1")
			for k, v := range tc.extra {
				claims[k] = v
			}
			idp.NextToken(claims)

			got, err := p.Exchange(context.Background(), "c", testVerifier, testNonce)
			require.NoError(t, err)
			assert.Equal(t, tc.email, got.Email)
			assert.True(t, got.AuthTime.IsZero(), "no auth_time claim gives a zero time")
		})
	}
}

func TestProvider_Exchange_RejectsToken(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(idp *oidctest.IdP, claims map[string]any)
	}{
		{"foreign key signature", func(idp *oidctest.IdP, _ map[string]any) { idp.SignWithForeignKey() }},
		{"wrong issuer", func(_ *oidctest.IdP, c map[string]any) { c["iss"] = "https://evil.example.test" }},
		{"wrong audience", func(_ *oidctest.IdP, c map[string]any) { c["aud"] = "other-client" }},
		{"expired", func(_ *oidctest.IdP, c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }},
		{"wrong nonce", func(_ *oidctest.IdP, c map[string]any) { c["nonce"] = "other-nonce" }},
		{"missing nonce", func(_ *oidctest.IdP, c map[string]any) { delete(c, "nonce") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idp := oidctest.New(t)
			p := newProvider(t, idp)
			claims := idp.Claims(testClientID, testNonce, "sub-1")
			tc.mutate(idp, claims)
			idp.NextToken(claims)

			got, err := p.Exchange(context.Background(), "c", testVerifier, testNonce)
			assert.ErrorIs(t, err, port.ErrOIDCInvalidToken)
			assert.Nil(t, got)
		})
	}
}

func TestProvider_Exchange_TokenEndpointRefusal(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)
	// No token queued: the fake IdP answers invalid_grant.
	_, err := p.Exchange(context.Background(), "bad-code", testVerifier, testNonce)
	require.Error(t, err)
	assert.NotErrorIs(t, err, port.ErrOIDCInvalidToken)
}

func TestProvider_DiscoveryDownThenUp(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)
	req := port.OIDCAuthRequest{State: "st", Nonce: testNonce, CodeVerifier: testVerifier}

	idp.SetDown(true)
	_, err := p.AuthURL(context.Background(), req)
	assert.ErrorIs(t, err, port.ErrOIDCUnavailable)

	_, err = p.Exchange(context.Background(), "c", testVerifier, testNonce)
	assert.ErrorIs(t, err, port.ErrOIDCUnavailable)

	idp.SetDown(false)
	_, err = p.AuthURL(context.Background(), req)
	assert.NoError(t, err, "discovery is retried after a failure")
}

func TestProvider_Exchange_RejectsEmptyExpectedNonce(t *testing.T) {
	idp := oidctest.New(t)
	p := newProvider(t, idp)
	// A token without a nonce would match an empty expected nonce.
	claims := idp.Claims(testClientID, "", "sub-1")
	delete(claims, "nonce")
	idp.NextToken(claims)

	got, err := p.Exchange(context.Background(), "c", testVerifier, "")

	assert.ErrorIs(t, err, port.ErrOIDCInvalidToken)
	assert.Nil(t, got)
	assert.Empty(t, idp.TokenRequests(), "the code is not even exchanged")
}
