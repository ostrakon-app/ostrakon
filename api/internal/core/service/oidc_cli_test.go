package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

const (
	cliRedirect = "http://127.0.0.1:53412/"
	cliState    = "cli-state-0123456789"
)

var oidcCLIClient = domain.ClientInfo{IP: "203.0.113.9", UserAgent: "ostra/1.0 (linux; amd64)"}

// approve confirms the pending login of a callback and returns the one-time code.
func (h *oidcHarness) approve(res *CallbackResult) string {
	h.t.Helper()
	require.NotNil(h.t, res.CLI)
	d, err := h.svc.DecideCLIApproval(context.Background(), res.CLI.Req, res.CLI.Binder, true)
	require.NoError(h.t, err)
	require.NotEmpty(h.t, d.Code)
	return d.Code
}

// cliVerifier and its S256 challenge.
var cliVerifier = base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

func cliChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// beginCLI starts a cli flow and returns the state and the nonce.
func (h *oidcHarness) beginCLI(provider string) (state, nonce string) {
	h.t.Helper()
	state, authURL, err := h.svc.StartCLI(context.Background(), provider, cliRedirect, cliChallenge(cliVerifier), cliState, oidcCLIClient)
	require.NoError(h.t, err)
	u, err := url.Parse(authURL)
	require.NoError(h.t, err)
	return state, u.Query().Get("nonce")
}

// cliLogin runs a whole cli flow for a subject and returns the callback outcome.
func (h *oidcHarness) cliLogin(provider, subject string, refresh string, extra map[string]any) (*CallbackResult, error) {
	state, nonce := h.beginCLI(provider)
	h.idToken(nonce, subject, extra)
	return h.svc.Callback(context.Background(), CallbackInput{
		ProviderID: provider, CLICookieState: state, QueryState: state, Code: "code", RefreshToken: refresh,
	})
}

func (h *oidcHarness) exchange(code, verifier, redirect string) (*LoginResult, error) {
	return h.svc.ExchangeCLICode(context.Background(), CLITokenInput{
		Code: code, CodeVerifier: verifier, RedirectURI: redirect,
		Client: domain.ClientInfo{IP: "203.0.113.9", UserAgent: "ostra/1.0 (linux; amd64)"},
	})
}

func TestValidateLoopbackRedirect(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:53412/",
		"http://127.0.0.1:1/",
		"http://127.0.0.1:65535/",
		"http://[::1]:8080/",
	}
	for _, u := range valid {
		assert.NoError(t, validateLoopbackRedirect(u), u)
	}
	invalid := []string{
		"",
		"https://127.0.0.1:53412/",
		"http://localhost:53412/",
		"http://127.0.0.2:53412/",
		"http://0.0.0.0:53412/",
		"http://example.com:53412/",
		"http://127.0.0.1/",
		"http://127.0.0.1:0/",
		"http://127.0.0.1:65536/",
		"http://127.0.0.1:053412/",
		"http://127.0.0.1:abc/",
		"http://[::1]/",
		"http://127.0.0.1:53412",
		"http://127.0.0.1:53412/cb",
		"http://127.0.0.1:53412//",
		"http://127.0.0.1:53412/?x=1",
		"http://127.0.0.1:53412/?",
		"http://127.0.0.1:53412/#",
		"http://127.0.0.1:53412/#frag",
		"http://user@127.0.0.1:53412/",
		"http://user:pw@127.0.0.1:53412/",
		"http://127.0.0.1:53412@evil.example:80/",
		"http://127.0.0.1:53412\\@evil.example/",
		"http://evil.example#@127.0.0.1:53412/",
		"//127.0.0.1:53412/",
		"127.0.0.1:53412/",
		"HTTP://127.0.0.1:53412/",
		"http://[::ffff:127.0.0.1]:53412/",
		"http://[0:0:0:0:0:0:0:1]:53412/",
		"http://127.0.0.1.evil.com:53412/",
		"http://127.0.0.1.:53412/",
		"http://127.0.0.1:+53412/",
		"http://127.0.0.1:00053412/",
		"http://127.0.0.1:1234//",
		"http://%31%32%37.0.0.1:53412/",
		"http://127.0.0.1%2e:53412/",
		"http://127.0.0.1:53412/\\",
		"http://127.0.0.1:" + strings.Repeat("0", 43) + "1/",
	}
	for _, u := range invalid {
		var invalidErr *InvalidCLIRequestError
		assert.ErrorAs(t, validateLoopbackRedirect(u), &invalidErr, u)
	}
}

