package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oidcadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/oidc"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/oidctest"
)

const (
	oidcClientID = "ostrakon"
	oidcBaseURL  = "https://ostrakon.example.test"
)

// oidcHarness wires the OIDC service on mocks, a real adapter and a fake IdP.
// Three providers point at the same IdP: "keycloak" (signup allowed), "closed"
// (signup refused) and "other" (to test provider mismatches).
type oidcHarness struct {
	t          *testing.T
	svc        *OIDCService
	auth       *AuthService
	idp        *oidctest.IdP
	flows      *mock.MockOIDCFlowStore
	accounts   *mock.MockAccountRepository
	identities port.AuthIdentityRepository
	mockIDs    *mock.MockAuthIdentityRepository
	tokens     *mock.MockRefreshTokenRepository
	sessions   *SessionService
	events     *mock.MockLoginEventRepository
}

func newOIDCHarness(t *testing.T, wrapIdentities func(*mock.MockAuthIdentityRepository) port.AuthIdentityRepository) *oidcHarness {
	t.Helper()
	idp := oidctest.New(t)
	accounts := mock.NewMockAccountRepository()
	mockIDs := mock.NewMockAuthIdentityRepository(accounts)
	var identities port.AuthIdentityRepository = mockIDs
	if wrapIdentities != nil {
		identities = wrapIdentities(mockIDs)
	}
	tokens := mock.NewMockRefreshTokenRepository()
	events := mock.NewMockLoginEventRepository()
	eventSvc := NewLoginEventService(events)
	sessions := NewSessionService(mock.NewMockSessionRepository().WithRefreshTokens(tokens))
	auth := setupAuthService(accounts, tokens).WithSessionService(sessions).WithLoginEventService(eventSvc)

	httpClient := &http.Client{Timeout: 5 * time.Second}
	var providers []port.OIDCProvider
	for _, p := range []struct {
		id     string
		signup bool
	}{{"keycloak", true}, {"closed", false}, {"other", true}} {
		providers = append(providers, oidcadapter.New(config.OIDCProvider{
			ID: p.id, Name: p.id, Issuer: idp.Issuer(), ClientID: oidcClientID, ClientSecret: "secret", AllowSignup: p.signup,
		}, oidcBaseURL, httpClient))
	}

	flows := mock.NewMockOIDCFlowStore()
	svc := NewOIDCService(providers, flows, accounts, identities, tokens, auth, eventSvc)
	return &oidcHarness{
		t: t, svc: svc, auth: auth, idp: idp, flows: flows, accounts: accounts,
		identities: identities, mockIDs: mockIDs, tokens: tokens, sessions: sessions, events: events,
	}
}

// account stores an account; withPassword picks a password account or an SSO-only one.
func (h *oidcHarness) account(username, email string, withPassword bool) *domain.Account {
	h.t.Helper()
	b := factory.NewAccountBuilder().WithUsername(username).WithEmail(email)
	if withPassword {
		hash, err := HashArgon2(testPassword, testAuthConfig())
		require.NoError(h.t, err)
		b = b.WithPasswordHash(hash)
	} else {
		b = b.WithoutPassword()
	}
	account := b.Build()
	require.NoError(h.t, h.accounts.Create(context.Background(), account))
	return account
}

// link stores an identity of the account at the provider, issued by the fake IdP.
func (h *oidcHarness) link(account *domain.Account, provider, subject string) {
	h.t.Helper()
	identity := domain.NewAuthIdentity(account.ID, provider, h.idp.Issuer(), subject, nil)
	require.NoError(h.t, h.identities.Create(context.Background(), identity))
}

// session opens a session for the account and returns its raw refresh token and sid.
func (h *oidcHarness) session(account *domain.Account) (string, uuid.UUID) {
	h.t.Helper()
	res, err := h.auth.issueSession(context.Background(), account, domain.ClientInfo{})
	require.NoError(h.t, err)
	rt, err := h.tokens.GetByHash(context.Background(), HashSHA256(res.RefreshToken))
	require.NoError(h.t, err)
	require.NotNil(h.t, rt)
	return res.RefreshToken, rt.FamilyID
}

// begin starts a flow and returns the state and the nonce the provider must echo.
func (h *oidcHarness) begin(provider string, mode port.OIDCFlowMode, accountID, sessionID uuid.UUID) (state, nonce string) {
	h.t.Helper()
	state, authURL, err := h.svc.Start(context.Background(), provider, mode, accountID, sessionID)
	require.NoError(h.t, err)
	u, err := url.Parse(authURL)
	require.NoError(h.t, err)
	return state, u.Query().Get("nonce")
}

// idToken queues the ID token the IdP returns at the token endpoint.
func (h *oidcHarness) idToken(nonce, subject string, extra map[string]any) {
	claims := h.idp.Claims(oidcClientID, nonce, subject)
	for k, v := range extra {
		claims[k] = v
	}
	h.idp.NextToken(claims)
}

func (h *oidcHarness) callback(provider, state, refresh string) (*CallbackResult, error) {
	return h.svc.Callback(context.Background(), CallbackInput{
		ProviderID: provider, CookieState: state, QueryState: state, Code: "code", RefreshToken: refresh,
	})
}

