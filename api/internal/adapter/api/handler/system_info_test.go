package handler_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/buildinfo"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// systemInfoRouterFixture wires the real router so the auth guard on
// /api/v1/system/info is exercised end to end.
type systemInfoRouterFixture struct {
	router   *api.Router
	repo     *mock.MockSystemInfoRepository
	rawKey   string
	jwtToken string
	// adminToken is a JWT of an instance admin (plan admin).
	adminToken string
	// adminKey is an API key of an account on the admin plan.
	adminKey string
}

func newSystemInfoRouterFixture(t *testing.T) *systemInfoRouterFixture {
	t.Helper()

	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()

	account := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	rawKey := "sk_test_system_info"
	apiKey := factory.NewAPIKeyBuilder().
		WithAccountID(account.ID).
		WithKeyHash(service.HashSHA256(rawKey)).
		Build()
	require.NoError(t, apiKeyRepo.Create(context.Background(), apiKey))

	adminAccount := factory.NewAccountBuilder().WithPlan(domain.PlanAdmin).Build()
	require.NoError(t, accountRepo.Create(context.Background(), adminAccount))
	adminKey := "sk_test_system_info_admin"
	require.NoError(t, apiKeyRepo.Create(context.Background(), factory.NewAPIKeyBuilder().
		WithAccountID(adminAccount.ID).
		WithKeyHash(service.HashSHA256(adminKey)).
		Build()))

	jwtService := service.NewJWTService(config.AuthConfig{
		JWTSecret: "test-secret-key-for-testing-purposes-only",
		JWTExpiry: 15 * time.Minute,
	})
	token, err := jwtService.Generate(account.ID, domain.PlanFree)
	require.NoError(t, err)

	adminToken, err := jwtService.Generate(account.ID, domain.PlanAdmin)
	require.NoError(t, err)

	repo := mock.NewMockSystemInfoRepository()
	repo.Applied, repo.Expected, repo.Timescale = 42, 42, "2.24.0"
	systemInfoHandler := handler.NewSystemInfoHandler(service.NewSystemInfoService(repo, buildinfo.Info{
		Version:   "v0.6.1",
		Commit:    "bcd0d51a3f9e2c7b8d4e5f6a7b8c9d0e1f2a3b4c",
		BuildDate: "2026-11-18T10:30:00Z",
	}, "prod").WithEdition("community", false))

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware:    middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo),
		RateLimiter:       middleware.NewRateLimiter(nil),
		SystemInfoHandler: systemInfoHandler,
	})

	return &systemInfoRouterFixture{router: router, repo: repo, rawKey: rawKey, jwtToken: token, adminToken: adminToken, adminKey: adminKey}
}

func TestSystemInfoRoute(t *testing.T) {
	t.Run("rejects requests without auth", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()

		resp, err := f.router.App().Test(testutil.NewGetRequest("/api/v1/system/info"), -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("returns the full info to an instance admin", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/system/info")
		req.Header.Set("Authorization", "Bearer "+f.adminToken)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.SystemInfoResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "v0.6.1", result.Version)
		assert.Equal(t, "bcd0d51a3f9e2c7b8d4e5f6a7b8c9d0e1f2a3b4c", result.Commit)
		assert.Equal(t, "2026-11-18T10:30:00Z", result.BuildDate)
		assert.Equal(t, "prod", result.Environment)
		assert.Equal(t, "community", result.Edition)
		assert.False(t, result.PlansEnabled)
		require.NotNil(t, result.Migration)
		assert.EqualValues(t, 42, result.Migration.Applied)
		assert.EqualValues(t, 42, result.Migration.Expected)
		assert.False(t, result.Migration.Dirty)
		assert.Equal(t, "2.24.0", result.TimescaleDBVersion)
	})

	t.Run("returns only version, edition and plans flag to a non-admin", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/system/info")
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		var raw map[string]any
		testutil.ParseJSONResponse(t, resp, &raw)
		assert.Equal(t, map[string]any{
			"version":       "v0.6.1",
			"edition":       "community",
			"plans_enabled": false,
		}, raw)
	})

	t.Run("accepts an API key", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewGetRequest("/api/v1/system/info")
		req.Header.Set("X-API-Key", f.rawKey)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("an admin API key gets the full info, another key the reduced one", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()

		get := func(key string) map[string]any {
			req := testutil.NewGetRequest("/api/v1/system/info")
			req.Header.Set("X-API-Key", key)
			resp, err := f.router.App().Test(req, -1)
			require.NoError(t, err)
			defer resp.Body.Close()
			testutil.AssertStatus(t, http.StatusOK, resp)
			var raw map[string]any
			testutil.ParseJSONResponse(t, resp, &raw)
			return raw
		}

		admin := get(f.adminKey)
		assert.Equal(t, "prod", admin["environment"])
		assert.Contains(t, admin, "commit")
		assert.Contains(t, admin, "migration")
		assert.Contains(t, admin, "timescaledb_version")

		user := get(f.rawKey)
		assert.Equal(t, map[string]any{"version": "v0.6.1", "edition": "community", "plans_enabled": false}, user)
	})

	t.Run("a migration lookup failure returns 500", func(t *testing.T) {
		f := newSystemInfoRouterFixture(t)
		defer f.router.Stop()
		f.repo.MigrationStatusErr = assert.AnError

		req := testutil.NewGetRequest("/api/v1/system/info")
		req.Header.Set("Authorization", "Bearer "+f.jwtToken)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusInternalServerError, resp)
	})
}