func TestOIDCService_StartCLI(t *testing.T) {
	ctx := context.Background()
	challenge := cliChallenge(cliVerifier)

	t.Run("saves a cli flow with the request values", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, authURL, err := h.svc.StartCLI(ctx, "keycloak", cliRedirect, challenge, cliState, oidcCLIClient)
		require.NoError(t, err)
		assert.NotEmpty(t, authURL)
		flow, err := h.flows.TakeFlow(ctx, state)
		require.NoError(t, err)
		require.NotNil(t, flow)
		assert.Equal(t, port.OIDCModeCLI, flow.Mode)
		assert.Equal(t, cliRedirect, flow.RedirectURI)
		assert.Equal(t, challenge, flow.CodeChallenge)
		assert.Equal(t, cliState, flow.CLIState)
		assert.Equal(t, uuid.Nil, flow.AccountID)
	})

	t.Run("refuses a bad challenge, a bad state and a bad redirect without saving", func(t *testing.T) {
		cases := map[string][3]string{
			"plain verifier as challenge": {cliRedirect, cliVerifier + "x", cliState},
			"short challenge":             {cliRedirect, "abc", cliState},
			"padded challenge":            {cliRedirect, challenge + "=", cliState},
			"short state":                 {cliRedirect, challenge, "short"},
			"long state":                  {cliRedirect, challenge, string(make([]byte, 129))},
			"state with a space":          {cliRedirect, challenge, "cli state 0123456789"},
			"localhost":                   {"http://localhost:53412/", challenge, cliState},
		}
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				h := newOIDCHarness(t, nil)
				_, _, err := h.svc.StartCLI(ctx, "keycloak", c[0], c[1], c[2], oidcCLIClient)
				var invalid *InvalidCLIRequestError
				assert.ErrorAs(t, err, &invalid)
				assert.Equal(t, 0, h.flows.Flows())
			})
		}
	})

	t.Run("an unknown provider is refused", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		_, _, err := h.svc.StartCLI(ctx, "nope", cliRedirect, challenge, cliState, oidcCLIClient)
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})
}