// login runs a whole login flow for a subject and returns the callback outcome.
func (h *oidcHarness) login(provider, subject string, extra map[string]any) (*CallbackResult, error) {
	state, nonce := h.begin(provider, port.OIDCModeLogin, uuid.Nil, uuid.Nil)
	h.idToken(nonce, subject, extra)
	return h.callback(provider, state, "")
}

func (h *oidcHarness) eventsOf(accountID uuid.UUID, eventType domain.LoginEventType) []*domain.LoginEvent {
	h.t.Helper()
	all, err := h.events.ListByAccountID(context.Background(), accountID, 100, nil)
	require.NoError(h.t, err)
	var out []*domain.LoginEvent
	for _, e := range all {
		if e.EventType == eventType {
			out = append(out, e)
		}
	}
	return out
}

func (h *oidcHarness) identityCount(accountID uuid.UUID) int {
	h.t.Helper()
	ids, err := h.identities.ListByAccount(context.Background(), accountID)
	require.NoError(h.t, err)
	return len(ids)
}

// seed stores the account that makes the instance non-empty: an SSO signup never
// creates the first account.
func (h *oidcHarness) seed() *domain.Account {
	h.t.Helper()
	return h.account("seed", "seed@example.test", true)
}

func (h *oidcHarness) accountCount() int {
	h.t.Helper()
	all, err := h.accounts.GetAll(context.Background())
	require.NoError(h.t, err)
	return len(all)
}

// --- Start ---

func TestOIDCService_Start(t *testing.T) {
	ctx := context.Background()

	t.Run("login flow saves state and returns the authorization URL", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, authURL, err := h.svc.Start(ctx, "keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		require.NoError(t, err)
		assert.NotEmpty(t, state)
		assert.Equal(t, 1, h.flows.Flows())

		u, err := url.Parse(authURL)
		require.NoError(t, err)
		assert.Equal(t, state, u.Query().Get("state"))
		assert.NotEmpty(t, u.Query().Get("nonce"))
		assert.Equal(t, "S256", u.Query().Get("code_challenge_method"))
		assert.Empty(t, u.Query().Get("prompt"), "a plain login does not force a fresh login")
	})

	t.Run("step-up forces a fresh login at the provider", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		_, authURL, err := h.svc.Start(ctx, "keycloak", port.OIDCModeStepUp, uuid.New(), uuid.New())
		require.NoError(t, err)
		u, err := url.Parse(authURL)
		require.NoError(t, err)
		assert.Equal(t, "login", u.Query().Get("prompt"))
		assert.Equal(t, "0", u.Query().Get("max_age"))
	})

	t.Run("link and step-up refuse a missing session", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		for _, mode := range []port.OIDCFlowMode{port.OIDCModeLink, port.OIDCModeStepUp} {
			_, _, err := h.svc.Start(ctx, "keycloak", mode, uuid.New(), uuid.Nil)
			assert.ErrorIs(t, err, ErrStepUpRequired, string(mode))
			_, _, err = h.svc.Start(ctx, "keycloak", mode, uuid.Nil, uuid.New())
			assert.ErrorIs(t, err, ErrStepUpRequired, string(mode))
		}
		assert.Equal(t, 0, h.flows.Flows())
	})

	t.Run("unknown provider", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		_, _, err := h.svc.Start(ctx, "nope", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})

	t.Run("unreachable provider leaves no pending flow", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.idp.SetDown(true)
		_, _, err := h.svc.Start(ctx, "keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		assert.ErrorIs(t, err, port.ErrOIDCUnavailable)
		assert.Equal(t, 0, h.flows.Flows())
	})

	t.Run("flow store failure fails closed", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.flows.SaveFlowErr = errors.New("redis down")
		_, _, err := h.svc.Start(ctx, "keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		assert.Error(t, err)
	})
}

// --- Callback order ---

