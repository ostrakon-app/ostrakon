package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	oidcadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/oidc"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/oidctest"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

const (
	oidcTestBase     = "https://ostrakon.example.test"
	oidcTestClientID = "ostrakon"
	oidcStateName    = "os_oidc_state"
	oidcRefreshName  = "os_refresh"
)

// oidcFixture is the full router with OIDC on: fake IdP, mock stores, a non-empty
// instance (one existing password account).
type oidcFixture struct {
	router     *api.Router
	idp        *oidctest.IdP
	jwt        *service.JWTService
	accounts   *mock.MockAccountRepository
	identities *mock.MockAuthIdentityRepository
	tokens     *mock.MockRefreshTokenRepository
	flows      *mock.MockOIDCFlowStore
	existing   *domain.Account
}

func newOIDCFixture(t *testing.T, withOIDC bool) *oidcFixture {
	t.Helper()
	ctx := context.Background()
	cfg := testAuthConfig()
	idp := oidctest.New(t)

	accounts := mock.NewMockAccountRepository()
	identities := mock.NewMockAuthIdentityRepository(accounts)
	tokens := mock.NewMockRefreshTokenRepository()
	flows := mock.NewMockOIDCFlowStore()
	jwt := service.NewJWTService(cfg)
	events := service.NewLoginEventService(mock.NewMockLoginEventRepository())
	authService := service.NewAuthService(accounts, tokens, jwt, cfg).
		WithLoginEventService(events).
		WithIdentityRepository(identities)

	hash, err := service.HashArgon2("existing-password-123", cfg)
	require.NoError(t, err)
	existing := factory.NewAccountBuilder().WithUsername("existing").WithEmail("existing@example.com").WithPasswordHash(hash).Build()
	require.NoError(t, accounts.Create(ctx, existing))

	cookieCfg := config.CookieConfig{Name: oidcRefreshName, Path: "/api/v1/auth", Secure: true, SameSite: "lax", Domain: "ostrakon.example.test"}
	authHandler := handler.NewAuthHandler(authService).WithCookieConfig(cookieCfg, 3600)
	rc := api.RouterConfig{
		AuthMiddleware: middleware.NewAuthMiddleware(jwt, mock.NewMockAPIKeyRepository(), accounts),
		RateLimiter:    middleware.NewRateLimiter(nil),
		AuthHandler:    authHandler,
	}
	if withOIDC {
		httpClient := &http.Client{Timeout: 5 * time.Second}
		var providers []port.OIDCProvider
		for _, id := range []string{"keycloak", "other"} {
			providers = append(providers, oidcadapter.New(config.OIDCProvider{
				ID: id, Name: strings.ToUpper(id), Issuer: idp.Issuer(), ClientID: oidcTestClientID, ClientSecret: "secret", AllowSignup: true,
			}, oidcTestBase, httpClient))
		}
		oidc := service.NewOIDCService(providers, flows, accounts, identities, tokens, authService, events)
		authHandler.WithOIDC(oidc).WithProviderNames(map[string]string{"keycloak": "KEYCLOAK", "other": "OTHER"})
		rc.OIDCHandler = handler.NewOIDCHandler(oidc, oidcTestBase+"/", cookieCfg, 3600)
	}
	router := api.NewRouter(rc)
	t.Cleanup(router.Stop)

	return &oidcFixture{router: router, idp: idp, jwt: jwt, accounts: accounts, identities: identities, tokens: tokens, flows: flows, existing: existing}
}

// session opens a session for the account: its JWT (with sid) and refresh cookie value.
func (f *oidcFixture) session(t *testing.T, account *domain.Account) (jwt, refresh string, sid uuid.UUID) {
	t.Helper()
	sid = uuid.New()
	refresh = "raw-refresh-" + uuid.NewString()
	rt := factory.NewRefreshTokenBuilder().WithAccountID(account.ID).WithTokenHash(service.HashSHA256(refresh)).WithFamilyID(sid).Build()
	require.NoError(t, f.tokens.Create(context.Background(), rt))
	token, err := f.jwt.GenerateForSession(account.ID, domain.PlanFree, sid)
	require.NoError(t, err)
	return token, refresh, sid
}