func TestOIDCService_Callback_CLI(t *testing.T) {
	ctx := context.Background()

	t.Run("a known identity gets a pending approval, no code and no session", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")

		res, err := h.cliLogin("keycloak", "sub-1", "", nil)
		require.NoError(t, err)
		assert.Equal(t, port.OIDCModeCLI, res.Mode)
		assert.Nil(t, res.Login)
		require.NotNil(t, res.CLI)
		assert.NotEmpty(t, res.CLI.Req)
		assert.NotEmpty(t, res.CLI.Binder)
		assert.Equal(t, 0, h.flows.Codes(), "no code before the user confirms")
		assert.Equal(t, 1, h.flows.PendingCLI())
		assert.Equal(t, 0, h.tokens.Count(), "the callback issues no refresh token")
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCLogin), "the event is recorded at the token exchange")
	})

	t.Run("the browser's own session is not revoked", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		browserRefresh, _ := h.session(account)

		_, err := h.cliLogin("keycloak", "sub-1", browserRefresh, nil)
		require.NoError(t, err)

		rt, err := h.tokens.GetByHash(ctx, HashSHA256(browserRefresh))
		require.NoError(t, err)
		require.NotNil(t, rt, "the browser refresh token is still there")
		assert.True(t, rt.IsValid())
		assert.Equal(t, 1, h.tokens.Count())
	})

	t.Run("a new identity signs up and the code stands for the signup event", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		res, err := h.cliLogin("keycloak", "sub-new", "", map[string]any{
			"email": "new@example.test", "email_verified": true, "preferred_username": "newbie",
		})
		require.NoError(t, err)
		require.NotNil(t, res.CLI)
		assert.Equal(t, 2, h.accountCount())

		tokens, err := h.exchange(h.approve(res), cliVerifier, cliRedirect)
		require.NoError(t, err)
		created, err := h.accounts.GetByUsername(ctx, "newbie")
		require.NoError(t, err)
		require.NotNil(t, created)
		events := h.eventsOf(created.ID, domain.LoginEventOIDCSignup)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak", "client": "ostra"}, events[0].Metadata)
		assert.NotEmpty(t, tokens.RefreshToken)
	})

	t.Run("signup disabled fails with the flow error carrying the loopback target", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		_, err := h.cliLogin("closed", "sub-new", "", map[string]any{"email": "new@example.test", "email_verified": true})
		assert.ErrorIs(t, err, ErrOIDCSignupDisabled)
		var flowErr *OIDCFlowError
		require.ErrorAs(t, err, &flowErr)
		assert.Equal(t, port.OIDCModeCLI, flowErr.Mode)
		assert.Equal(t, cliRedirect, flowErr.RedirectURI)
		assert.Equal(t, cliState, flowErr.CLIState)
		assert.Equal(t, 1, h.accountCount())
	})

	t.Run("an email already used is a registration conflict", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.account("taken", "taken@example.test", true)
		_, err := h.cliLogin("keycloak", "sub-new", "", map[string]any{"email": "taken@example.test", "email_verified": true})
		assert.ErrorIs(t, err, ErrOIDCRegistrationConflict)
	})

	t.Run("issuer drift and a pending deletion are refused", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		require.NoError(t, h.identities.Create(ctx,
			domain.NewAuthIdentity(account.ID, "keycloak", "https://old-issuer.example.test", "sub-1", nil)))
		_, err := h.cliLogin("keycloak", "sub-1", "", nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)

		pending := h.account("bob", "bob@example.test", true)
		h.link(pending, "keycloak", "sub-2")
		now := time.Now()
		pending.DeletionRequestedAt = &now
		_, err = h.cliLogin("keycloak", "sub-2", "", nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})

	t.Run("access_denied is silent and still points at the loopback", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, _ := h.beginCLI("keycloak")
		res, err := h.svc.Callback(ctx, CallbackInput{
			ProviderID: "keycloak", CLICookieState: state, QueryState: state, IdPError: "access_denied",
		})
		require.NoError(t, err)
		assert.True(t, res.Silent)
		require.NotNil(t, res.CLI)
		assert.Equal(t, cliRedirect, res.CLI.RedirectURI)
		assert.Equal(t, cliState, res.CLI.State)
	})

	t.Run("a failed approval store is a flow error", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		h.flows.SavePendingCLIErr = errors.New("redis down")
		_, err := h.cliLogin("keycloak", "sub-1", "", nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})
}