func TestOIDCService_Callback_Order(t *testing.T) {
	ctx := context.Background()

	t.Run("missing or different state cookie never reaches the store or the IdP", func(t *testing.T) {
		for name, cookie := range map[string]string{"missing": "", "different": "forged"} {
			t.Run(name, func(t *testing.T) {
				h := newOIDCHarness(t, nil)
				state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
				h.idToken(nonce, "sub-1", nil)

				_, err := h.svc.Callback(ctx, CallbackInput{ProviderID: "keycloak", CookieState: cookie, QueryState: state, Code: "c"})
				assert.ErrorIs(t, err, ErrOIDCFailed)
				var flowErr *OIDCFlowError
				assert.False(t, errors.As(err, &flowErr), "no flow was taken, no mode")
				assert.Equal(t, 1, h.flows.Flows(), "the pending flow was not consumed")
				assert.Empty(t, h.idp.TokenRequests(), "the token endpoint was not called")
			})
		}
	})

	t.Run("a replayed state fails and never reaches the IdP again", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")

		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)
		_, err := h.callback("keycloak", state, "")
		require.NoError(t, err)

		_, err = h.callback("keycloak", state, "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Len(t, h.idp.TokenRequests(), 1)
	})

	t.Run("provider mismatch", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)

		_, err := h.callback("other", state, "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Empty(t, h.idp.TokenRequests())
		assert.Equal(t, 0, h.flows.Flows(), "the state is spent")
	})

	t.Run("unknown state", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		_, err := h.callback("keycloak", "never-started", "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Empty(t, h.idp.TokenRequests())
	})

	t.Run("flow store failure fails closed", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)
		h.flows.TakeFlowErr = errors.New("redis down")

		_, err := h.callback("keycloak", state, "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Empty(t, h.idp.TokenRequests())
	})

	t.Run("access_denied is silent, in login, link and step-up modes, and consumes the flow", func(t *testing.T) {
		for _, mode := range []port.OIDCFlowMode{port.OIDCModeLogin, port.OIDCModeLink, port.OIDCModeStepUp} {
			t.Run(string(mode), func(t *testing.T) {
				h := newOIDCHarness(t, nil)
				accountID, sid := uuid.Nil, uuid.Nil
				if mode != port.OIDCModeLogin {
					accountID, sid = uuid.New(), uuid.New()
				}
				state, _ := h.begin("keycloak", mode, accountID, sid)

				res, err := h.svc.Callback(ctx, CallbackInput{
					ProviderID: "keycloak", CookieState: state, QueryState: state, IdPError: "access_denied",
				})
				require.NoError(t, err)
				assert.True(t, res.Silent)
				assert.Equal(t, mode, res.Mode)
				assert.Equal(t, 0, h.flows.Flows())
				assert.Empty(t, h.idp.TokenRequests())
			})
		}
	})

	t.Run("any other IdP error fails", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, _ := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		_, err := h.svc.Callback(ctx, CallbackInput{
			ProviderID: "keycloak", CookieState: state, QueryState: state, IdPError: "server_error",
		})
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Empty(t, h.idp.TokenRequests())
	})

	t.Run("a rejected ID token fails and creates nothing", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", map[string]any{"email": "new@example.test", "email_verified": true})
		h.idp.SignWithForeignKey()

		_, err := h.callback("keycloak", state, "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 0, h.accountCount())
	})

	t.Run("the nonce of the flow is enforced", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		state, _ := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken("another-nonce", "sub-1", map[string]any{"email": "new@example.test", "email_verified": true})

		_, err := h.callback("keycloak", state, "")
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 0, h.accountCount())
	})
}

// --- Login and signup ---

func TestOIDCService_Login(t *testing.T) {
	ctx := context.Background()

	t.Run("known identity logs in, bound to a session, and records the event", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")

		res, err := h.login("keycloak", "sub-1", nil)
		require.NoError(t, err)
		require.NotNil(t, res.Login)
		assert.Equal(t, port.OIDCModeLogin, res.Mode)
		assert.NotEmpty(t, res.Login.RefreshToken)

		claims, err := h.auth.jwtService.Validate(res.Login.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, account.ID, claims.AccountID)
		rt, err := h.tokens.GetByHash(ctx, HashSHA256(res.Login.RefreshToken))
		require.NoError(t, err)
		require.NotNil(t, rt)
		assert.Equal(t, rt.FamilyID, claims.SID, "the access token carries the session id")

		events := h.eventsOf(account.ID, domain.LoginEventOIDCLogin)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak"}, events[0].Metadata)
	})

	t.Run("the browser's previous session is revoked", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		oldRefresh, _ := h.session(account)

		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)
		_, err := h.callback("keycloak", state, oldRefresh)
		require.NoError(t, err)

		rt, err := h.tokens.GetByHash(ctx, HashSHA256(oldRefresh))
		require.NoError(t, err)
		assert.Nil(t, rt, "the old refresh token is gone")
	})

	t.Run("a previous session that cannot be checked fails closed and issues nothing", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		oldRefresh, _ := h.session(account)
		before := h.tokens.Count()

		state, nonce := h.begin("keycloak", port.OIDCModeLogin, uuid.Nil, uuid.Nil)
		h.idToken(nonce, "sub-1", nil)
		h.tokens.GetByHashErr = errors.New("db down")
		res, err := h.callback("keycloak", state, oldRefresh)
		h.tokens.GetByHashErr = nil

		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Nil(t, res)
		assert.Equal(t, before, h.tokens.Count(), "no new session")
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCLogin))
	})

	t.Run("issuer drift refuses the identity and issues nothing", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		drifted := domain.NewAuthIdentity(account.ID, "keycloak", "https://old-issuer.example.test", "sub-1", nil)
		require.NoError(t, h.identities.Create(ctx, drifted))

		res, err := h.login("keycloak", "sub-1", nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Nil(t, res)
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCLogin))
		assert.Equal(t, 0, h.tokens.Count(), "no refresh token was issued")
	})

	t.Run("an account pending deletion cannot log in", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		now := time.Now()
		account.DeletionRequestedAt = &now

		_, err := h.login("keycloak", "sub-1", nil)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 0, h.tokens.Count())
	})
}

