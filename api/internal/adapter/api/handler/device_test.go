package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

const (
	deviceBase       = "https://ostrakon.example.test"
	deviceCookieName = "os_refresh"
	deviceIPHeader   = "X-Test-Client-IP"
)

var deviceIPSeq atomic.Uint32

// deviceFixture is the full router with the device grant on mocks. Each request
// gets its own client IP (rate-limit counters are process-wide).
type deviceFixture struct {
	router   *api.Router
	jwt      *service.JWTService
	accounts *mock.MockAccountRepository
	tokens   *mock.MockRefreshTokenRepository
	store    *mock.MockDeviceGrantStore
}

func newDeviceFixture(t *testing.T, enabled bool) *deviceFixture {
	t.Helper()
	cfg := testAuthConfig()
	accounts := mock.NewMockAccountRepository()
	tokens := mock.NewMockRefreshTokenRepository()
	store := mock.NewMockDeviceGrantStore()
	jwt := service.NewJWTService(cfg)
	events := service.NewLoginEventService(mock.NewMockLoginEventRepository())
	authService := service.NewAuthService(accounts, tokens, jwt, cfg).WithLoginEventService(events)

	limiter := middleware.NewRateLimiter(nil)
	rc := api.RouterConfig{
		AuthMiddleware: middleware.NewAuthMiddleware(jwt, mock.NewMockAPIKeyRepository(), accounts),
		RateLimiter:    limiter,
		AuthHandler:    handler.NewAuthHandler(authService),
		ProxyHeader:    deviceIPHeader,
		TrustedProxies: []string{"0.0.0.0/32"},
	}
	if enabled {
		svc := service.NewDeviceGrantService(store, accounts, tokens, authService, events)
		rc.DeviceHandler = handler.NewDeviceHandler(svc, deviceBase+"/", deviceCookieName, limiter)
	}
	router := api.NewRouter(rc)
	t.Cleanup(router.Stop)
	return &deviceFixture{router: router, jwt: jwt, accounts: accounts, tokens: tokens, store: store}
}

func (f *deviceFixture) do(t *testing.T, path, body string, opts ...reqOpt) *http.Response {
	t.Helper()
	req := testutil.NewRequest(http.MethodPost, "/api/v1/auth/device/"+path, strings.NewReader(body))
	n := deviceIPSeq.Add(1)
	req.Header.Set(deviceIPHeader, netip.AddrFrom4([4]byte{198, 51, byte(n >> 8), byte(n)}).String())
	req.Header.Set("User-Agent", "ostra/0.9.0 (linux; amd64)")
	for _, o := range opts {
		o(req)
	}
	resp, err := f.router.App().Test(req, -1)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func (f *deviceFixture) account(t *testing.T) *domain.Account {
	t.Helper()
	a := factory.NewAccountBuilder().WithUsername("u" + uuid.NewString()[:8]).WithEmail(uuid.NewString()[:8] + "@example.com").WithoutPassword().Build()
	require.NoError(t, f.accounts.Create(context.Background(), a))
	return a
}

// session opens a session: JWT with sid and the refresh cookie value.
func (f *deviceFixture) session(t *testing.T, a *domain.Account) (jwt, refresh string, sid uuid.UUID) {
	t.Helper()
	sid = uuid.New()
	refresh = "raw-refresh-" + uuid.NewString()
	rt := factory.NewRefreshTokenBuilder().WithAccountID(a.ID).WithTokenHash(service.HashSHA256(refresh)).WithFamilyID(sid).Build()
	require.NoError(t, f.tokens.Create(context.Background(), rt))
	token, err := f.jwt.GenerateForSession(a.ID, domain.PlanFree, sid)
	require.NoError(t, err)
	return token, refresh, sid
}

type deviceStart struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int64  `json:"expires_in"`
	Interval                int64  `json:"interval"`
}

func (f *deviceFixture) start(t *testing.T) deviceStart {
	t.Helper()
	resp := f.do(t, "code", "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out deviceStart
	require.NoError(t, json.Unmarshal([]byte(bodyOf(t, resp)), &out))
	return out
}

func codeBody(code string) string { return fmt.Sprintf(`{"user_code":%q}`, code) }

func errorOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(bodyOf(t, resp)), &e))
	return e.Error
}

func TestDeviceHandler_Disabled(t *testing.T) {
	f := newDeviceFixture(t, false)
	for _, path := range []string{"code", "token"} {
		resp := f.do(t, path, `{"device_code":"x"}`)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, path)
		assert.Equal(t, "device_flow_disabled", errorOf(t, resp), path)
	}
	jwt, refresh, _ := f.session(t, f.account(t))
	resp := f.do(t, "approve", codeBody("BCDF-GHJK"), bearer(jwt), cookies(deviceCookieName, refresh))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "device_flow_disabled", errorOf(t, resp))
}

func TestDeviceHandler_Code(t *testing.T) {
	f := newDeviceFixture(t, true)
	got := f.start(t)
	assert.Equal(t, deviceBase+"/#/device", got.VerificationURI)
	assert.Equal(t, deviceBase+"/#/device?code="+got.UserCode, got.VerificationURIComplete)
	assert.Regexp(t, `^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`, got.UserCode)
	assert.EqualValues(t, 600, got.ExpiresIn)
	assert.EqualValues(t, 5, got.Interval)
	assert.NotEmpty(t, got.DeviceCode)
}

