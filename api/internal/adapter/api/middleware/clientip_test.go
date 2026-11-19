package middleware_test

import (
	"net"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/adapter/geoip"
)

// do runs one request through app with the given TCP peer address and
// X-Forwarded-For header lines, and returns the response status and body.
func do(t *testing.T, app *fiber.App, remote string, xff ...string) (int, string) {
	t.Helper()
	var fctx fasthttp.RequestCtx
	fctx.Init(&fasthttp.Request{}, &net.TCPAddr{IP: net.ParseIP(remote), Port: 40000}, nil)
	fctx.Request.Header.SetMethod(fiber.MethodGet)
	fctx.Request.SetRequestURI("/")
	for _, v := range xff {
		fctx.Request.Header.Add("X-Forwarded-For", v)
	}
	app.Handler()(&fctx)
	return fctx.Response.StatusCode(), string(fctx.Response.Body())
}

func ipApp(header string, trusted ...string) *fiber.App {
	app := fiber.New()
	app.Use(middleware.ClientIP(header, trusted))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString(middleware.GetClientIP(c)) })
	return app
}

func TestClientIP(t *testing.T) {
	proxy := []string{"172.30.0.0/16", "::1"}
	cases := []struct {
		name   string
		header string
		remote string
		xff    []string
		want   string
	}{
		{"trusted proxy with XFF", "X-Forwarded-For", "172.30.4.5", []string{"203.0.113.7"}, "203.0.113.7"},
		{"untrusted peer with forged XFF", "X-Forwarded-For", "198.51.100.9", []string{"203.0.113.7"}, "198.51.100.9"},
		{"forged left entry, real IP on the right", "X-Forwarded-For", "172.30.4.5", []string{"1.2.3.4, 203.0.113.7"}, "203.0.113.7"},
		{"trusted hops on the right are skipped", "X-Forwarded-For", "172.30.4.5", []string{"1.2.3.4, 203.0.113.7, 172.30.9.9"}, "203.0.113.7"},
		{"repeated header lines are joined", "X-Forwarded-For", "172.30.4.5", []string{"1.2.3.4", "203.0.113.7"}, "203.0.113.7"},
		{"ipv6 client", "X-Forwarded-For", "172.30.4.5", []string{"2001:db8::1"}, "2001:db8::1"},
		{"ipv6 bracketed with port", "X-Forwarded-For", "172.30.4.5", []string{"[2001:db8::1]:5555"}, "2001:db8::1"},
		{"ipv4 with port", "X-Forwarded-For", "172.30.4.5", []string{"203.0.113.7:4321"}, "203.0.113.7"},
		{"ipv6 trusted proxy", "X-Forwarded-For", "::1", []string{"203.0.113.7"}, "203.0.113.7"},
		{"malformed rightmost entry falls back to peer", "X-Forwarded-For", "172.30.4.5", []string{"1.2.3.4, not-an-ip"}, "172.30.4.5"},
		{"malformed entry behind trusted hop falls back to peer", "X-Forwarded-For", "172.30.4.5", []string{"1.2.3.4, <script>, 172.30.9.9"}, "172.30.4.5"},
		{"empty header value", "X-Forwarded-For", "172.30.4.5", []string{""}, "172.30.4.5"},
		{"no header", "X-Forwarded-For", "172.30.4.5", nil, "172.30.4.5"},
		{"all hops trusted", "X-Forwarded-For", "172.30.4.5", []string{"172.30.1.1, 172.30.2.2"}, "172.30.4.5"},
		{"header disabled", "", "172.30.4.5", []string{"203.0.113.7"}, "172.30.4.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, body := do(t, ipApp(tc.header, proxy...), tc.remote, tc.xff...)
			assert.Equal(t, tc.want, body)
		})
	}
}

func TestClientIP_NoTrustedProxiesKeepsRemoteAddr(t *testing.T) {
	_, body := do(t, ipApp("X-Forwarded-For"), "172.30.4.5", "203.0.113.7")
	assert.Equal(t, "172.30.4.5", body)
}

func TestGetClientIP_WithoutMiddlewareIgnoresHeaders(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString(middleware.GetClientIP(c)) })
	_, body := do(t, app, "198.51.100.9", "203.0.113.7")
	assert.Equal(t, "198.51.100.9", body)
}

func TestClientIP_GeoIPReceivesClientIP(t *testing.T) {
	resolver := &fakeGeoResolver{info: geoip.Info{CountryCode: "FR"}}
	app := fiber.New()
	app.Use(middleware.ClientIP("X-Forwarded-For", []string{"172.30.0.0/16"}))
	app.Use(middleware.GeoIP(resolver))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })

	do(t, app, "172.30.4.5", "1.2.3.4, 203.0.113.7")
	assert.Equal(t, "203.0.113.7", resolver.ip)
}

func TestClientIP_RateLimitBucketsPerClientBehindProxy(t *testing.T) {
	rl := middleware.NewPublicRateLimiter(nil, 1, 1)
	t.Cleanup(rl.Stop)

	app := fiber.New()
	app.Use(middleware.ClientIP("X-Forwarded-For", []string{"172.30.0.0/16"}))
	app.Use(rl.Middleware())
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	const proxy = "172.30.4.5"
	code, _ := do(t, app, proxy, "203.0.113.1")
	require.Equal(t, fiber.StatusOK, code)
	// Same client again: over the 1 rpm limit.
	code, _ = do(t, app, proxy, "203.0.113.1")
	assert.Equal(t, fiber.StatusTooManyRequests, code)
	// A different client behind the same proxy has its own bucket.
	code, _ = do(t, app, proxy, "203.0.113.2")
	assert.Equal(t, fiber.StatusOK, code)
	// Rotating the forged left entry does not dodge the bucket.
	code, _ = do(t, app, proxy, "9.9.9.9, 203.0.113.1")
	assert.Equal(t, fiber.StatusTooManyRequests, code)
}