func TestOIDCService_Signup(t *testing.T) {
	ctx := context.Background()
	verified := map[string]any{"email": "New.User@Example.test", "email_verified": true, "preferred_username": "Newbie"}

	t.Run("creates an SSO-only account with a derived username and logs in", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		res, err := h.login("keycloak", "sub-new", verified)
		require.NoError(t, err)
		require.NotNil(t, res.Login)

		account, err := h.accounts.GetByUsername(ctx, "newbie")
		require.NoError(t, err)
		require.NotNil(t, account)
		assert.Nil(t, account.PasswordHash, "SSO-only")
		require.NotNil(t, account.Email)
		assert.Equal(t, "new.user@example.test", *account.Email)

		identity, err := h.identities.GetByProviderSubject(ctx, "keycloak", "sub-new")
		require.NoError(t, err)
		require.NotNil(t, identity)
		assert.Equal(t, account.ID, identity.AccountID)
		assert.Equal(t, h.idp.Issuer(), identity.Issuer)

		events := h.eventsOf(account.ID, domain.LoginEventOIDCSignup)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak"}, events[0].Metadata)
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCLogin))
	})

	t.Run("signup disabled", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		_, err := h.login("closed", "sub-new", verified)
		assert.ErrorIs(t, err, ErrOIDCSignupDisabled)
		assert.Equal(t, 1, h.accountCount())
	})

	t.Run("signup disabled globally wins over the provider's ALLOW_SIGNUP", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		h.svc.WithSignupClosed()

		_, err := h.login("keycloak", "sub-new", verified)

		assert.ErrorIs(t, err, ErrOIDCSignupDisabled)
		assert.Equal(t, 1, h.accountCount())
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("an empty instance is refused: the first account is the owner's", func(t *testing.T) {
		h := newOIDCHarness(t, nil)

		_, err := h.login("keycloak", "sub-new", verified)

		assert.ErrorIs(t, err, ErrOIDCSignupDisabled)
		assert.Equal(t, 0, h.accountCount(), "no account, so no admin")
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("a failing instance check fails closed", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		h.accounts.HasAccountOnPlansErr = errors.New("db down")

		_, err := h.login("keycloak", "sub-new", verified)

		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 1, h.accountCount())
	})

	t.Run("unverified or missing email", func(t *testing.T) {
		for name, extra := range map[string]map[string]any{
			"unverified": {"email": "new@example.test", "email_verified": false},
			"missing":    {"preferred_username": "newbie"},
			"malformed":  {"email": "not-an-email", "email_verified": true},
		} {
			t.Run(name, func(t *testing.T) {
				h := newOIDCHarness(t, nil)
				h.seed()
				_, err := h.login("keycloak", "sub-new", extra)
				assert.ErrorIs(t, err, ErrOIDCEmailRequired)
				assert.Equal(t, 1, h.accountCount())
			})
		}
	})

	t.Run("an email used by an account is refused and nothing changes", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		existing := h.account("victim", "new.user@example.test", true)

		_, err := h.login("keycloak", "sub-new", verified)
		assert.ErrorIs(t, err, ErrOIDCRegistrationConflict)
		assert.Equal(t, 1, h.accountCount(), "no account created")
		assert.Equal(t, 0, h.identityCount(existing.ID), "no identity attached to the existing account")
		assert.Equal(t, 0, h.tokens.Count())
	})

	t.Run("a taken username gets a numbered variant", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.account("newbie", "someone@example.test", true)
		_, err := h.login("keycloak", "sub-new", verified)
		require.NoError(t, err)
		account, err := h.accounts.GetByUsername(ctx, "newbie-2")
		require.NoError(t, err)
		assert.NotNil(t, account)
	})

	t.Run("lookup failure fails closed", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		h.seed()
		h.accounts.EmailExistsErr = errors.New("db down")
		_, err := h.login("keycloak", "sub-new", verified)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 1, h.accountCount())
	})
}

// racyIdentities hides an identity from the first lookup, as if a concurrent
// callback created it between the lookup and the insert.
type racyIdentities struct {
	*mock.MockAuthIdentityRepository
	blindFirstLookup bool
	usernameRaces    int // CreateAccountWithIdentity fails this many times with ErrUsernameTaken
	creates          int
}

func (r *racyIdentities) GetByProviderSubject(ctx context.Context, provider, subject string) (*domain.AuthIdentity, error) {
	if r.blindFirstLookup {
		r.blindFirstLookup = false
		return nil, nil
	}
	return r.MockAuthIdentityRepository.GetByProviderSubject(ctx, provider, subject)
}

func (r *racyIdentities) CreateAccountWithIdentity(ctx context.Context, account *domain.Account, identity *domain.AuthIdentity) error {
	r.creates++
	if r.usernameRaces > 0 {
		r.usernameRaces--
		return port.ErrUsernameTaken
	}
	return r.MockAuthIdentityRepository.CreateAccountWithIdentity(ctx, account, identity)
}

