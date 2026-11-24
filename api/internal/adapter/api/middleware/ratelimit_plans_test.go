package middleware_test

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// planLimitedApp serves one route per middleware behind a fixed free-plan
// auth context, like an authenticated request.
func planLimitedApp(rl *middleware.RateLimiter) *fiber.App {
	app := fiber.New()
	account := uuid.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals(middleware.AuthContextKey, &domain.AuthContext{AccountID: account, Plan: domain.PlanFree})
		return c.Next()
	})
	ok := func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) }
	app.Get("/read", rl.Middleware(), ok)
	app.Post("/write", rl.Middleware(), ok)
	app.Get("/stats", rl.StatsMiddleware(), ok)
	app.Post("/ingest", rl.IngestMiddleware(), ok)
	return app
}

func hit(t *testing.T, app *fiber.App, method, path string) *probeResult {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(method, path, nil), -1)
	require.NoError(t, err)
	return &probeResult{status: resp.StatusCode, limit: resp.Header.Get("X-RateLimit-Limit")}
}

type probeResult struct {
	status int
	limit  string
}

// firstRejection returns the 1-based request that got a 429, 0 when none did.
func firstRejection(t *testing.T, app *fiber.App, method, path string, n int) int {
	t.Helper()
	for i := 1; i <= n; i++ {
		if hit(t, app, method, path).status == fiber.StatusTooManyRequests {
			return i
		}
	}
	return 0
}

// With plans on, the free plan limits apply exactly as before (domain/plan.go):
// read 120, write 60, stats 600, ingest 300 requests per minute.
func TestRateLimiter_PlanLimitsApplyWhenPlansAreEnabled(t *testing.T) {
	rl := middleware.NewRateLimiter(nil)
	t.Cleanup(rl.Stop)
	app := planLimitedApp(rl)
	free := domain.GetPlanLimits(domain.PlanFree)

	assert.Equal(t, free.ReadRPM+1, firstRejection(t, app, fiber.MethodGet, "/read", free.ReadRPM+5))
	assert.Equal(t, free.WriteRPM+1, firstRejection(t, app, fiber.MethodPost, "/write", free.WriteRPM+5))
	assert.Equal(t, free.StatsRPM+1, firstRejection(t, app, fiber.MethodGet, "/stats", free.StatsRPM+5))
	assert.Equal(t, free.IngestRPM+1, firstRejection(t, app, fiber.MethodPost, "/ingest", free.IngestRPM+5))
}

func TestRateLimiter_NoPlanLimitWhenPlansAreDisabled(t *testing.T) {
	rl := middleware.NewRateLimiter(nil).WithPlansDisabled()
	t.Cleanup(rl.Stop)
	app := planLimitedApp(rl)
	free := domain.GetPlanLimits(domain.PlanFree)

	assert.Zero(t, firstRejection(t, app, fiber.MethodGet, "/read", free.ReadRPM+5))
	assert.Zero(t, firstRejection(t, app, fiber.MethodPost, "/write", free.WriteRPM+5))
	assert.Zero(t, firstRejection(t, app, fiber.MethodGet, "/stats", free.StatsRPM+5))
	assert.Zero(t, firstRejection(t, app, fiber.MethodPost, "/ingest", free.IngestRPM+5))
	assert.Empty(t, hit(t, app, fiber.MethodGet, "/read").limit, "no rate limit headers without a limit")
}
