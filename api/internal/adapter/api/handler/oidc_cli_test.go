package handler_test

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	oidcCLIStateName   = "os_oidc_cli_state"
	oidcCLIConfirmName = "os_oidc_cli_confirm"
	cliTestRedirect    = "http://127.0.0.1:53412/"
	cliTestState       = "cli-state-0123456789"
)

var cliTestVerifier = base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

func cliTestChallenge() string {
	sum := sha256.Sum256([]byte(cliTestVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func cliStartPath(provider, redirect, challenge, method, state string) string {
	q := url.Values{"redirect_uri": {redirect}, "code_challenge": {challenge}, "code_challenge_method": {method}, "state": {state}}
	return "/api/v1/auth/oidc/" + provider + "/cli/start?" + q.Encode()
}

// beginCLI runs the start endpoint and returns the state cookie, state and nonce.
func (f *oidcFixture) beginCLI(t *testing.T) (stateCookie, state, nonce string) {
	t.Helper()
	resp := f.do(t, http.MethodGet, cliStartPath("keycloak", cliTestRedirect, cliTestChallenge(), "S256", cliTestState), "")
	require.Equal(t, http.StatusFound, resp.StatusCode)
	c := cookieOf(resp, oidcCLIStateName)
	require.NotNil(t, c)
	return f.parseAuthURL(t, resp.Header.Get("Location"), c.Value)
}

// cliCallback is the provider callback of a CLI flow, with the CLI state cookie.
func (f *oidcFixture) cliCallback(t *testing.T, cookieState, queryState string, extra ...reqOpt) *http.Response {
	t.Helper()
	opts := append([]reqOpt{cookies(oidcCLIStateName, cookieState)}, extra...)
	return f.do(t, http.MethodGet,
		"/api/v1/auth/oidc/keycloak/callback?code=c&state="+url.QueryEscape(queryState)+"&next=https://evil.example&redirect_uri=https://evil.example", "", opts...)
}

// pendingOf reads the confirm route and the binder cookie of a CLI callback response.
func (f *oidcFixture) pendingOf(t *testing.T, resp *http.Response) (req, binder string) {
	t.Helper()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	loc := resp.Header.Get("Location")
	require.True(t, strings.HasPrefix(loc, oidcTestBase+"/#/cli/confirm?req="), loc)
	c := cookieOf(resp, oidcCLIConfirmName)
	require.NotNil(t, c)
	assert.True(t, c.HttpOnly)
	assert.True(t, c.Secure)
	assert.Equal(t, 300, c.MaxAge)
	return strings.TrimPrefix(loc, oidcTestBase+"/#/cli/confirm?req="), c.Value
}

func (f *oidcFixture) confirmPost(t *testing.T, path, body, binder string) *http.Response {
	t.Helper()
	opts := []reqOpt{func(r *http.Request) { r.Header.Set("Content-Type", "application/json") }}
	if binder != "" {
		opts = append(opts, cookies(oidcCLIConfirmName, binder))
	}
	return f.do(t, http.MethodPost, "/api/v1/auth/oidc/cli/confirm"+path, body, opts...)
}

// cliCode runs callback and approval for a prepared CLI flow and returns the code.
func (f *oidcFixture) cliCode(t *testing.T, stateCookie, state string) string {
	t.Helper()
	req, binder := f.pendingOf(t, f.cliCallback(t, stateCookie, state))
	resp := f.confirmPost(t, "", `{"req":"`+req+`","approve":true}`, binder)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out struct{ Redirect string }
	f.decode(t, bodyOf(t, resp), &out)
	u, err := url.Parse(out.Redirect)
	require.NoError(t, err)
	return u.Query().Get("code")
}

func (f *oidcFixture) cliToken(t *testing.T, body string) *http.Response {
	t.Helper()
	return f.do(t, http.MethodPost, "/api/v1/auth/cli/token", body, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("User-Agent", "ostra/1.0 (linux; amd64)")
	})
}

func cliTokenBody(code string) string {
	return `{"code":"` + code + `","code_verifier":"` + cliTestVerifier + `","redirect_uri":"` + cliTestRedirect + `"}`
}

func TestOIDCHandler_CLIStart(t *testing.T) {
	f := newOIDCFixture(t, true)
	ch := cliTestChallenge()

	t.Run("a valid request sets the state cookie and redirects to the provider", func(t *testing.T) {
		resp := f.do(t, http.MethodGet, cliStartPath("keycloak", cliTestRedirect, ch, "S256", cliTestState), "")
		require.Equal(t, http.StatusFound, resp.StatusCode)
		assert.True(t, strings.HasPrefix(resp.Header.Get("Location"), f.idp.Issuer()))
		assert.NotNil(t, cookieOf(resp, oidcCLIStateName))
		assert.Nil(t, cookieOf(resp, oidcStateName), "the browser login cookie is left alone")
	})

	t.Run("an IPv6 loopback is accepted", func(t *testing.T) {
		resp := f.do(t, http.MethodGet, cliStartPath("keycloak", "http://[::1]:8080/", ch, "S256", cliTestState), "")
		assert.Equal(t, http.StatusFound, resp.StatusCode)
	})

	bad := map[string]string{
		"localhost":          cliStartPath("keycloak", "http://localhost:53412/", ch, "S256", cliTestState),
		"https":              cliStartPath("keycloak", "https://127.0.0.1:53412/", ch, "S256", cliTestState),
		"no port":            cliStartPath("keycloak", "http://127.0.0.1/", ch, "S256", cliTestState),
		"path":               cliStartPath("keycloak", "http://127.0.0.1:53412/cb", ch, "S256", cliTestState),
		"query":              cliStartPath("keycloak", "http://127.0.0.1:53412/?a=b", ch, "S256", cliTestState),
		"fragment":           cliStartPath("keycloak", "http://127.0.0.1:53412/#a", ch, "S256", cliTestState),
		"userinfo":           cliStartPath("keycloak", "http://u@127.0.0.1:53412/", ch, "S256", cliTestState),
		"remote host":        cliStartPath("keycloak", "http://example.com:53412/", ch, "S256", cliTestState),
		"127.0.0.1.evil.com": cliStartPath("keycloak", "http://127.0.0.1.evil.com:53412/", ch, "S256", cliTestState),
		"ipv4-mapped":        cliStartPath("keycloak", "http://[::ffff:127.0.0.1]:53412/", ch, "S256", cliTestState),
		"expanded ipv6":      cliStartPath("keycloak", "http://[0:0:0:0:0:0:0:1]:53412/", ch, "S256", cliTestState),
		"trailing dot":       cliStartPath("keycloak", "http://127.0.0.1.:53412/", ch, "S256", cliTestState),
		"leading zero port":  cliStartPath("keycloak", "http://127.0.0.1:053412/", ch, "S256", cliTestState),
		"plus port":          cliStartPath("keycloak", "http://127.0.0.1:+53412/", ch, "S256", cliTestState),
		"port 0":             cliStartPath("keycloak", "http://127.0.0.1:0/", ch, "S256", cliTestState),
		"port 65536":         cliStartPath("keycloak", "http://127.0.0.1:65536/", ch, "S256", cliTestState),
		"65 chars":           cliStartPath("keycloak", "http://127.0.0.1:"+strings.Repeat("0", 43)+"1/", ch, "S256", cliTestState),
		"double slash":       cliStartPath("keycloak", "http://127.0.0.1:1234//", ch, "S256", cliTestState),
		"encoded host":       cliStartPath("keycloak", "http://%31%32%37.0.0.1:53412/", ch, "S256", cliTestState),
		"backslash":          cliStartPath("keycloak", "http://127.0.0.1:53412/\\", ch, "S256", cliTestState),
		"missing uri":        cliStartPath("keycloak", "", ch, "S256", cliTestState),
		"plain method":       cliStartPath("keycloak", cliTestRedirect, ch, "plain", cliTestState),
		"no method":          cliStartPath("keycloak", cliTestRedirect, ch, "", cliTestState),
		"bad challenge":      cliStartPath("keycloak", cliTestRedirect, "short", "S256", cliTestState),
		"short state":        cliStartPath("keycloak", cliTestRedirect, ch, "S256", "short"),
		"state w/ space":     cliStartPath("keycloak", cliTestRedirect, ch, "S256", "cli state 0123456789"),
	}
	for name, path := range bad {
		t.Run("400 invalid_request: "+name, func(t *testing.T) {
			resp := f.do(t, http.MethodGet, path, "")
			require.Equal(t, http.StatusBadRequest, resp.StatusCode)
			assert.Contains(t, bodyOf(t, resp), `"invalid_request"`)
			assert.Empty(t, resp.Header.Get("Location"))
			assert.Nil(t, cookieOf(resp, oidcCLIStateName))
		})
	}

	t.Run("an unknown provider is a 404", func(t *testing.T) {
		resp := f.do(t, http.MethodGet, cliStartPath("nope", cliTestRedirect, ch, "S256", cliTestState), "")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("OIDC off is a 404", func(t *testing.T) {
		off := newOIDCFixture(t, false)
		resp := off.do(t, http.MethodGet, cliStartPath("keycloak", cliTestRedirect, ch, "S256", cliTestState), "")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestOIDCHandler_CLIFlow(t *testing.T) {
	t.Run("full flow: callback, confirm, then the token endpoint issues the session", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		acct := f.ssoAccount(t, "sso", "keycloak")
		_, browserRefresh, _ := f.session(t, acct)
		before := f.tokens.Count()
		stateCookie, state, nonce := f.beginCLI(t)
		f.token(nonce, "sso-keycloak", nil)

		cb := f.cliCallback(t, stateCookie, state, cookies(oidcRefreshName, browserRefresh))
		req, binder := f.pendingOf(t, cb)
		assert.Nil(t, cookieOf(cb, oidcRefreshName), "no refresh cookie for the browser")
		assert.Equal(t, before, f.tokens.Count(), "no session yet, the browser's one is untouched")
		assert.NotContains(t, cb.Header.Get("Location"), "127.0.0.1", "the code does not go back before the confirmation")

		look := f.confirmPost(t, "/lookup", `{"req":"`+req+`"}`, binder)
		require.Equal(t, http.StatusOK, look.StatusCode)
		var info struct {
			Username, Provider, Client string
		}
		f.decode(t, bodyOf(t, look), &info)
		assert.Equal(t, "sso", info.Username)
		assert.Equal(t, "KEYCLOAK", info.Provider)
		assert.Equal(t, "ostra CLI", info.Client)

		conf := f.confirmPost(t, "", `{"req":"`+req+`","approve":true}`, binder)
		require.Equal(t, http.StatusOK, conf.StatusCode)
		cleared := cookieOf(conf, oidcCLIConfirmName)
		require.NotNil(t, cleared)
		assert.Equal(t, "", cleared.Value, "the confirm cookie is cleared")
		var out0 struct{ Redirect string }
		f.decode(t, bodyOf(t, conf), &out0)
		loc, err := url.Parse(out0.Redirect)
		require.NoError(t, err)
		assert.Equal(t, "http://127.0.0.1:53412/", loc.Scheme+"://"+loc.Host+loc.Path, "not the SPA")
		assert.Equal(t, cliTestState, loc.Query().Get("state"))
		code := loc.Query().Get("code")
		require.NotEmpty(t, code)

		tok := f.cliToken(t, cliTokenBody(code))
		require.Equal(t, http.StatusOK, tok.StatusCode)
		assert.Equal(t, "no-store", tok.Header.Get("Cache-Control"))
		assert.Nil(t, cookieOf(tok, oidcRefreshName))
		var out struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			ExpiresIn    int64  `json:"expires_in"`
		}
		f.decode(t, bodyOf(t, tok), &out)
		assert.NotEmpty(t, out.AccessToken)
		assert.NotEmpty(t, out.RefreshToken)
		assert.Positive(t, out.ExpiresIn)
		assert.Equal(t, before+1, f.tokens.Count())

		replay := f.cliToken(t, cliTokenBody(code))
		require.Equal(t, http.StatusBadRequest, replay.StatusCode)
		assert.Contains(t, bodyOf(t, replay), `"invalid_grant"`)
	})

	t.Run("a failure goes to the loopback with the error and the CLI state", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, nonce := f.beginCLI(t)
		// Unknown identity, signup refused by the unverified email.
		f.token(nonce, "sub-x", nil)

		resp := f.cliCallback(t, stateCookie, state)

		require.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, "http://127.0.0.1:53412/?error=oidc_email_required&state="+cliTestState, resp.Header.Get("Location"))
	})

	t.Run("access_denied passes through to the loopback", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		stateCookie, state, _ := f.beginCLI(t)

		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?error=access_denied&state="+url.QueryEscape(state), "",
			cookies(oidcCLIStateName, stateCookie))

		assert.Equal(t, "http://127.0.0.1:53412/?error=access_denied&state="+cliTestState, resp.Header.Get("Location"))
	})

	t.Run("a replayed callback falls back to the SPA login error", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		acct := f.ssoAccount(t, "sso", "keycloak")
		_ = acct
		stateCookie, state, nonce := f.beginCLI(t)
		f.token(nonce, "sso-keycloak", nil)
		first := f.cliCallback(t, stateCookie, state)
		f.pendingOf(t, first)

		again := f.cliCallback(t, stateCookie, state)
		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", again.Header.Get("Location"))
	})

	t.Run("a callback without the state cookie falls back to the SPA login error", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		_, state, _ := f.beginCLI(t)
		resp := f.do(t, http.MethodGet, "/api/v1/auth/oidc/keycloak/callback?code=c&state="+url.QueryEscape(state), "")
		assert.Equal(t, oidcTestBase+"/#/auth/login?error=oidc_failed", resp.Header.Get("Location"))
	})
}