func TestOIDCService_Signup_Races(t *testing.T) {
	verified := map[string]any{"email": "new@example.test", "email_verified": true, "preferred_username": "newbie"}

	t.Run("concurrent signup of the same identity logs the winner's account in", func(t *testing.T) {
		var racy *racyIdentities
		h := newOIDCHarness(t, func(m *mock.MockAuthIdentityRepository) port.AuthIdentityRepository {
			racy = &racyIdentities{MockAuthIdentityRepository: m, blindFirstLookup: true}
			return racy
		})
		winner := h.account("winner", "winner@example.test", false)
		h.link(winner, "keycloak", "sub-new")

		res, err := h.login("keycloak", "sub-new", verified)
		require.NoError(t, err)
		require.NotNil(t, res.Login)

		claims, err := h.auth.jwtService.Validate(res.Login.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, winner.ID, claims.AccountID)
		assert.Equal(t, 1, h.accountCount(), "the loser created no account")
	})

	t.Run("a lost username race derives once more", func(t *testing.T) {
		var racy *racyIdentities
		h := newOIDCHarness(t, func(m *mock.MockAuthIdentityRepository) port.AuthIdentityRepository {
			racy = &racyIdentities{MockAuthIdentityRepository: m, usernameRaces: 1}
			return racy
		})
		h.seed()
		_, err := h.login("keycloak", "sub-new", verified)
		require.NoError(t, err)
		assert.Equal(t, 2, racy.creates)
	})

	t.Run("two lost username races give up", func(t *testing.T) {
		var racy *racyIdentities
		h := newOIDCHarness(t, func(m *mock.MockAuthIdentityRepository) port.AuthIdentityRepository {
			racy = &racyIdentities{MockAuthIdentityRepository: m, usernameRaces: 5}
			return racy
		})
		h.seed()
		_, err := h.login("keycloak", "sub-new", verified)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 2, racy.creates)
		assert.Equal(t, 1, h.accountCount())
	})
}

// TestOIDCService_Signup_SamePlanAsRegister checks that on a non-empty instance an
// SSO signup and a password registration land on the same plan. On an empty
// instance only the password registration creates the first account (the admin).
func TestOIDCService_Signup_SamePlanAsRegister(t *testing.T) {
	ctx := context.Background()
	verified := map[string]any{"email": "new@example.test", "email_verified": true, "preferred_username": "newbie"}

	setups := map[string]func(h *oidcHarness){
		"empty instance":     func(h *oidcHarness) {},
		"non-empty instance": func(h *oidcHarness) { h.account("existing", "existing@example.test", true) },
	}
	wantPlan := map[string]domain.PlanTier{
		"empty instance":     domain.PlanAdmin,
		"non-empty instance": domain.PlanFree,
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			sso := newOIDCHarness(t, nil)
			setup(sso)
			_, err := sso.login("keycloak", "sub-new", verified)
			if name == "empty instance" {
				// The password registration bootstraps the admin; SSO never does.
				assert.ErrorIs(t, err, ErrOIDCSignupDisabled)
				assert.Equal(t, 0, sso.accountCount())
				pw := newOIDCHarness(t, nil)
				reg, err := pw.auth.Register(ctx, "newbie", "new@example.test", testPassword, domain.ClientInfo{})
				require.NoError(t, err)
				pwAccount, err := pw.accounts.GetByID(ctx, reg.AccountID)
				require.NoError(t, err)
				assert.Equal(t, wantPlan[name], pwAccount.Plan, "register keeps its bootstrap behaviour")
				return
			}
			require.NoError(t, err)
			ssoAccount, err := sso.accounts.GetByUsername(ctx, "newbie")
			require.NoError(t, err)
			require.NotNil(t, ssoAccount)

			pw := newOIDCHarness(t, nil)
			setup(pw)
			reg, err := pw.auth.Register(ctx, "newbie", "new@example.test", testPassword, domain.ClientInfo{})
			require.NoError(t, err)
			pwAccount, err := pw.accounts.GetByID(ctx, reg.AccountID)
			require.NoError(t, err)
			require.NotNil(t, pwAccount)

			assert.Equal(t, pwAccount.Plan, ssoAccount.Plan, "SSO signup and register share the plan rule")
			assert.Equal(t, wantPlan[name], ssoAccount.Plan)

			claims, err := sso.auth.jwtService.Validate(mustLoginToken(t, sso, "sub-new"))
			require.NoError(t, err)
			assert.Equal(t, ssoAccount.Plan, claims.Plan, "the token carries the stored plan")
		})
	}
}

func mustLoginToken(t *testing.T, h *oidcHarness, subject string) string {
	t.Helper()
	res, err := h.login("keycloak", subject, nil)
	require.NoError(t, err)
	return res.Login.AccessToken
}

// --- Link ---

