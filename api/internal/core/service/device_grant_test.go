package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

type deviceHarness struct {
	t        *testing.T
	svc      *DeviceGrantService
	auth     *AuthService
	store    *mock.MockDeviceGrantStore
	accounts *mock.MockAccountRepository
	tokens   *mock.MockRefreshTokenRepository
	sessions *SessionService
	events   *mock.MockLoginEventRepository
}

func newDeviceHarness(t *testing.T) *deviceHarness {
	t.Helper()
	accounts := mock.NewMockAccountRepository()
	tokens := mock.NewMockRefreshTokenRepository()
	events := mock.NewMockLoginEventRepository()
	eventSvc := NewLoginEventService(events)
	sessions := NewSessionService(mock.NewMockSessionRepository().WithRefreshTokens(tokens))
	auth := setupAuthService(accounts, tokens).WithSessionService(sessions).WithLoginEventService(eventSvc)
	store := mock.NewMockDeviceGrantStore()
	return &deviceHarness{
		t: t, svc: NewDeviceGrantService(store, accounts, tokens, auth, eventSvc),
		auth: auth, store: store, accounts: accounts, tokens: tokens, sessions: sessions, events: events,
	}
}

func (h *deviceHarness) account() *domain.Account {
	h.t.Helper()
	a := factory.NewAccountBuilder().WithUsername("sso").WithEmail("sso@example.test").WithoutPassword().Build()
	require.NoError(h.t, h.accounts.Create(context.Background(), a))
	return a
}

// session opens a session and returns its raw refresh token and sid.
func (h *deviceHarness) session(a *domain.Account) (string, uuid.UUID) {
	h.t.Helper()
	res, err := h.auth.issueSession(context.Background(), a, domain.ClientInfo{})
	require.NoError(h.t, err)
	rt, err := h.tokens.GetByHash(context.Background(), HashSHA256(res.RefreshToken))
	require.NoError(h.t, err)
	require.NotNil(h.t, rt)
	return res.RefreshToken, rt.FamilyID
}

var cliClient = domain.ClientInfo{IP: "198.51.100.9", UserAgent: "ostra/0.9.0 (linux; amd64)"}

func TestNormalizeDeviceUserCode(t *testing.T) {
	for in, want := range map[string]string{
		"WDJB-MJHT":  "WDJBMJHT",
		"wdjb mjht":  "WDJBMJHT",
		" wdjb-mjht": "WDJBMJHT",
		"WDJBMJHT":   "WDJBMJHT",
	} {
		got, ok := NormalizeDeviceUserCode(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	for _, bad := range []string{"", "WDJB", "WDJB-MJHTT", "AEIO-UAEI", "WDJB-MJH1"} {
		_, ok := NormalizeDeviceUserCode(bad)
		assert.False(t, ok, bad)
	}
}

func TestDeviceGrant_CreateFormat(t *testing.T) {
	h := newDeviceHarness(t)
	code, err := h.svc.Create(context.Background(), cliClient)
	require.NoError(t, err)
	assert.Len(t, code.UserCode, 9)
	assert.Equal(t, "-", code.UserCode[4:5])
	_, ok := NormalizeDeviceUserCode(code.UserCode)
	assert.True(t, ok, "the displayed code is a valid one")
	assert.GreaterOrEqual(t, len(code.DeviceCode), 43)
	assert.EqualValues(t, 600, code.ExpiresIn)
	assert.EqualValues(t, 5, code.Interval)
}

func TestDeviceGrant_Flow(t *testing.T) {
	ctx := context.Background()

	t.Run("pending, slow_down, then approve mints a session for the CLI", func(t *testing.T) {
		h := newDeviceHarness(t)
		approver := h.account()
		refresh, sid := h.session(approver)
		code, err := h.svc.Create(ctx, cliClient)
		require.NoError(t, err)

		_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceAuthorizationPending)
		_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceSlowDown)
		h.store.ClearPoll()

		require.NoError(t, h.svc.Decide(ctx, approver.ID, sid, refresh, strings.ToLower(code.UserCode), true))

		res, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
		require.NoError(t, err)
		assert.NotEmpty(t, res.AccessToken)
		assert.NotEmpty(t, res.RefreshToken)

		// The session carries the CLI's client info, not the approver's.
		sessions, err := h.sessions.ListActive(ctx, approver.ID)
		require.NoError(t, err)
		var cli *domain.Session
		for _, s := range sessions {
			if s.UserAgent == cliClient.UserAgent {
				cli = s
			}
		}
		require.NotNil(t, cli)
		assert.Equal(t, cliClient.IP, cli.IP)

		all, err := h.events.ListByAccountID(ctx, approver.ID, 100, nil)
		require.NoError(t, err)
		var meta map[string]string
		for _, e := range all {
			if e.EventType == domain.LoginEventLogin && e.Metadata["method"] == "device" {
				meta = e.Metadata
			}
		}
		assert.Equal(t, map[string]string{"method": "device", "client": "ostra"}, meta)

		_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceExpired, "the grant is collected once")
	})

	t.Run("deny gives access_denied once", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		require.NoError(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, false))
		_, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceAccessDenied)
		_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceExpired)
	})

	t.Run("a second decision finds nothing", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		require.NoError(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true))
		err := h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, false)
		assert.ErrorIs(t, err, ErrDeviceCodeNotFound)
		_, err = h.svc.Lookup(ctx, code.UserCode)
		assert.ErrorIs(t, err, ErrDeviceCodeNotFound, "a decided code cannot be looked up")
	})

	t.Run("expired codes", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		h.store.Expire()
		_, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceExpired)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true), ErrDeviceCodeNotFound)
	})

	t.Run("lookup shows the requester", func(t *testing.T) {
		h := newDeviceHarness(t)
		code, _ := h.svc.Create(ctx, cliClient)
		grant, err := h.svc.Lookup(ctx, code.UserCode)
		require.NoError(t, err)
		assert.Equal(t, cliClient.IP, grant.IP)
		assert.Equal(t, cliClient.UserAgent, grant.UserAgent)
		_, err = h.svc.Lookup(ctx, "BCDF-GHJK")
		assert.ErrorIs(t, err, ErrDeviceCodeNotFound)
		_, err = h.svc.Lookup(ctx, "not a code")
		assert.ErrorIs(t, err, ErrDeviceCodeNotFound)
	})
}