func TestOIDCService_ExchangeCLICode(t *testing.T) {
	ctx := context.Background()

	// code runs a cli login for a fresh linked account.
	setup := func(t *testing.T) (*oidcHarness, *domain.Account, string) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		res, err := h.cliLogin("keycloak", "sub-1", "", nil)
		require.NoError(t, err)
		return h, account, h.approve(res)
	}

	t.Run("trades the code for a session with the CLI client info and records the event", func(t *testing.T) {
		h, account, code := setup(t)
		res, err := h.exchange(code, cliVerifier, cliRedirect)
		require.NoError(t, err)

		claims, err := h.auth.jwtService.Validate(res.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, account.ID, claims.AccountID)
		assert.NotNil(t, claims.SID)
		assert.NotEmpty(t, res.RefreshToken)

		sessions, err := h.sessions.ListActive(ctx, account.ID)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "ostra/1.0 (linux; amd64)", sessions[0].UserAgent)
		assert.Equal(t, "203.0.113.9", sessions[0].IP)

		events := h.eventsOf(account.ID, domain.LoginEventOIDCLogin)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak", "client": "ostra"}, events[0].Metadata)
		assert.Equal(t, "203.0.113.9", events[0].IP)
	})

	t.Run("the code works once", func(t *testing.T) {
		h, _, code := setup(t)
		_, err := h.exchange(code, cliVerifier, cliRedirect)
		require.NoError(t, err)
		_, err = h.exchange(code, cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
		assert.Equal(t, 1, h.tokens.Count())
	})

	t.Run("a wrong verifier is refused and spends the code", func(t *testing.T) {
		h, _, code := setup(t)
		other := base64.RawURLEncoding.EncodeToString([]byte("another-verifier-another-verifier"))
		_, err := h.exchange(code, other, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
		_, err = h.exchange(code, cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid, "the right verifier comes too late")
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("the challenge itself is not a valid verifier", func(t *testing.T) {
		h, _, code := setup(t)
		_, err := h.exchange(code, cliChallenge(cliVerifier), cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
	})

	t.Run("a different redirect_uri is refused", func(t *testing.T) {
		h, _, code := setup(t)
		_, err := h.exchange(code, cliVerifier, "http://127.0.0.1:1111/")
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("an unknown or expired code is refused", func(t *testing.T) {
		h, _, code := setup(t)
		_, err := h.exchange("unknown", cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
		h.flows.ExpireCLICodes()
		_, err = h.exchange(code, cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
	})

	t.Run("an account pending deletion gets nothing", func(t *testing.T) {
		h, account, code := setup(t)
		now := time.Now()
		account.DeletionRequestedAt = &now
		_, err := h.exchange(code, cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIGrantInvalid)
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("a store failure fails closed", func(t *testing.T) {
		h, _, code := setup(t)
		h.flows.TakeCLICodeErr = errors.New("redis down")
		_, err := h.exchange(code, cliVerifier, cliRedirect)
		assert.ErrorIs(t, err, ErrCLIStoreUnavailable)
		assert.Equal(t, 0, h.tokens.Count())
	})
}

func TestOIDCService_Callback_StateCookies(t *testing.T) {
	t.Run("a cli flow needs the CLI cookie, the browser cookie is not enough", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		state, nonce := h.beginCLI("keycloak")
		h.idToken(nonce, "sub-1", nil)
		_, err := h.svc.Callback(context.Background(), CallbackInput{
			ProviderID: "keycloak", CookieState: state, QueryState: state, Code: "code",
		})
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})

	t.Run("a login flow needs the browser cookie, the CLI cookie is not enough", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)
		_, err := h.svc.Callback(context.Background(), CallbackInput{
			ProviderID: "keycloak", CLICookieState: state, QueryState: state, Code: "code",
		})
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})

	t.Run("no matching cookie never reaches the store", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, _ := h.beginCLI("keycloak")
		_, err := h.svc.Callback(context.Background(), CallbackInput{
			ProviderID: "keycloak", CookieState: "other", CLICookieState: "other", QueryState: state,
		})
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 1, h.flows.Flows(), "the flow is still pending")
	})
}

func TestOIDCService_CLIApproval(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*oidcHarness, *domain.Account, *CLICallback) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		name := "Alice"
		account.DisplayName = &name
		h.link(account, "keycloak", "sub-1")
		res, err := h.cliLogin("keycloak", "sub-1", "", nil)
		require.NoError(t, err)
		require.NotNil(t, res.CLI)
		return h, account, res.CLI
	}

	t.Run("lookup describes the request and consumes nothing", func(t *testing.T) {
		h, _, cb := setup(t)
		for i := 0; i < 2; i++ {
			a, err := h.svc.LookupCLIApproval(ctx, cb.Req, cb.Binder)
			require.NoError(t, err)
			assert.Equal(t, "alice", a.Username)
			assert.Equal(t, "Alice", a.DisplayName)
			assert.Equal(t, "keycloak", a.Provider)
			assert.WithinDuration(t, time.Now(), a.CreatedAt, time.Minute)
		}
	})

	t.Run("approve makes the code once, the code trades for a session", func(t *testing.T) {
		h, account, cb := setup(t)
		d, err := h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		require.NoError(t, err)
		assert.False(t, d.Denied)
		assert.Equal(t, cliRedirect, d.RedirectURI)
		assert.Equal(t, cliState, d.State)
		require.NotEmpty(t, d.Code)

		res, err := h.exchange(d.Code, cliVerifier, cliRedirect)
		require.NoError(t, err)
		claims, err := h.auth.jwtService.Validate(res.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, account.ID, claims.AccountID)
	})

	t.Run("a decision counts once", func(t *testing.T) {
		h, _, cb := setup(t)
		_, err := h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		require.NoError(t, err)
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		_, err = h.svc.LookupCLIApproval(ctx, cb.Req, cb.Binder)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		assert.Equal(t, 1, h.flows.Codes())
	})

	t.Run("cancel hands back access_denied and makes no code", func(t *testing.T) {
		h, _, cb := setup(t)
		d, err := h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, false)
		require.NoError(t, err)
		assert.True(t, d.Denied)
		assert.Empty(t, d.Code)
		assert.Equal(t, cliRedirect, d.RedirectURI)
		assert.Equal(t, cliState, d.State)
		assert.Equal(t, 0, h.flows.Codes())
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound, "cancel spends the request")
	})

	t.Run("another browser's binder is refused and does not burn the request", func(t *testing.T) {
		h, _, cb := setup(t)
		for _, binder := range []string{"", "wrong"} {
			_, err := h.svc.LookupCLIApproval(ctx, cb.Req, binder)
			assert.ErrorIs(t, err, ErrCLIRequestNotFound)
			_, err = h.svc.DecideCLIApproval(ctx, cb.Req, binder, true)
			assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		}
		assert.Equal(t, 0, h.flows.Codes())
		_, err := h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.NoError(t, err, "the owner can still decide")
	})

	t.Run("an unknown or expired request is not found", func(t *testing.T) {
		h, _, cb := setup(t)
		_, err := h.svc.LookupCLIApproval(ctx, "nope", cb.Binder)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		h.flows.ExpirePendingCLI()
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
	})

	t.Run("an account pending deletion cannot approve", func(t *testing.T) {
		h, account, cb := setup(t)
		now := time.Now()
		account.DeletionRequestedAt = &now
		_, err := h.svc.LookupCLIApproval(ctx, cb.Req, cb.Binder)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIRequestNotFound)
		assert.Equal(t, 0, h.flows.Codes())
	})

	t.Run("store failures fail closed", func(t *testing.T) {
		h, _, cb := setup(t)
		h.flows.GetPendingCLIErr = errors.New("redis down")
		_, err := h.svc.LookupCLIApproval(ctx, cb.Req, cb.Binder)
		assert.ErrorIs(t, err, ErrCLIStoreUnavailable)
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIStoreUnavailable)
		h.flows.GetPendingCLIErr = nil

		h.flows.SaveCLICodeErr = errors.New("redis down")
		_, err = h.svc.DecideCLIApproval(ctx, cb.Req, cb.Binder, true)
		assert.ErrorIs(t, err, ErrCLIStoreUnavailable)
	})

	t.Run("the pending approval keeps the CLI client of the start request", func(t *testing.T) {
		h, _, cb := setup(t)
		p, err := h.flows.GetPendingCLI(ctx, HashSHA256(cb.Req))
		require.NoError(t, err)
		require.NotNil(t, p)
		assert.Equal(t, oidcCLIClient.IP, p.ClientIP)
		assert.Equal(t, oidcCLIClient.UserAgent, p.ClientUserAgent)
		assert.Equal(t, domain.LoginEventOIDCLogin, p.Event)
		assert.NotEqual(t, cb.Binder, p.BinderHash, "the binder is stored hashed")
	})
}