func TestOIDCService_Link(t *testing.T) {
	ctx := context.Background()

	// linkFlow starts a link flow for the account's session and queues the IdP token.
	linkFlow := func(h *oidcHarness, account *domain.Account, sid uuid.UUID, subject string, extra map[string]any) string {
		state, nonce := h.begin("keycloak", port.OIDCModeLink, account.ID, sid)
		h.idToken(nonce, subject, extra)
		return state
	}

	t.Run("links the identity to the account of the session", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", map[string]any{"email": "idp@example.test", "email_verified": true})

		res, err := h.callback("keycloak", state, refresh)
		require.NoError(t, err)
		assert.Equal(t, port.OIDCModeLink, res.Mode)
		assert.Nil(t, res.Login, "a link never issues a session")

		identity, err := h.identities.GetByProviderSubject(ctx, "keycloak", "sub-1")
		require.NoError(t, err)
		require.NotNil(t, identity)
		assert.Equal(t, account.ID, identity.AccountID)
		assert.Equal(t, h.idp.Issuer(), identity.Issuer)
		require.NotNil(t, identity.Email)
		assert.Equal(t, "idp@example.test", *identity.Email)
		events := h.eventsOf(account.ID, domain.LoginEventOIDCLink)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak"}, events[0].Metadata)
	})

	t.Run("the linked email is normalized like signup, and dropped when malformed", func(t *testing.T) {
		for name, tc := range map[string]struct {
			claim string
			want  *string
		}{
			"mixed case":   {"Idp.User@Example.TEST", ptr("idp.user@example.test")},
			"padded":       {"  idp@example.test ", ptr("idp@example.test")},
			"not an email": {"not-an-email", nil},
		} {
			t.Run(name, func(t *testing.T) {
				h := newOIDCHarness(t, nil)
				account := h.account("alice", "alice@example.test", true)
				refresh, sid := h.session(account)
				state := linkFlow(h, account, sid, "sub-1", map[string]any{"email": tc.claim, "email_verified": true})

				_, err := h.callback("keycloak", state, refresh)
				require.NoError(t, err)
				identity, err := h.identities.GetByProviderSubject(ctx, "keycloak", "sub-1")
				require.NoError(t, err)
				require.NotNil(t, identity)
				assert.Equal(t, tc.want, identity.Email)
			})
		}
	})

	t.Run("an identity without a verified email is linked without email", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", map[string]any{"email": "idp@example.test", "email_verified": false})

		_, err := h.callback("keycloak", state, refresh)
		require.NoError(t, err)
		identity, err := h.identities.GetByProviderSubject(ctx, "keycloak", "sub-1")
		require.NoError(t, err)
		require.NotNil(t, identity)
		assert.Nil(t, identity.Email)
	})

	t.Run("session binding", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		alice := h.account("alice", "alice@example.test", true)
		bob := h.account("bob", "bob@example.test", true)
		_, aliceSID := h.session(alice)
		bobRefresh, _ := h.session(bob)
		aliceOtherRefresh, _ := h.session(alice) // another live session of the same account

		cases := map[string]string{
			"no refresh cookie":                "",
			"unknown refresh token":            "not-a-token",
			"another account's session":        bobRefresh,
			"another session of the same user": aliceOtherRefresh,
		}
		for name, refresh := range cases {
			t.Run(name, func(t *testing.T) {
				state := linkFlow(h, alice, aliceSID, "sub-1", nil)
				_, err := h.callback("keycloak", state, refresh)
				assert.ErrorIs(t, err, ErrOIDCFailed)
				var flowErr *OIDCFlowError
				require.ErrorAs(t, err, &flowErr, "a failure once the flow is taken carries its mode")
				assert.Equal(t, port.OIDCModeLink, flowErr.Mode)
				assert.Equal(t, 0, h.identityCount(alice.ID))
				assert.Equal(t, 0, h.identityCount(bob.ID))
			})
		}
	})

	t.Run("a revoked session cannot complete a link", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", nil)
		require.NoError(t, h.sessions.RevokeByFamily(ctx, sid))

		_, err := h.callback("keycloak", state, refresh)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 0, h.identityCount(account.ID))
	})

	t.Run("a spent refresh token cannot complete a link", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", nil)
		rt, err := h.tokens.GetByHash(ctx, HashSHA256(refresh))
		require.NoError(t, err)
		rotatedAt := time.Now()
		require.True(t, h.tokens.Mutate(rt.ID, func(t *domain.RefreshToken) { t.RotatedAt = &rotatedAt }))

		_, err = h.callback("keycloak", state, refresh)
		assert.ErrorIs(t, err, ErrOIDCFailed)
		assert.Equal(t, 0, h.identityCount(account.ID))
	})

	t.Run("already linked to this account is a silent no-op", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", nil)

		_, err := h.callback("keycloak", state, refresh)
		require.NoError(t, err)
		assert.Equal(t, 1, h.identityCount(account.ID))
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCLink))
	})

	t.Run("the no-op needs the configured issuer", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		require.NoError(t, h.identities.Create(ctx,
			domain.NewAuthIdentity(account.ID, "keycloak", "https://old-issuer.example.test", "sub-1", nil)))
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-1", nil)

		_, err := h.callback("keycloak", state, refresh)
		assert.ErrorIs(t, err, ErrOIDCFailed)
	})

	t.Run("identity of another account", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		alice := h.account("alice", "alice@example.test", true)
		bob := h.account("bob", "bob@example.test", true)
		h.link(bob, "keycloak", "sub-1")
		refresh, sid := h.session(alice)
		state := linkFlow(h, alice, sid, "sub-1", nil)

		_, err := h.callback("keycloak", state, refresh)
		assert.ErrorIs(t, err, ErrOIDCAlreadyLinked)
		assert.Equal(t, 0, h.identityCount(alice.ID))
	})

	t.Run("provider already linked with another subject", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-old")
		refresh, sid := h.session(account)
		state := linkFlow(h, account, sid, "sub-new", nil)

		_, err := h.callback("keycloak", state, refresh)
		assert.ErrorIs(t, err, ErrOIDCProviderLinked)
		assert.Equal(t, 1, h.identityCount(account.ID))
	})
}

