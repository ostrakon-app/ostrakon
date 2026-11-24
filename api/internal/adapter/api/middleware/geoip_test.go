package middleware_test

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/geoip"
)

type fakeGeoResolver struct {
	info geoip.Info
	ip   string
}

func (f *fakeGeoResolver) Lookup(ip string) geoip.Info {
	f.ip = ip
	return f.info
}

func TestGeoIP_InjectsResolvedInfo(t *testing.T) {
	lat, lon := 48.1173, -1.6778
	resolver := &fakeGeoResolver{info: geoip.Info{
		CountryCode: "FR",
		City:        "Rennes",
		Latitude:    &lat,
		Longitude:   &lon,
	}}

	app := fiber.New()
	app.Use(middleware.GeoIP(resolver))
	app.Get("/", func(c *fiber.Ctx) error {
		info, ok := middleware.GetGeoIPInfo(c)
		if !ok {
			return c.SendStatus(fiber.StatusNoContent)
		}
		return c.JSON(fiber.Map{
			"country": info.CountryCode,
			"city":    info.City,
			"lat":     info.Latitude,
			"lon":     info.Longitude,
		})
	})

	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	resp, err := app.Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.NotEmpty(t, resolver.ip)
}

func TestGeoIP_NoInfoLeavesLocalsUnset(t *testing.T) {
	// A resolver that finds nothing (unknown IP) must not set locals.
	resolver := &fakeGeoResolver{info: geoip.Info{}}

	app := fiber.New()
	app.Use(middleware.GeoIP(resolver))
	app.Get("/", func(c *fiber.Ctx) error {
		if _, ok := middleware.GetGeoIPInfo(c); ok {
			return c.SendStatus(fiber.StatusInternalServerError)
		}
		return c.SendStatus(fiber.StatusNoContent)
	})

	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	resp, err := app.Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusNoContent, resp.StatusCode)
}

func TestGeoIP_NilResolverPassesThrough(t *testing.T) {
	app := fiber.New()
	app.Use(middleware.GeoIP(nil))
	app.Get("/", func(c *fiber.Ctx) error {
		if _, ok := middleware.GetGeoIPInfo(c); ok {
			return c.SendStatus(fiber.StatusInternalServerError)
		}
		return c.SendStatus(fiber.StatusNoContent)
	})

	req, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	resp, err := app.Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, fiber.StatusNoContent, resp.StatusCode)
}
