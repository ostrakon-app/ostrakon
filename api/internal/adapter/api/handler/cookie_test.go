package handler_test

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setCookieHeaders(t *testing.T, h fiber.Handler) []string {
	t.Helper()
	app := fiber.New()
	app.Get("/", h)
	resp, err := app.Test(mustRequest(t))
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.Header.Values("Set-Cookie")
}

func mustRequest(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	return req
}

func TestRefreshCookieSecureFlag(t *testing.T) {
	cfg := config.CookieConfig{Name: "os_refresh", Path: "/api/v1/auth", SameSite: "lax"}

	set := func(secure bool) []string {
		cfg.Secure = secure
		return setCookieHeaders(t, func(c *fiber.Ctx) error {
			handler.SetRefreshCookie(c, "tok", 3600, cfg)
			return c.SendStatus(http.StatusNoContent)
		})
	}
	clear := func(secure bool) []string {
		cfg.Secure = secure
		return setCookieHeaders(t, func(c *fiber.Ctx) error {
			handler.ClearRefreshCookie(c, cfg)
			return c.SendStatus(http.StatusNoContent)
		})
	}

	require.Len(t, set(true), 1)
	assert.Contains(t, set(true)[0], "secure")
	assert.Contains(t, clear(true)[0], "secure")
	assert.NotContains(t, set(false)[0], "secure")
	assert.NotContains(t, clear(false)[0], "secure")
}