// --- Step-up ---

func TestOIDCService_StepUp(t *testing.T) {
	now := time.Now()

	// stepUp links sub-1 to an SSO-only account, then runs a step-up flow.
	type setup struct {
		h       *oidcHarness
		account *domain.Account
		refresh string
		sid     uuid.UUID
	}
	newSetup := func(t *testing.T) *setup {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		h.link(account, "keycloak", "sub-1")
		refresh, sid := h.session(account)
		return &setup{h: h, account: account, refresh: refresh, sid: sid}
	}
	run := func(s *setup, refresh, subject string, extra map[string]any) error {
		state, nonce := s.h.begin("keycloak", port.OIDCModeStepUp, s.account.ID, s.sid)
		s.h.idToken(nonce, subject, extra)
		_, err := s.h.callback("keycloak", state, refresh)
		return err
	}
	marked := func(s *setup) bool {
		ok, err := s.h.flows.HasStepUp(context.Background(), s.sid)
		require.NoError(t, err)
		return ok
	}

	t.Run("a fresh login at a linked provider sets the mark", func(t *testing.T) {
		s := newSetup(t)
		err := run(s, s.refresh, "sub-1", map[string]any{"auth_time": now.Unix()})
		require.NoError(t, err)
		assert.True(t, marked(s))
	})

	t.Run("a stale or missing auth_time is refused", func(t *testing.T) {
		for name, extra := range map[string]map[string]any{
			"stale":   {"auth_time": now.Add(-10 * time.Minute).Unix()},
			"missing": nil,
			"future":  {"auth_time": now.Add(time.Hour).Unix()},
		} {
			t.Run(name, func(t *testing.T) {
				s := newSetup(t)
				err := run(s, s.refresh, "sub-1", extra)
				assert.ErrorIs(t, err, ErrOIDCStepUpFailed)
				assert.False(t, marked(s))
			})
		}
	})

	t.Run("an identity that is not the account's is refused", func(t *testing.T) {
		s := newSetup(t)
		err := run(s, s.refresh, "sub-unknown", map[string]any{"auth_time": now.Unix()})
		assert.ErrorIs(t, err, ErrOIDCStepUpFailed)
		assert.False(t, marked(s))

		other := s.h.account("bob", "bob@example.test", false)
		s.h.link(other, "keycloak", "sub-bob")
		err = run(s, s.refresh, "sub-bob", map[string]any{"auth_time": now.Unix()})
		assert.ErrorIs(t, err, ErrOIDCStepUpFailed, "bob's identity cannot confirm alice's action")
		assert.False(t, marked(s))
	})

	t.Run("issuer drift is refused", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		require.NoError(t, h.identities.Create(context.Background(),
			domain.NewAuthIdentity(account.ID, "keycloak", "https://old-issuer.example.test", "sub-1", nil)))
		refresh, sid := h.session(account)
		s := &setup{h: h, account: account, refresh: refresh, sid: sid}

		err := run(s, s.refresh, "sub-1", map[string]any{"auth_time": now.Unix()})
		assert.ErrorIs(t, err, ErrOIDCStepUpFailed)
		assert.False(t, marked(s))
	})

	t.Run("the flow must complete in the session that started it", func(t *testing.T) {
		s := newSetup(t)
		otherRefresh, _ := s.h.session(s.account)
		bob := s.h.account("bob", "bob@example.test", false)
		bobRefresh, _ := s.h.session(bob)

		for name, refresh := range map[string]string{"no cookie": "", "another session": otherRefresh, "another account": bobRefresh} {
			err := run(s, refresh, "sub-1", map[string]any{"auth_time": now.Unix()})
			assert.ErrorIs(t, err, ErrOIDCFailed, name)
			assert.False(t, marked(s), name)
		}
	})

	t.Run("the return page travels with the flow to the result and to the failure", func(t *testing.T) {
		for _, tc := range []struct{ ret, want port.OIDCReturn }{
			{port.OIDCReturnDanger, port.OIDCReturnDanger},
			{port.OIDCReturnSecurity, port.OIDCReturnSecurity},
			{"", port.OIDCReturnSecurity},
		} {
			for _, stale := range []bool{false, true} {
				s := newSetup(t)
				state, authURL, err := s.h.svc.StartStepUp(context.Background(), s.account.ID, s.sid, "keycloak", tc.ret)
				require.NoError(t, err)
				u, err := url.Parse(authURL)
				require.NoError(t, err)
				authTime := now
				if stale {
					authTime = now.Add(-time.Hour)
				}
				s.h.idToken(u.Query().Get("nonce"), "sub-1", map[string]any{"auth_time": authTime.Unix()})

				res, err := s.h.callback("keycloak", state, s.refresh)
				if stale {
					var flowErr *OIDCFlowError
					require.ErrorAs(t, err, &flowErr)
					assert.Equal(t, tc.want, flowErr.Return, "failure, return %q", tc.ret)
					continue
				}
				require.NoError(t, err)
				assert.Equal(t, tc.want, res.Return, "success, return %q", tc.ret)
			}
		}
	})

	t.Run("a mark that cannot be stored is not a success", func(t *testing.T) {
		s := newSetup(t)
		s.h.flows.MarkStepUpErr = errors.New("redis down")
		err := run(s, s.refresh, "sub-1", map[string]any{"auth_time": now.Unix()})
		assert.Error(t, err)
		assert.False(t, marked(s))
	})
}

