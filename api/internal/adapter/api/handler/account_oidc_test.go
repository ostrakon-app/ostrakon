package handler_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// ssoFixture is an auth handler wired with the OIDC service (step-up check) on
// mocks, with one SSO-only account and one session id.
type ssoFixture struct {
	handler  *handler.AuthHandler
	accounts *mock.MockAccountRepository
	tokens   *mock.MockRefreshTokenRepository
	flows    *mock.MockOIDCFlowStore
	account  *domain.Account
	refresh  *domain.RefreshToken
	session  uuid.UUID
}

func newSSOFixture(t *testing.T, withOIDC bool) *ssoFixture {
	t.Helper()
	cfg := testAuthConfig()
	accounts := mock.NewMockAccountRepository()
	tokens := mock.NewMockRefreshTokenRepository()
	authService := service.NewAuthService(accounts, tokens, service.NewJWTService(cfg), cfg)
	flows := mock.NewMockOIDCFlowStore()

	h := handler.NewAuthHandler(authService)
	if withOIDC {
		h = h.WithOIDC(service.NewOIDCService(nil, flows, accounts, mock.NewMockAuthIdentityRepository(accounts), tokens, authService, nil))
	}

	account := factory.NewAccountBuilder().
		WithUsername("sso-alice").
		WithEmail("sso@example.com").
		WithoutPassword().
		Build()
	require.NoError(t, accounts.Create(context.Background(), account))
	refresh := factory.ValidRefreshToken(account.ID)
	require.NoError(t, tokens.Create(context.Background(), refresh))

	return &ssoFixture{handler: h, accounts: accounts, tokens: tokens, flows: flows, account: account, refresh: refresh, session: uuid.New()}
}

// app registers the route and authenticates as the SSO account on f.session.
func (f *ssoFixture) app(method, path string, h fiber.Handler) *testutil.TestApp {
	ta := testutil.NewTestApp()
	ta.SetAuthContext(&domain.AuthContext{
		AccountID: f.account.ID,
		Plan:      domain.PlanFree,
		AuthType:  domain.AuthTypeJWT,
		SessionID: f.session,
	})
	ta.RegisterProtectedRoute(method, path, h)
	return ta
}

func TestAuthHandler_SSOOnly_DeleteAccount(t *testing.T) {
	del := func(t *testing.T, f *ssoFixture, body dto.DeleteAccountRequest) (int, string) {
		t.Helper()
		resp := f.app(http.MethodDelete, "/auth/account", f.handler.DeleteAccount).
			PerformRequestNoError(testutil.NewRequest(http.MethodDelete, "/auth/account", testutil.JSONBody(t, body)))
		defer resp.Body.Close()
		return resp.StatusCode, errorCode(t, resp)
	}

	t.Run("confirm_username alone is refused with 403 stepup_required", func(t *testing.T) {
		f := newSSOFixture(t, true)

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "stepup_required", code)
		assert.Empty(t, f.accounts.DeletionRequestedIDs)
	})

	t.Run("an account with an empty password hash is asked for a step-up, not a password", func(t *testing.T) {
		f := newSSOFixture(t, true)
		f.account.PasswordHash = new(string) // the mock stores the pointer

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "stepup_required", code)
		assert.Empty(t, f.accounts.DeletionRequestedIDs)
	})

	t.Run("without OIDC configured it is refused the same way", func(t *testing.T) {
		f := newSSOFixture(t, false)

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "stepup_required", code)
		assert.Empty(t, f.accounts.DeletionRequestedIDs)
	})

	t.Run("a step-up mark on another session does not count", func(t *testing.T) {
		f := newSSOFixture(t, true)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), uuid.New(), 0))

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "stepup_required", code)
	})

	t.Run("a step-up mark with the right username deletes", func(t *testing.T) {
		f := newSSOFixture(t, true)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), f.session, 0))

		status, _ := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusAccepted, status)
		assert.Equal(t, []uuid.UUID{f.account.ID}, f.accounts.DeletionRequestedIDs)
	})

	t.Run("a step-up mark with the wrong username is a 400", func(t *testing.T) {
		f := newSSOFixture(t, true)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), f.session, 0))

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "someone-else"})

		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_request", code)
		assert.Empty(t, f.accounts.DeletionRequestedIDs)
	})

	t.Run("a Redis failure fails closed with 503", func(t *testing.T) {
		f := newSSOFixture(t, true)
		f.flows.HasStepUpErr = errors.New("redis down")

		status, code := del(t, f, dto.DeleteAccountRequest{ConfirmUsername: "sso-alice"})

		assert.Equal(t, http.StatusServiceUnavailable, status)
		assert.Equal(t, "service_unavailable", code)
		assert.Empty(t, f.accounts.DeletionRequestedIDs)
	})
}

