package handler_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// transferRouterFixture holds a fully wired router plus the seeded data needed
// to exercise POST /api/v1/triggers/:id/transfer end-to-end.
type transferRouterFixture struct {
	router   *api.Router
	accountA *domain.Account // tenant admin (API key owner / JWT subject)
	accountB *domain.Account // transfer target account
	trigger  *domain.Trigger // tenant-owned trigger to transfer
	rawKey   string          // plaintext API key holding trigger:manage:<triggerID>
}

// newTransferRouterFixture builds the real router (auth middleware + rate
// limiter + tenant handler) with a tenant-owned trigger, a tenant admin
// account, and an API key for that account holding trigger:manage:<triggerID>.
func newTransferRouterFixture(t *testing.T) *transferRouterFixture {
	t.Helper()

	accountRepo := mock.NewMockAccountRepository()
	apiKeyRepo := mock.NewMockAPIKeyRepository()
	tenantRepo := mock.NewMockTenantRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	invitationRepo := mock.NewMockTenantInvitationRepository()
	triggerRepo := mock.NewMockTriggerRepository()

	// Account A is the tenant admin (API key owner); account B is the target.
	accountA := factory.ValidAccount()
	accountB := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(context.Background(), accountA))
	require.NoError(t, accountRepo.Create(context.Background(), accountB))

	// Tenant owned by A, with A as admin member.
	tenant := factory.ValidTenant(accountA.ID)
	require.NoError(t, tenantRepo.Create(context.Background(), tenant))
	member := factory.AdminMember(tenant.ID, accountA.ID)
	require.NoError(t, memberRepo.Create(context.Background(), member))

	// Tenant-owned trigger to transfer.
	trigger := factory.TenantTrigger(tenant.ID, accountA.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	// API key for account A holding trigger:manage:<triggerID>.
	rawKey := "sk_test_transfer_jwt_only"
	apiKey := factory.NewAPIKeyBuilder().
		WithAccountID(accountA.ID).
		WithKeyHash(service.HashSHA256(rawKey)).
		WithTriggerAccess(trigger.ID, "manage").
		Build()
	require.NoError(t, apiKeyRepo.Create(context.Background(), apiKey))

	jwtService := service.NewJWTService(config.AuthConfig{
		JWTSecret: "test-secret-key-for-testing-purposes-only",
		JWTExpiry: 15 * time.Minute,
	})
	authMiddleware := middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo)
	rateLimiter := middleware.NewRateLimiter(nil)

	tenantService := service.NewTenantService(tenantRepo, memberRepo, invitationRepo, accountRepo).
		WithTriggerRepo(triggerRepo)
	tenantHandler := handler.NewTenantHandler(tenantService)

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware: authMiddleware,
		RateLimiter:    rateLimiter,
		TenantHandler:  tenantHandler,
	})

	return &transferRouterFixture{
		router:   router,
		accountA: accountA,
		accountB: accountB,
		trigger:  trigger,
		rawKey:   rawKey,
	}
}

func TestTransferTriggerRoute_JWTOnly(t *testing.T) {
	t.Run("rejects API key with trigger:manage scope", func(t *testing.T) {
		f := newTransferRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewPostRequest(t, "/api/v1/triggers/"+f.trigger.ID.String()+"/transfer", dto.TransferTriggerRequest{
			TargetType: "account",
			TargetID:   f.accountB.ID,
		})
		req.Header.Set("X-API-Key", f.rawKey)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("rejects request without auth", func(t *testing.T) {
		f := newTransferRouterFixture(t)
		defer f.router.Stop()

		req := testutil.NewPostRequest(t, "/api/v1/triggers/"+f.trigger.ID.String()+"/transfer", dto.TransferTriggerRequest{
			TargetType: "account",
			TargetID:   f.accountB.ID,
		})

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})

	t.Run("allows JWT and transfers the trigger", func(t *testing.T) {
		f := newTransferRouterFixture(t)
		defer f.router.Stop()

		jwtService := service.NewJWTService(config.AuthConfig{
			JWTSecret: "test-secret-key-for-testing-purposes-only",
			JWTExpiry: 15 * time.Minute,
		})
		token, err := jwtService.Generate(f.accountA.ID, domain.PlanFree)
		require.NoError(t, err)

		req := testutil.NewPostRequest(t, "/api/v1/triggers/"+f.trigger.ID.String()+"/transfer", dto.TransferTriggerRequest{
			TargetType: "account",
			TargetID:   f.accountB.ID,
		})
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)
		testutil.AssertSuccessResponse(t, resp)
	})
}