func TestDeviceGrant_DecideGuards(t *testing.T) {
	ctx := context.Background()

	t.Run("refresh cookie of another session", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		_, sid := h.session(a)
		otherRefresh, _ := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		err := h.svc.Decide(ctx, a.ID, sid, otherRefresh, code.UserCode, true)
		assert.ErrorIs(t, err, ErrDeviceSessionRequired)
		_, err = h.svc.Lookup(ctx, code.UserCode)
		assert.NoError(t, err, "a refused decision leaves the request pending")
	})

	t.Run("no cookie, no session id, unknown cookie", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, "", code.UserCode, true), ErrDeviceSessionRequired)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, uuid.Nil, refresh, code.UserCode, true), ErrDeviceSessionRequired)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, "nope", code.UserCode, true), ErrDeviceSessionRequired)
	})

	t.Run("cookie of another account", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		b := factory.NewAccountBuilder().WithUsername("b").WithEmail("b@example.test").WithoutPassword().Build()
		require.NoError(t, h.accounts.Create(ctx, b))
		bRefresh, _ := h.session(b)
		_, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, bRefresh, code.UserCode, true), ErrDeviceSessionRequired)
	})

	t.Run("revoked session", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		require.NoError(t, h.sessions.RevokeByFamily(ctx, sid))
		code, _ := h.svc.Create(ctx, cliClient)
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true), ErrDeviceSessionRequired)
	})

	t.Run("account pending deletion", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		require.NoError(t, h.accounts.RequestDeletion(ctx, a.ID))
		assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true), ErrAccountNotFound)
	})

	t.Run("account deleted between approve and poll", func(t *testing.T) {
		h := newDeviceHarness(t)
		a := h.account()
		refresh, sid := h.session(a)
		code, _ := h.svc.Create(ctx, cliClient)
		require.NoError(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true))
		require.NoError(t, h.accounts.RequestDeletion(ctx, a.ID))
		_, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
		assert.ErrorIs(t, err, ErrDeviceAccessDenied)
	})
}

func TestDeviceGrant_StoreDownFailsClosed(t *testing.T) {
	ctx := context.Background()
	h := newDeviceHarness(t)
	a := h.account()
	refresh, sid := h.session(a)
	code, err := h.svc.Create(ctx, cliClient)
	require.NoError(t, err)

	boom := errors.New("redis down")
	h.store.Err = boom
	_, err = h.svc.Create(ctx, cliClient)
	assert.ErrorIs(t, err, boom)
	_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
	assert.ErrorIs(t, err, boom)
	_, err = h.svc.Lookup(ctx, code.UserCode)
	assert.ErrorIs(t, err, boom)
	assert.ErrorIs(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true), boom)
}

func TestDeviceGrant_MintFailureKeepsTheApproval(t *testing.T) {
	ctx := context.Background()
	h := newDeviceHarness(t)
	a := h.account()
	refresh, sid := h.session(a)
	code, _ := h.svc.Create(ctx, cliClient)
	require.NoError(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true))

	boom := errors.New("db blip")
	h.accounts.GetByIDErr = boom
	_, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
	assert.ErrorIs(t, err, boom)

	h.accounts.GetByIDErr = nil
	res, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
	require.NoError(t, err, "the next poll mints the session")
	assert.NotEmpty(t, res.RefreshToken)

	_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
	assert.ErrorIs(t, err, ErrDeviceExpired, "and it is collected once")
}

func TestDeviceGrant_SecondPollerWhileIssuingDoesNotMint(t *testing.T) {
	ctx := context.Background()
	h := newDeviceHarness(t)
	a := h.account()
	refresh, sid := h.session(a)
	code, _ := h.svc.Create(ctx, cliClient)
	require.NoError(t, h.svc.Decide(ctx, a.ID, sid, refresh, code.UserCode, true))

	// A first poller holds the claim (mints, not finished yet).
	claimed, _, err := h.store.Poll(ctx, HashSHA256(code.DeviceCode), DeviceInterval)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	h.store.ClearPoll()

	_, err = h.svc.Token(ctx, code.DeviceCode, cliClient)
	assert.ErrorIs(t, err, ErrDeviceAuthorizationPending)
}

func TestDeviceGrant_CancelledRequestStillReleasesTheGrant(t *testing.T) {
	h := newDeviceHarness(t)
	a := h.account()
	refresh, sid := h.session(a)
	code, _ := h.svc.Create(context.Background(), cliClient)
	require.NoError(t, h.svc.Decide(context.Background(), a.ID, sid, refresh, code.UserCode, true))

	// The request is cancelled and the mint fails: the release must still go through.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.accounts.GetByIDErr = errors.New("cancelled mid-mint")
	_, err := h.svc.Token(ctx, code.DeviceCode, cliClient)
	require.Error(t, err)

	h.accounts.GetByIDErr = nil
	res, err := h.svc.Token(context.Background(), code.DeviceCode, cliClient)
	require.NoError(t, err, "the grant is back to approved, not stuck issuing")
	assert.NotEmpty(t, res.RefreshToken)
}