func TestAuthHandler_SSOOnly_SetFirstPassword(t *testing.T) {
	const newPassword = "a-brand-new-password-123"
	post := func(t *testing.T, f *ssoFixture) (int, string) {
		t.Helper()
		resp := f.app(http.MethodPost, "/auth/password", f.handler.ChangePassword).
			PerformRequestNoError(testutil.NewPostRequest(t, "/auth/password", dto.ChangePasswordRequest{NewPassword: newPassword}))
		defer resp.Body.Close()
		return resp.StatusCode, errorCode(t, resp)
	}

	t.Run("without a step-up mark it is 403 stepup_required and sets nothing", func(t *testing.T) {
		f := newSSOFixture(t, true)

		status, code := post(t, f)

		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "stepup_required", code)
		stored, err := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.Nil(t, stored.PasswordHash)
	})

	t.Run("with a step-up mark it sets the password and revokes the sessions", func(t *testing.T) {
		f := newSSOFixture(t, true)
		require.NoError(t, f.flows.MarkStepUp(context.Background(), f.session, 0))

		status, _ := post(t, f)

		assert.Equal(t, http.StatusOK, status)
		stored, err := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.PasswordHash)
		ok, err := service.VerifyArgon2(newPassword, *stored.PasswordHash, testAuthConfig())
		require.NoError(t, err)
		assert.True(t, ok)
		left, err := f.tokens.GetByHash(context.Background(), f.refresh.TokenHash)
		require.NoError(t, err)
		assert.Nil(t, left, "all refresh tokens are revoked")
	})

	t.Run("a Redis failure fails closed with 503", func(t *testing.T) {
		f := newSSOFixture(t, true)
		f.flows.HasStepUpErr = errors.New("redis down")

		status, code := post(t, f)

		assert.Equal(t, http.StatusServiceUnavailable, status)
		assert.Equal(t, "service_unavailable", code)
		stored, err := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.Nil(t, stored.PasswordHash)
	})

	t.Run("a password set between the check and the write is never overwritten", func(t *testing.T) {
		f := newSSOFixture(t, true)
		hash, err := service.HashArgon2("existing-password-123", testAuthConfig())
		require.NoError(t, err)
		authService := service.NewAuthService(f.accounts, f.tokens, service.NewJWTService(testAuthConfig()), testAuthConfig())
		require.NoError(t, f.accounts.UpdatePasswordHash(context.Background(), f.account.ID, hash))

		err = authService.SetFirstPassword(context.Background(), f.account.ID, newPassword, domain.ClientInfo{})

		assert.ErrorIs(t, err, service.ErrPasswordAlreadySet)
		stored, getErr := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, getErr)
		assert.Equal(t, hash, *stored.PasswordHash)
	})
}