func (f *oidcFixture) ssoAccount(t *testing.T, username string, providers ...string) *domain.Account {
	t.Helper()
	account := factory.NewAccountBuilder().WithUsername(username).WithEmail(username + "@example.com").WithoutPassword().Build()
	require.NoError(t, f.accounts.Create(context.Background(), account))
	for _, p := range providers {
		require.NoError(t, f.identities.Create(context.Background(),
			domain.NewAuthIdentity(account.ID, p, f.idp.Issuer(), username+"-"+p, nil)))
	}
	return account
}

type reqOpt func(*http.Request)

func bearer(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}
func cookies(kv ...string) reqOpt {
	return func(r *http.Request) {
		for i := 0; i+1 < len(kv); i += 2 {
			r.AddCookie(&http.Cookie{Name: kv[i], Value: kv[i+1]})
		}
	}
}

func (f *oidcFixture) do(t *testing.T, method, path, body string, opts ...reqOpt) *http.Response {
	t.Helper()
	req := testutil.NewRequest(method, path, strings.NewReader(body))
	for _, o := range opts {
		o(req)
	}
	resp, err := f.router.App().Test(req, -1)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func (f *oidcFixture) decode(t *testing.T, raw string, v any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(raw), v))
}

func bodyOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(raw)
}

func cookieOf(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// begin runs GET /oidc/:id/start and returns the state cookie value, the state
// and the nonce the provider must echo.
func (f *oidcFixture) beginLogin(t *testing.T, provider string) (stateCookie, state, nonce string) {
	t.Helper()
	resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/"+provider+"/start", "")
	require.Equal(t, http.StatusFound, resp.StatusCode)
	c := cookieOf(resp, oidcStateName)
	require.NotNil(t, c)
	return f.parseAuthURL(t, resp.Header.Get("Location"), c.Value)
}

func (f *oidcFixture) parseAuthURL(t *testing.T, location, cookieValue string) (string, string, string) {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err)
	return cookieValue, u.Query().Get("state"), u.Query().Get("nonce")
}

func (f *oidcFixture) callback(t *testing.T, provider, cookieState, queryState string, extra ...reqOpt) *http.Response {
	t.Helper()
	opts := append([]reqOpt{cookies(oidcStateName, cookieState)}, extra...)
	return f.do(t, http.MethodGet,
		"/api/v1/auth/oidc/"+provider+"/callback?code=c&state="+url.QueryEscape(queryState)+"&next=https://evil.example&redirect_uri=https://evil.example", "", opts...)
}

func (f *oidcFixture) token(nonce, subject string, extra map[string]any) {
	claims := f.idp.Claims(oidcTestClientID, nonce, subject)
	for k, v := range extra {
		claims[k] = v
	}
	f.idp.NextToken(claims)
}

