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

const (
	// oidcStateCookie binds an OIDC flow to the browser that started it.
	oidcStateCookie = "os_oidc_state"
	// oidcCLIStateCookie binds a CLI login flow, so starting one never overwrites
	// the state of a login the same browser has in progress.
	oidcCLIStateCookie = "os_oidc_cli_state"
	// oidcCLIConfirmCookie binds the pending confirmation of a CLI login to the
	// browser that ran the provider login.
	oidcCLIConfirmCookie = "os_oidc_cli_confirm"
	oidcCLIConfirmMaxAge = 300 // the pending approval TTL, 5 minutes
	oidcStatePath        = "/api/v1/auth/oidc"
	oidcStateMaxAge      = 600 // the flow TTL, 10 minutes
)

// setOIDCStateCookie sets the OIDC state cookie. It is always SameSite=Lax: the
// callback is a cross-site top-level GET, which Lax allows and Strict would not.
func setOIDCStateCookie(c *fiber.Ctx, state string, cfg config.CookieConfig) {
	setNamedOIDCStateCookie(c, oidcStateCookie, state, cfg, oidcStateMaxAge)
}

func setNamedOIDCStateCookie(c *fiber.Ctx, name, state string, cfg config.CookieConfig, maxAge int) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    state,
		Path:     oidcStatePath,
		Domain:   cfg.Domain,
		MaxAge:   maxAge,
		Secure:   cfg.Secure,
		HTTPOnly: true,
		SameSite: "lax",
	})
}

func clearOIDCStateCookie(c *fiber.Ctx, name string, cfg config.CookieConfig) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    "",
		Path:     oidcStatePath,
		Domain:   cfg.Domain,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		Secure:   cfg.Secure,
		HTTPOnly: true,
		SameSite: "lax",
	})
}