func TestDeviceHandler_FullFlow(t *testing.T) {
	f := newDeviceFixture(t, true)
	a := f.account(t)
	jwt, refresh, _ := f.session(t, a)
	got := f.start(t)

	resp := f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "authorization_pending", errorOf(t, resp))
	resp = f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, "slow_down", errorOf(t, resp))
	f.store.ClearPoll()

	resp = f.do(t, "lookup", codeBody(strings.ToLower(got.UserCode)), bearer(jwt))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var look map[string]any
	require.NoError(t, json.Unmarshal([]byte(bodyOf(t, resp)), &look))
	assert.Equal(t, "ostra CLI", look["client"])
	assert.Equal(t, "ostra/0.9.0 (linux; amd64)", look["user_agent"])
	assert.NotEmpty(t, look["ip"])
	assert.NotEmpty(t, look["viewer_ip"])
	assert.NotEmpty(t, look["created_at"])
	assert.NotEmpty(t, look["expires_at"])

	resp = f.do(t, "approve", codeBody(got.UserCode), bearer(jwt), cookies(deviceCookieName, refresh))
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	resp = f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, resp.Cookies(), "the CLI gets tokens in the body, no cookie")
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	require.NoError(t, json.Unmarshal([]byte(bodyOf(t, resp)), &tok))
	assert.NotEmpty(t, tok.AccessToken)
	assert.NotEmpty(t, tok.RefreshToken)

	resp = f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, "expired_token", errorOf(t, resp))
}

func TestDeviceHandler_Deny(t *testing.T) {
	f := newDeviceFixture(t, true)
	jwt, refresh, _ := f.session(t, f.account(t))
	got := f.start(t)
	resp := f.do(t, "deny", codeBody(got.UserCode), bearer(jwt), cookies(deviceCookieName, refresh))
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp = f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "access_denied", errorOf(t, resp))
}

func TestDeviceHandler_ApproveNeedsTheSessionCookie(t *testing.T) {
	f := newDeviceFixture(t, true)
	a := f.account(t)
	jwt, refresh, _ := f.session(t, a)
	_, otherRefresh, _ := f.session(t, a)
	got := f.start(t)

	for name, opts := range map[string][]reqOpt{
		"no cookie":       {bearer(jwt)},
		"other session":   {bearer(jwt), cookies(deviceCookieName, otherRefresh)},
		"unknown cookie":  {bearer(jwt), cookies(deviceCookieName, "nope")},
		"no bearer token": {cookies(deviceCookieName, refresh)},
	} {
		resp := f.do(t, "approve", codeBody(got.UserCode), opts...)
		if name == "no bearer token" {
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, name)
			continue
		}
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, name)
		assert.Equal(t, "session_required", errorOf(t, resp), name)
	}

	// Still pending: nothing was decided.
	resp := f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, "authorization_pending", errorOf(t, resp))
}

func TestDeviceHandler_PendingDeletionRefused(t *testing.T) {
	f := newDeviceFixture(t, true)
	a := f.account(t)
	jwt, refresh, _ := f.session(t, a)
	got := f.start(t)
	require.NoError(t, f.accounts.RequestDeletion(context.Background(), a.ID))
	resp := f.do(t, "approve", codeBody(got.UserCode), bearer(jwt), cookies(deviceCookieName, refresh))
	// The auth middleware may already turn a pending-deletion account away.
	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, resp.StatusCode)
	resp = f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, "authorization_pending", errorOf(t, resp))
}

func TestDeviceHandler_UnknownAndBadInput(t *testing.T) {
	f := newDeviceFixture(t, true)
	jwt, refresh, _ := f.session(t, f.account(t))

	resp := f.do(t, "lookup", codeBody("BCDF-GHJK"), bearer(jwt))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "device_code_not_found", errorOf(t, resp))
	resp = f.do(t, "lookup", codeBody("garbage"), bearer(jwt))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp = f.do(t, "approve", codeBody("BCDF-GHJK"), bearer(jwt), cookies(deviceCookieName, refresh))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp = f.do(t, "lookup", codeBody(""), bearer(jwt))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp = f.do(t, "lookup", codeBody("BCDF-GHJK"))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp = f.do(t, "token", `{}`)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp = f.do(t, "token", `{"device_code":"unknown"}`)
	assert.Equal(t, "expired_token", errorOf(t, resp))
}

func TestDeviceHandler_LookupRateLimit(t *testing.T) {
	f := newDeviceFixture(t, true)
	a := f.account(t)
	jwt, _, _ := f.session(t, a)
	limited := 0
	for i := 0; i < 25; i++ {
		resp := f.do(t, "lookup", codeBody("BCDF-GHJK"), bearer(jwt))
		if resp.StatusCode == http.StatusTooManyRequests {
			limited++
			assert.Equal(t, "rate_limited", errorOf(t, resp))
		}
	}
	assert.Equal(t, 5, limited, "20 attempts per account, then 429")

	// A correct code does not get through once the budget is spent.
	got := f.start(t)
	resp := f.do(t, "lookup", codeBody(got.UserCode), bearer(jwt))
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
}

func TestDeviceHandler_StoreDownFailsClosed(t *testing.T) {
	f := newDeviceFixture(t, true)
	jwt, refresh, _ := f.session(t, f.account(t))
	got := f.start(t)
	f.store.Err = errors.New("redis down")

	assert.Equal(t, http.StatusServiceUnavailable, f.do(t, "code", "").StatusCode)
	resp := f.do(t, "token", fmt.Sprintf(`{"device_code":%q}`, got.DeviceCode))
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable, f.do(t, "lookup", codeBody(got.UserCode), bearer(jwt)).StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable,
		f.do(t, "approve", codeBody(got.UserCode), bearer(jwt), cookies(deviceCookieName, refresh)).StatusCode)
}