func TestOIDCHandler_Providers(t *testing.T) {
	t.Run("lists the configured providers with their start url", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/providers", "")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.JSONEq(t, `[
			{"id":"keycloak","name":"KEYCLOAK","start_url":"`+oidcTestBase+`/api/v1/auth/oidc/keycloak/start"},
			{"id":"other","name":"OTHER","start_url":"`+oidcTestBase+`/api/v1/auth/oidc/other/start"}]`, bodyOf(t, resp))
	})

	t.Run("without OIDC (no providers, or no Redis at boot) it answers [] and the flow routes answer 404 provider_not_found", func(t *testing.T) {
		f := newOIDCFixture(t, false)
		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/providers", "")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.JSONEq(t, `[]`, bodyOf(t, resp))

		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/api/v1/auth/oidc/keycloak/start"},
			{http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?state=x&code=y"},
		} {
			r := f.do(t, tc.method, tc.path, "")
			assert.Equal(t, http.StatusNotFound, r.StatusCode, tc.path)
			assert.JSONEq(t, `{"error":"provider_not_found","message":"unknown provider"}`, bodyOf(t, r), tc.path)
		}
		token, _, _ := f.session(t, f.existing)
		for _, tc := range []struct{ method, path string }{
			{http.MethodPost, "/api/v1/auth/oidc/keycloak/link"},
			{http.MethodDelete, "/api/v1/auth/oidc/keycloak/link"},
			{http.MethodPost, "/api/v1/auth/oidc/keycloak/stepup"},
		} {
			r := f.do(t, tc.method, tc.path, `{}`, bearer(token))
			assert.Equal(t, http.StatusNotFound, r.StatusCode, tc.path)
			assert.JSONEq(t, `{"error":"provider_not_found","message":"unknown provider"}`, bodyOf(t, r), tc.path)
		}
	})
}

func TestOIDCHandler_Start(t *testing.T) {
	t.Run("sets the state cookie and redirects to the provider with PKCE", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/start", "")

		require.Equal(t, http.StatusFound, resp.StatusCode)
		u, err := url.Parse(resp.Header.Get("Location"))
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(resp.Header.Get("Location"), f.idp.Issuer()+"/authorize"))
		assert.Equal(t, "S256", u.Query().Get("code_challenge_method"))
		assert.NotEmpty(t, u.Query().Get("code_challenge"))
		assert.NotEmpty(t, u.Query().Get("nonce"))

		c := cookieOf(resp, oidcStateName)
		require.NotNil(t, c)
		assert.Equal(t, u.Query().Get("state"), c.Value)
		assert.True(t, c.HttpOnly)
		assert.True(t, c.Secure)
		assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
		assert.Equal(t, "/api/v1/auth/oidc", c.Path)
		assert.Equal(t, 600, c.MaxAge)
		assert.Equal(t, "ostrakon.example.test", c.Domain)
	})

	t.Run("an unknown provider is a 404", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		assert.Equal(t, http.StatusNotFound, f.do(t, http.MethodGet, "/api/v1/auth/oidc/nope/start", "").StatusCode)
	})

	t.Run("a provider that is down redirects to the fixed error page, without a cookie", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		f.idp.SetDown(true)
		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/start", "")

		require.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", resp.Header.Get("Location"))
		assert.Nil(t, cookieOf(resp, oidcStateName))
		assert.Equal(t, 0, f.flows.Flows())
	})
}

func TestOIDCHandler_LoginCallback(t *testing.T) {
	t.Run("a full login signs up, sets the refresh cookie and redirects to /auth/callback", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, nonce := f.beginLogin(t, "keycloak")
		f.token(nonce, "sub-new", map[string]any{"email": "new@example.com", "email_verified": true, "preferred_username": "newbie"})

		resp := f.callback(t, "keycloak", stateCookie, state)

		require.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, oidcTestBase+"/#/auth/callback", resp.Header.Get("Location"), "fixed path, next and redirect_uri are ignored")
		refresh := cookieOf(resp, oidcRefreshName)
		require.NotNil(t, refresh)
		assert.NotEmpty(t, refresh.Value)
		assert.True(t, refresh.HttpOnly)
		assert.True(t, refresh.Secure)
		assert.Equal(t, 3600, refresh.MaxAge)
		cleared := cookieOf(resp, oidcStateName)
		require.NotNil(t, cleared)
		assert.Equal(t, "", cleared.Value)
		assert.True(t, cleared.Expires.Before(time.Now()), "the state cookie is cleared")

		created, err := f.accounts.GetByUsername(context.Background(), "newbie")
		require.NoError(t, err)
		require.NotNil(t, created)
	})

	t.Run("without the state cookie it redirects to the error page and never reaches the token endpoint", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		_, state, nonce := f.beginLogin(t, "keycloak")
		f.token(nonce, "sub-x", nil)

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?code=c&state="+url.QueryEscape(state), "")

		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", resp.Header.Get("Location"))
		assert.Empty(t, f.idp.TokenRequests())
		assert.Nil(t, cookieOf(resp, oidcRefreshName))
	})

	t.Run("a cookie for another state is refused", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		_, state, nonce := f.beginLogin(t, "keycloak")
		f.token(nonce, "sub-x", nil)

		resp := f.callback(t, "keycloak", "attacker-state", state)

		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", resp.Header.Get("Location"))
		assert.Empty(t, f.idp.TokenRequests())
	})

	t.Run("a replayed callback fails and reaches the token endpoint once", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, nonce := f.beginLogin(t, "keycloak")
		f.token(nonce, "sub-replay", map[string]any{"email": "r@example.com", "email_verified": true})

		first := f.callback(t, "keycloak", stateCookie, state)
		assert.Equal(t, oidcTestBase+"/#/auth/callback", first.Header.Get("Location"))
		second := f.callback(t, "keycloak", stateCookie, state)

		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", second.Header.Get("Location"))
		assert.Len(t, f.idp.TokenRequests(), 1)
	})

	t.Run("an unverified-email unknown identity whose email is taken redirects with registration_conflict and creates nothing", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		before, err := f.accounts.GetAll(context.Background())
		require.NoError(t, err)
		stateCookie, state, nonce := f.beginLogin(t, "keycloak")
		f.token(nonce, "sub-taken", map[string]any{"email": "existing@example.com", "email_verified": true})

		resp := f.callback(t, "keycloak", stateCookie, state)

		assert.Equal(t, oidcTestBase+"/#/auth/login?error=registration_conflict", resp.Header.Get("Location"))
		after, err := f.accounts.GetAll(context.Background())
		require.NoError(t, err)
		assert.Len(t, after, len(before))
	})

	t.Run("access_denied returns to the login page without an error", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, _ := f.beginLogin(t, "keycloak")

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?error=access_denied&state="+url.QueryEscape(state), "", cookies(oidcStateName, stateCookie))

		assert.Equal(t, oidcTestBase+"/#/auth/login", resp.Header.Get("Location"))
		assert.Empty(t, f.idp.TokenRequests())
	})
}

// startFlow POSTs link or stepup and returns the state cookie, state and nonce.
func (f *oidcFixture) startFlow(t *testing.T, path, body string, jwt string) (string, string, string) {
	t.Helper()
	resp := f.do(t, http.MethodPost, path, body, bearer(jwt))
	raw := bodyOf(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, raw)
	c := cookieOf(resp, oidcStateName)
	require.NotNil(t, c)
	assert.True(t, c.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
	var out struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	f.decode(t, raw, &out)
	return f.parseAuthURL(t, out.AuthorizationURL, c.Value)
}

func TestOIDCHandler_Link(t *testing.T) {
	t.Run("a password account links after confirming, and GET /auth/me lists the identity", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, refresh, _ := f.session(t, f.existing)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/link", `{"password":"existing-password-123"}`, jwt)
		f.token(nonce, "sub-link", nil)
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?linked=keycloak", resp.Header.Get("Location"))
		me := f.do(t, http.MethodGet, "/api/v1/auth/me", "", bearer(jwt))
		require.Equal(t, http.StatusOK, me.StatusCode)
		var got struct {
			Identities []struct{ Provider, Name string } `json:"identities"`
		}
		f.decode(t, bodyOf(t, me), &got)
		require.Len(t, got.Identities, 1)
		assert.Equal(t, "keycloak", got.Identities[0].Provider)
		assert.Equal(t, "KEYCLOAK", got.Identities[0].Name)
	})

	t.Run("GET /auth/me still answers, without identities, when listing them fails", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, _, _ := f.session(t, f.existing)
		f.identities.ListByAccountErr = errors.New("db down")

		me := f.do(t, http.MethodGet, "/api/v1/auth/me", "", bearer(jwt))

		require.Equal(t, http.StatusOK, me.StatusCode)
		var got struct {
			ID         string `json:"id"`
			Identities []any  `json:"identities"`
		}
		f.decode(t, bodyOf(t, me), &got)
		assert.Equal(t, f.existing.ID.String(), got.ID)
		assert.Empty(t, got.Identities)
	})

	t.Run("a link flow completed from another session is refused and links nothing", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, _, _ := f.session(t, f.existing)
		_, otherRefresh, _ := f.session(t, f.existing)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/link", `{"password":"existing-password-123"}`, jwt)
		f.token(nonce, "sub-link", nil)
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, otherRefresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?error=oidc_failed", resp.Header.Get("Location"))
		ids, err := f.identities.ListByAccount(context.Background(), f.existing.ID)
		require.NoError(t, err)
		assert.Empty(t, ids)
	})

	t.Run("a wrong password is 403 invalid_credentials, never 401", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, _, _ := f.session(t, f.existing)

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/keycloak/link", `{"password":"wrong-password-123"}`, bearer(jwt))

		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"invalid_credentials"`)
		assert.Equal(t, 0, f.flows.Flows())
	})

	t.Run("an SSO-only account without a step-up is 403 stepup_required, never 401", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, _, _ := f.session(t, sso)

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/other/link", `{}`, bearer(jwt))

		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"stepup_required"`)
		assert.Equal(t, 0, f.flows.Flows())
	})

	t.Run("a token without sid cannot link an SSO-only account", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		old, err := f.jwt.Generate(sso.ID, domain.PlanFree)
		require.NoError(t, err)

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/other/link", `{}`, bearer(old))

		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"stepup_required"`)
	})

	t.Run("a Redis failure while checking the step-up is 503 and starts nothing", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, _, _ := f.session(t, sso)
		f.flows.HasStepUpErr = errors.New("redis down")

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/other/link", `{}`, bearer(jwt))

		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"service_unavailable"`)
		assert.Equal(t, 0, f.flows.Flows())
	})

	t.Run("requires a JWT", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		assert.Equal(t, http.StatusUnauthorized, f.do(t, http.MethodPost, "/api/v1/auth/oidc/keycloak/link", `{}`).StatusCode)
	})
}

func TestOIDCHandler_StepUpAndUnlink(t *testing.T) {
	t.Run("step-up then unlink works, and unlink without the mark is 403", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak", "other")
		jwt, refresh, _ := f.session(t, sso)

		denied := f.do(t, http.MethodDelete, "/api/v1/auth/oidc/other/link", `{}`, bearer(jwt))
		assert.Equal(t, http.StatusForbidden, denied.StatusCode)
		assert.Contains(t, bodyOf(t, denied), `"stepup_required"`)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Unix()})
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))
		assert.Equal(t, oidcTestBase+"/#/settings/security?stepup=ok", resp.Header.Get("Location"))

		done := f.do(t, http.MethodDelete, "/api/v1/auth/oidc/other/link", `{}`, bearer(jwt))
		assert.Equal(t, http.StatusNoContent, done.StatusCode)
	})

	t.Run("a step-up of one session does not unlock another", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak", "other")
		jwt, refresh, _ := f.session(t, sso)
		otherJWT, _, _ := f.session(t, sso)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Unix()})
		f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		resp := f.do(t, http.MethodDelete, "/api/v1/auth/oidc/other/link", `{}`, bearer(otherJWT))
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("unlinking the last login method is 409", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, _, sid := f.session(t, sso)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), sid, time.Minute))

		resp := f.do(t, http.MethodDelete, "/api/v1/auth/oidc/keycloak/link", `{}`, bearer(jwt))

		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"last_login_method"`)
	})

	t.Run("unlinking a provider that is not linked is 404", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak", "other")
		jwt, _, sid := f.session(t, sso)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), sid, time.Minute))

		resp := f.do(t, http.MethodDelete, "/api/v1/auth/oidc/gone/link", `{}`, bearer(jwt))

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("step-up on a password account is 409", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, _, _ := f.session(t, f.existing)

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/keycloak/stepup", ``, bearer(jwt))

		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"password_account"`)
	})

	t.Run("step-up through a provider the account is not linked to is 404", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, _, _ := f.session(t, sso)

		resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/other/stepup", ``, bearer(jwt))

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("return=danger sends the success redirect to the Danger Zone", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, refresh, _ := f.session(t, sso)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup?return=danger", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Unix()})
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/danger?stepup=ok", resp.Header.Get("Location"))
	})

	t.Run("return=danger sends the error redirect to the Danger Zone", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, refresh, _ := f.session(t, sso)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup?return=danger", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Add(-time.Hour).Unix()})
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/danger?error=oidc_stepup_failed", resp.Header.Get("Location"))
	})

	t.Run("an explicit return=security behaves as the default", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, refresh, _ := f.session(t, sso)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup?return=security", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Unix()})
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?stepup=ok", resp.Header.Get("Location"))
	})

	t.Run("an unknown or URL-like return is 400 and starts no flow", func(t *testing.T) {
		for _, value := range []string{"nope", "https%3A%2F%2Fevil.test", "%2Fsettings%2Fdanger", "Danger"} {
			f := newOIDCFixture(t, true)
			sso := f.ssoAccount(t, "sso", "keycloak")
			jwt, _, _ := f.session(t, sso)

			resp := f.do(t, http.MethodPost, "/api/v1/auth/oidc/keycloak/stepup?return="+value, ``, bearer(jwt))

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, value)
			assert.Contains(t, bodyOf(t, resp), `"invalid_request"`, value)
			assert.Nil(t, cookieOf(resp, oidcStateName), value)
		}
	})

	t.Run("a stale auth_time redirects with oidc_stepup_failed to the settings page", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, refresh, sid := f.session(t, sso)

		stateCookie, state, nonce := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup", ``, jwt)
		f.token(nonce, "sso-keycloak", map[string]any{"auth_time": time.Now().Add(-time.Hour).Unix()})
		resp := f.callback(t, "keycloak", stateCookie, state, cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?error=oidc_stepup_failed", resp.Header.Get("Location"))
		marked, err := f.flows.HasStepUp(context.Background(), sid)
		require.NoError(t, err)
		assert.False(t, marked)
	})
}

func TestOIDCHandler_ErrorRedirectsByFlowMode(t *testing.T) {
	t.Run("a link flow that fails with oidc_failed returns to the settings page", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		jwt, refresh, _ := f.session(t, f.existing)
		stateCookie, state, _ := f.startFlow(t, "/api/v1/auth/oidc/keycloak/link", `{"password":"existing-password-123"}`, jwt)

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?error=server_error&state="+url.QueryEscape(state), "",
			cookies(oidcStateName, stateCookie), cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?error=oidc_failed", resp.Header.Get("Location"))
	})

	t.Run("a step-up flow that fails with oidc_failed returns to the settings page", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		sso := f.ssoAccount(t, "sso", "keycloak")
		jwt, refresh, _ := f.session(t, sso)
		stateCookie, state, _ := f.startFlow(t, "/api/v1/auth/oidc/keycloak/stepup", ``, jwt)

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?error=server_error&state="+url.QueryEscape(state), "",
			cookies(oidcStateName, stateCookie), cookies(oidcRefreshName, refresh))

		assert.Equal(t, oidcTestBase+"/#/settings/security?error=oidc_failed", resp.Header.Get("Location"))
	})

	t.Run("a login flow that fails goes to the login page", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, _ := f.beginLogin(t, "keycloak")

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?error=server_error&state="+url.QueryEscape(state), "",
			cookies(oidcStateName, stateCookie))

		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", resp.Header.Get("Location"))
	})
}
