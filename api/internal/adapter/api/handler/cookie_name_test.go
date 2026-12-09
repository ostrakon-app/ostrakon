package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cookieNames(headers []string) []string {
	names := make([]string, 0, len(headers))
	for _, h := range headers {
		names = append(names, strings.SplitN(h, "=", 2)[0])
	}
	return names
}

func newCookieNameApp(t *testing.T, name string) (*fiber.App, *dto.RegisterResponse) {
	t.Helper()
	authHandler := setupAuthHandler(mock.NewMockAccountRepository(), mock.NewMockRefreshTokenRepository()).
		WithCookieConfig(config.CookieConfig{Name: name, Path: "/api/v1/auth"}, 3600)
	app := fiber.New()
	app.Post("/auth/register", authHandler.Register)
	app.Post("/auth/login", authHandler.Login)
	app.Post("/auth/refresh", authHandler.Refresh)
	app.Post("/auth/logout", authHandler.Logout)

	resp, err := app.Test(testutil.NewPostRequest(t, "/auth/register", defaultRegisterRequest()))
	require.NoError(t, err)
	var registered dto.RegisterResponse
	testutil.ParseJSONResponse(t, resp, &registered)
	return app, &registered
}

func logoutRequest(t *testing.T, app *fiber.App, registered *dto.RegisterResponse) *http.Response {
	t.Helper()
	login, err := app.Test(testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{
		Identifier: registered.Username,
		Password:   testPassword,
	}))
	require.NoError(t, err)
	var loginResult dto.LoginResponse
	testutil.ParseJSONResponse(t, login, &loginResult)
	resp, err := app.Test(testutil.NewPostRequest(t, "/auth/logout", dto.LogoutRequest{RefreshToken: loginResult.RefreshToken}))
	require.NoError(t, err)
	testutil.AssertStatus(t, http.StatusOK, resp)
	return resp
}

func TestRefreshCookieName(t *testing.T) {
	t.Run("login and refresh emit os_refresh", func(t *testing.T) {
		app, registered := newCookieNameApp(t, "os_refresh")

		login, err := app.Test(testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{
			Identifier: registered.Username,
			Password:   testPassword,
		}))
		require.NoError(t, err)
		require.Equal(t, []string{"os_refresh"}, cookieNames(login.Header.Values("Set-Cookie")))
		var loginResult dto.LoginResponse
		testutil.ParseJSONResponse(t, login, &loginResult)

		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{})
		req.AddCookie(&http.Cookie{Name: "os_refresh", Value: loginResult.RefreshToken})
		refresh, err := app.Test(req)
		require.NoError(t, err)
		testutil.AssertStatus(t, http.StatusOK, refresh)
		assert.Equal(t, []string{"os_refresh"}, cookieNames(refresh.Header.Values("Set-Cookie")))
	})

	t.Run("a legacy cookie alone gives no session, refused with 400 and no 500", func(t *testing.T) {
		app, registered := newCookieNameApp(t, "os_refresh")
		login, err := app.Test(testutil.NewPostRequest(t, "/auth/login", dto.LoginRequest{
			Identifier: registered.Username,
			Password:   testPassword,
		}))
		require.NoError(t, err)
		var loginResult dto.LoginResponse
		testutil.ParseJSONResponse(t, login, &loginResult)

		req := testutil.NewPostRequest(t, "/auth/refresh", dto.RefreshRequest{})
		req.AddCookie(&http.Cookie{Name: "bc_refresh", Value: loginResult.RefreshToken})
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("logout expires os_refresh and the legacy cookie", func(t *testing.T) {
		app, registered := newCookieNameApp(t, "os_refresh")

		resp := logoutRequest(t, app, registered)
		defer resp.Body.Close()

		headers := resp.Header.Values("Set-Cookie")
		assert.ElementsMatch(t, []string{"os_refresh", "bc_refresh"}, cookieNames(headers))
		for _, h := range headers {
			assert.Contains(t, h, "expires=Thu, 01 Jan 1970")
		}
	})

	t.Run("a configured name is respected and the legacy clear is not doubled", func(t *testing.T) {
		app, registered := newCookieNameApp(t, "bc_refresh")

		resp := logoutRequest(t, app, registered)
		defer resp.Body.Close()
		assert.Equal(t, []string{"bc_refresh"}, cookieNames(resp.Header.Values("Set-Cookie")))

		app, registered = newCookieNameApp(t, "custom_session")
		resp2 := logoutRequest(t, app, registered)
		defer resp2.Body.Close()
		assert.ElementsMatch(t, []string{"custom_session", "bc_refresh"}, cookieNames(resp2.Header.Values("Set-Cookie")))
	})
}