func TestAuthHandler_UpdateMe_Username(t *testing.T) {
	patch := func(t *testing.T, f *ssoFixture, body string) (int, string) {
		t.Helper()
		resp := f.app(http.MethodPatch, "/auth/me", f.handler.UpdateMe).
			PerformRequestNoError(testutil.NewRequest(http.MethodPatch, "/auth/me", strings.NewReader(body)))
		defer resp.Body.Close()
		return resp.StatusCode, errorCode(t, resp)
	}
	usernameOf := func(t *testing.T, f *ssoFixture) string {
		t.Helper()
		stored, err := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		return *stored.Username
	}

	t.Run("renames and normalizes", func(t *testing.T) {
		f := newSSOFixture(t, false)
		status, _ := patch(t, f, `{"username":"  Alice.Smith "}`)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, "alice.smith", usernameOf(t, f))
	})

	t.Run("display_name only still works and leaves the username", func(t *testing.T) {
		f := newSSOFixture(t, false)
		status, _ := patch(t, f, `{"display_name":"Alice"}`)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, "sso-alice", usernameOf(t, f))
	})

	t.Run("a taken username leaves the display name unchanged when both are sent", func(t *testing.T) {
		f := newSSOFixture(t, false)
		other := factory.NewAccountBuilder().WithUsername("bobby").WithEmail("bob@example.com").Build()
		require.NoError(t, f.accounts.Create(context.Background(), other))

		status, code := patch(t, f, `{"display_name":"Alice","username":"bobby"}`)

		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, "username_taken", code)
		stored, err := f.accounts.GetByID(context.Background(), f.account.ID)
		require.NoError(t, err)
		assert.Nil(t, stored.DisplayName)
		assert.Equal(t, "sso-alice", *stored.Username)
	})

	t.Run("both fields are applied and returned together", func(t *testing.T) {
		f := newSSOFixture(t, false)
		resp := f.app(http.MethodPatch, "/auth/me", f.handler.UpdateMe).
			PerformRequestNoError(testutil.NewRequest(http.MethodPatch, "/auth/me", strings.NewReader(`{"display_name":"Alice","username":"alice-2"}`)))
		defer resp.Body.Close()
		var body struct {
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
		}
		testutil.ParseJSONResponse(t, resp, &body)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "alice-2", body.Username)
		assert.Equal(t, "Alice", body.DisplayName)
	})

	t.Run("neither field is a 400", func(t *testing.T) {
		f := newSSOFixture(t, false)
		status, code := patch(t, f, `{}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_request", code)
	})

	t.Run("invalid username is a 400 and changes nothing", func(t *testing.T) {
		f := newSSOFixture(t, false)
		status, code := patch(t, f, `{"username":"a!"}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_username", code)
		assert.Equal(t, "sso-alice", usernameOf(t, f))
	})

	t.Run("a reserved username is a 400 and changes nothing", func(t *testing.T) {
		f := newSSOFixture(t, false)
		status, code := patch(t, f, `{"username":"Admin"}`)
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "username_reserved", code)
		assert.Equal(t, "sso-alice", usernameOf(t, f))
	})

	t.Run("a taken username (other case) is a 409", func(t *testing.T) {
		f := newSSOFixture(t, false)
		other := factory.NewAccountBuilder().WithUsername("bobby").WithEmail("bob@example.com").Build()
		require.NoError(t, f.accounts.Create(context.Background(), other))
		status, code := patch(t, f, `{"username":"BOBBY"}`)
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, "username_taken", code)
		assert.Equal(t, "sso-alice", usernameOf(t, f))
	})

	t.Run("the sixth rename within an hour is a 429", func(t *testing.T) {
		f := newSSOFixture(t, false)
		for i := 0; i < 5; i++ {
			status, code := patch(t, f, `{"username":"name-`+string(rune('a'+i))+`-x"}`)
			require.Equal(t, http.StatusOK, status, code)
		}
		status, code := patch(t, f, `{"username":"name-f-x"}`)
		assert.Equal(t, http.StatusTooManyRequests, status)
		assert.Equal(t, "rate_limited", code)
		assert.Equal(t, "name-e-x", usernameOf(t, f))
	})

	t.Run("an invalid username does not use up a rename", func(t *testing.T) {
		f := newSSOFixture(t, false)
		for i := 0; i < 10; i++ {
			status, _ := patch(t, f, `{"username":"!"}`)
			require.Equal(t, http.StatusBadRequest, status)
		}
		status, _ := patch(t, f, `{"username":"fine-name"}`)
		assert.Equal(t, http.StatusOK, status)
	})
}

// errorCode returns the "error" field of a JSON error body, "" for a success.
func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body testutil.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &body)
	return body.Error
}
