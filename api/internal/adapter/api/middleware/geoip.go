package middleware

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/geoip"
)

// GeoIPInfoKey is the Fiber locals key holding the resolved geoip.Info.
const GeoIPInfoKey = "geoip"

// GeoIPResolver resolves a client IP to geo information.
type GeoIPResolver interface {
	Lookup(ip string) geoip.Info
}

// GeoIP returns a middleware that enriches the request with geo information
// derived from the client IP. It is fail-open: a nil resolver or a failed
// lookup simply leaves the locals unset and the request proceeds.
func GeoIP(resolver GeoIPResolver) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if resolver != nil {
			if info := resolver.Lookup(GetClientIP(c)); info.Found() {
				c.Locals(GeoIPInfoKey, info)
			}
		}
		return c.Next()
	}
}

// GetGeoIPInfo returns the geo information attached to the request, if any.
func GetGeoIPInfo(c *fiber.Ctx) (geoip.Info, bool) {
	info, ok := c.Locals(GeoIPInfoKey).(geoip.Info)
	return info, ok
}