// --- RequireConfirmation ---

func TestOIDCService_RequireConfirmation(t *testing.T) {
	ctx := context.Background()

	t.Run("password account", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)

		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, uuid.New(), "wrong"), ErrInvalidCredentials)
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, uuid.New(), ""), ErrInvalidCredentials)
		assert.NoError(t, h.svc.RequireConfirmation(ctx, account.ID, uuid.New(), testPassword))
	})

	t.Run("a step-up mark does not replace the password of a password account", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		sid := uuid.New()
		require.NoError(t, h.flows.MarkStepUp(ctx, sid, time.Minute))
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, sid, ""), ErrInvalidCredentials)
	})

	t.Run("SSO-only account needs the mark of its session", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		sid := uuid.New()

		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, sid, ""), ErrStepUpRequired)
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, uuid.Nil, ""), ErrStepUpRequired, "no sid, no mark")
		// confirm_username style proof is never enough: a password argument is ignored.
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, sid, "alice"), ErrStepUpRequired)

		require.NoError(t, h.flows.MarkStepUp(ctx, sid, time.Minute))
		assert.NoError(t, h.svc.RequireConfirmation(ctx, account.ID, sid, ""))
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, uuid.New(), ""), ErrStepUpRequired, "another session has no mark")

		h.flows.ExpireStepUp(sid)
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, account.ID, sid, ""), ErrStepUpRequired)
	})

	t.Run("a store failure is a refusal", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		sid := uuid.New()
		require.NoError(t, h.flows.MarkStepUp(ctx, sid, time.Minute))
		h.flows.HasStepUpErr = errors.New("redis down")

		err := h.svc.RequireConfirmation(ctx, account.ID, sid, "")
		require.Error(t, err)
	})

	t.Run("unknown account", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		assert.ErrorIs(t, h.svc.RequireConfirmation(ctx, uuid.New(), uuid.New(), "x"), ErrAccountNotFound)
	})
}

// --- Unlink ---

func TestOIDCService_Unlink(t *testing.T) {
	ctx := context.Background()

	t.Run("password account unlinks and records the event", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		h.link(account, "keycloak", "sub-1")

		require.NoError(t, h.svc.Unlink(ctx, account.ID, "keycloak", domain.ClientInfo{}))
		assert.Equal(t, 0, h.identityCount(account.ID))
		events := h.eventsOf(account.ID, domain.LoginEventOIDCUnlink)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]string{"provider": "keycloak"}, events[0].Metadata)
	})

	t.Run("the last login method of an SSO-only account stays", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		h.link(account, "keycloak", "sub-1")

		err := h.svc.Unlink(ctx, account.ID, "keycloak", domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrLastLoginMethod)
		assert.Equal(t, 1, h.identityCount(account.ID))
		assert.Empty(t, h.eventsOf(account.ID, domain.LoginEventOIDCUnlink))
	})

	t.Run("an identity at a removed provider is not a login method", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		h.link(account, "keycloak", "sub-1")
		h.link(account, "removed", "sub-2")

		err := h.svc.Unlink(ctx, account.ID, "keycloak", domain.ClientInfo{})
		assert.ErrorIs(t, err, ErrLastLoginMethod)
	})

	t.Run("a second configured provider lets the first go", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		h.link(account, "keycloak", "sub-1")
		h.link(account, "other", "sub-2")
		require.NoError(t, h.svc.Unlink(ctx, account.ID, "keycloak", domain.ClientInfo{}))
	})

	t.Run("a provider that is no longer configured can be cleaned up", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", false)
		h.link(account, "keycloak", "sub-1")
		h.link(account, "removed", "sub-2")
		require.NoError(t, h.svc.Unlink(ctx, account.ID, "removed", domain.ClientInfo{}))
	})

	t.Run("nothing linked", func(t *testing.T) {
		h := newOIDCHarness(t, nil)
		account := h.account("alice", "alice@example.test", true)
		err := h.svc.Unlink(ctx, account.ID, "keycloak", domain.ClientInfo{})
		assert.ErrorIs(t, err, port.ErrIdentityNotFound)
	})
}

func ptr[T any](v T) *T { return &v }
