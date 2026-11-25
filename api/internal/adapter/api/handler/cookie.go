package handler

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

// SetRefreshCookie sets an HttpOnly refresh token cookie
func SetRefreshCookie(c *fiber.Ctx, token string, maxAge int, cfg config.CookieConfig) {
	c.Cookie(&fiber.Cookie{
		Name:     cfg.Name,
		Value:    token,
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   maxAge,
		Secure:   cfg.Secure,
		HTTPOnly: true,
		SameSite: parseSameSite(cfg.SameSite),
	})
}

// legacyRefreshCookieName is the refresh cookie name used before the rename to os_refresh.
// Logout still expires it so a browser holding the old cookie does not keep it around.
// Remove after the release that renamed the cookie has aged out.
const legacyRefreshCookieName = "bc_refresh"

// ClearRefreshCookie clears the refresh token cookie, and the legacy-named one when the
// configured name is a different cookie.
func ClearRefreshCookie(c *fiber.Ctx, cfg config.CookieConfig) {
	clearCookie(c, cfg.Name, cfg)
	if cfg.Name != legacyRefreshCookieName {
		clearCookie(c, legacyRefreshCookieName, cfg)
	}
}

func clearCookie(c *fiber.Ctx, name string, cfg config.CookieConfig) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    "",
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		Secure:   cfg.Secure,
		HTTPOnly: true,
		SameSite: parseSameSite(cfg.SameSite),
	})
}

// parseSameSite converts string to fiber SameSite value
func parseSameSite(s string) string {
	switch s {
	case "strict":
		return "strict"
	case "none":
		return "none"
	default:
		return "lax"
	}
}