func TestOIDCHandler_CLIToken(t *testing.T) {
	t.Run("missing fields are invalid_request", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		for _, body := range []string{
			`{}`,
			`{"code":"c","code_verifier":"` + cliTestVerifier + `"}`,
			`{"code":"c","redirect_uri":"` + cliTestRedirect + `"}`,
			`{"code_verifier":"` + cliTestVerifier + `","redirect_uri":"` + cliTestRedirect + `"}`,
		} {
			resp := f.cliToken(t, body)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
			assert.Contains(t, bodyOf(t, resp), `"invalid_request"`)
		}
	})

	t.Run("an unknown code is invalid_grant", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		resp := f.cliToken(t, cliTokenBody("nope"))
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"invalid_grant"`)
	})

	t.Run("a wrong verifier or redirect_uri is invalid_grant", func(t *testing.T) {
		for name, mutate := range map[string]func(string) string{
			"verifier": func(b string) string { return strings.Replace(b, cliTestVerifier[:5], "AAAAA", 1) },
			"redirect": func(b string) string { return strings.Replace(b, "53412", "53413", 1) },
		} {
			t.Run(name, func(t *testing.T) {
				f := newOIDCFixture(t, true)
				f.ssoAccount(t, "sso", "keycloak")
				stateCookie, state, nonce := f.beginCLI(t)
				f.token(nonce, "sso-keycloak", nil)
				code := f.cliCode(t, stateCookie, state)

				tok := f.cliToken(t, mutate(cliTokenBody(code)))
				require.Equal(t, http.StatusBadRequest, tok.StatusCode)
				assert.Contains(t, bodyOf(t, tok), `"invalid_grant"`)
			})
		}
	})

	t.Run("a Redis failure is a 503", func(t *testing.T) {
		f := newOIDCFixture(t, true)
		f.flows.TakeCLICodeErr = errors.New("redis down")
		resp := f.cliToken(t, cliTokenBody("any"))
		require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"service_unavailable"`)
	})

	t.Run("OIDC off is a 404", func(t *testing.T) {
		f := newOIDCFixture(t, false)
		resp := f.cliToken(t, cliTokenBody("any"))
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestOIDCHandler_CLIStart_FailureGoesToTheLoopback(t *testing.T) {
	f := newOIDCFixture(t, true)
	f.flows.SaveFlowErr = errors.New("redis down")

	resp := f.do(t, http.MethodGet, cliStartPath("keycloak", cliTestRedirect, cliTestChallenge(), "S256", cliTestState), "")

	require.Equal(t, http.StatusFound, resp.StatusCode)
	assert.Equal(t, cliTestRedirect+"?error=oidc_failed&state="+cliTestState, resp.Header.Get("Location"))
	assert.Nil(t, cookieOf(resp, oidcCLIStateName))
}

func TestOIDCHandler_CLIStart_KeepsTheBrowserLoginState(t *testing.T) {
	f := newOIDCFixture(t, true)
	f.ssoAccount(t, "sso", "keycloak")
	// A browser login is in progress...
	loginCookie, loginState, loginNonce := f.beginLogin(t, "keycloak")
	// ...and the same browser starts a CLI login.
	cliCookie, cliState, cliNonce := f.beginCLI(t)
	assert.NotEqual(t, loginCookie, cliCookie)

	f.token(cliNonce, "sso-keycloak", nil)
	cli := f.cliCallback(t, cliCookie, cliState, cookies(oidcStateName, loginCookie))
	f.pendingOf(t, cli)
	cleared := cookieOf(cli, oidcCLIStateName)
	require.NotNil(t, cleared, "the CLI cookie is cleared")
	assert.Nil(t, cookieOf(cli, oidcStateName), "the browser login cookie is not cleared")

	f.token(loginNonce, "sso-keycloak", nil)
	login := f.callback(t, "keycloak", loginCookie, loginState)
	assert.Equal(t, oidcTestBase+"/#/auth/callback", login.Header.Get("Location"), "the browser login still completes")
}

func TestOIDCHandler_CLICallback_WrongCookie(t *testing.T) {
	f := newOIDCFixture(t, true)
	cookie, state, _ := f.beginCLI(t)
	// The browser cookie does not bind a CLI flow.
	resp := f.callback(t, "keycloak", cookie, state)
	assert.Equal(t, cliTestRedirect+"?error=oidc_failed&state="+cliTestState, resp.Header.Get("Location"))
}

func TestOIDCHandler_CLIConfirm(t *testing.T) {
	pending := func(t *testing.T) (*oidcFixture, string, string) {
		f := newOIDCFixture(t, true)
		f.ssoAccount(t, "sso", "keycloak")
		stateCookie, state, nonce := f.beginCLI(t)
		f.token(nonce, "sso-keycloak", nil)
		req, binder := f.pendingOf(t, f.cliCallback(t, stateCookie, state))
		return f, req, binder
	}

	t.Run("cancel redirects to the loopback with access_denied and no code exists", func(t *testing.T) {
		f, req, binder := pending(t)
		resp := f.confirmPost(t, "", `{"req":"`+req+`","approve":false}`, binder)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, bodyOf(t, resp), `"redirect":"http://127.0.0.1:53412/?error=access_denied\u0026state=`+cliTestState+`"`)
		assert.Equal(t, 0, f.flows.Codes())
	})

	t.Run("a decision counts once", func(t *testing.T) {
		f, req, binder := pending(t)
		body := `{"req":"` + req + `","approve":true}`
		require.Equal(t, http.StatusOK, f.confirmPost(t, "", body, binder).StatusCode)
		again := f.confirmPost(t, "", body, binder)
		require.Equal(t, http.StatusNotFound, again.StatusCode)
		assert.Contains(t, bodyOf(t, again), `"cli_request_not_found"`)
		assert.Equal(t, http.StatusNotFound, f.confirmPost(t, "/lookup", `{"req":"`+req+`"}`, binder).StatusCode)
	})

	t.Run("without or with another browser's cookie it is 404 and the request survives", func(t *testing.T) {
		f, req, binder := pending(t)
		for _, path := range []string{"", "/lookup"} {
			body := `{"req":"` + req + `","approve":true}`
			if path != "" {
				body = `{"req":"` + req + `"}`
			}
			for _, b := range []string{"", "wrong"} {
				resp := f.confirmPost(t, path, body, b)
				require.Equal(t, http.StatusNotFound, resp.StatusCode, path+" cookie="+b)
				assert.Contains(t, bodyOf(t, resp), `"cli_request_not_found"`)
			}
		}
		assert.Equal(t, 0, f.flows.Codes())
		assert.Equal(t, http.StatusOK, f.confirmPost(t, "", `{"req":"`+req+`","approve":true}`, binder).StatusCode)
	})

	t.Run("an unknown or expired request is 404", func(t *testing.T) {
		f, req, binder := pending(t)
		assert.Equal(t, http.StatusNotFound, f.confirmPost(t, "", `{"req":"nope","approve":true}`, binder).StatusCode)
		f.flows.ExpirePendingCLI()
		assert.Equal(t, http.StatusNotFound, f.confirmPost(t, "", `{"req":"`+req+`","approve":true}`, binder).StatusCode)
	})

	t.Run("invalid bodies are 400", func(t *testing.T) {
		f, req, binder := pending(t)
		for _, body := range []string{`{}`, `{"req":"` + req + `"}`, `{"approve":true}`} {
			resp := f.confirmPost(t, "", body, binder)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		}
		assert.Equal(t, http.StatusBadRequest, f.confirmPost(t, "/lookup", `{}`, binder).StatusCode)
	})

	t.Run("a Redis failure is a 503", func(t *testing.T) {
		f, req, binder := pending(t)
		f.flows.GetPendingCLIErr = errors.New("redis down")
		for path, body := range map[string]string{"": `{"req":"` + req + `","approve":true}`, "/lookup": `{"req":"` + req + `"}`} {
			resp := f.confirmPost(t, path, body, binder)
			require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
			assert.Contains(t, bodyOf(t, resp), `"service_unavailable"`)
		}
	})

	t.Run("OIDC off is a 404", func(t *testing.T) {
		f := newOIDCFixture(t, false)
		assert.Equal(t, http.StatusNotFound, f.confirmPost(t, "", `{"req":"x","approve":true}`, "b").StatusCode)
		assert.Equal(t, http.StatusNotFound, f.confirmPost(t, "/lookup", `{"req":"x"}`, "b").StatusCode)
	})
}
