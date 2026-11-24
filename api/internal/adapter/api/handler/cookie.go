package handler

import (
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

// ClearRefreshCookie clears the refresh token cookie
func ClearRefreshCookie(c *fiber.Ctx, cfg config.CookieConfig) {
	c.Cookie(&fiber.Cookie{
		Name:     cfg.Name,
		Value:    "",
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   -1,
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
