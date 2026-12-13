// Package oidctest provides a fake OpenID Connect identity provider for tests.
package oidctest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const keyID = "test-key"

// IdP is an httptest server that serves discovery, a JWKS and a token endpoint.
type IdP struct {
	Server *httptest.Server

	mu       sync.Mutex
	key      *rsa.PrivateKey
	foreign  *rsa.PrivateKey
	next     map[string]any
	useOther bool
	down     bool
	requests []url.Values
}

// New starts a fake IdP, closed at the end of the test.
func New(t *testing.T) *IdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("oidctest: generate key: %v", err)
	}
	foreign, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("oidctest: generate foreign key: %v", err)
	}
	idp := &IdP{key: key, foreign: foreign}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", idp.discovery)
	mux.HandleFunc("/jwks", idp.jwks)
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/token", idp.token)
	idp.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idp.mu.Lock()
		down := idp.down
		idp.mu.Unlock()
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(idp.Server.Close)
	return idp
}

// Issuer is the issuer URL the discovery document announces.
func (i *IdP) Issuer() string { return i.Server.URL }

// SetDown makes every endpoint answer 503 while down is true.
func (i *IdP) SetDown(down bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.down = down
}

// Claims returns valid ID token claims for a client, nonce and subject.
func (i *IdP) Claims(clientID, nonce, subject string) map[string]any {
	now := time.Now()
	return map[string]any{
		"iss":   i.Issuer(),
		"aud":   clientID,
		"sub":   subject,
		"nonce": nonce,
		"iat":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	}
}

// NextToken sets the claims of the ID token the next /token call returns.
func (i *IdP) NextToken(claims map[string]any) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.next = claims
}

// SignWithForeignKey makes the next ID token carry a signature the JWKS does not
// verify.
func (i *IdP) SignWithForeignKey() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.useOther = true
}

// TokenRequests returns the form of every /token call received.
func (i *IdP) TokenRequests() []url.Values {
	i.mu.Lock()
	defer i.mu.Unlock()
	return append([]url.Values(nil), i.requests...)
}

func (i *IdP) discovery(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"issuer":                                i.Issuer(),
		"authorization_endpoint":                i.Issuer() + "/authorize",
		"token_endpoint":                        i.Issuer() + "/token",
		"jwks_uri":                              i.Issuer() + "/jwks",
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
	})
}

func (i *IdP) jwks(w http.ResponseWriter, r *http.Request) {
	pub := i.key.PublicKey
	writeJSON(w, map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": keyID,
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

func (i *IdP) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	i.mu.Lock()
	i.requests = append(i.requests, r.PostForm)
	claims := i.next
	key := i.key
	if i.useOther {
		key = i.foreign
		i.useOther = false
	}
	i.mu.Unlock()

	if claims == nil {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(claims))
	tok.Header["kid"] = keyID
	signed, err := tok.SignedString(key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"access_token": "access-token",
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     signed,
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
