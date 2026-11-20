package handler_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	api "github.com/hokanosekai/becounted/api/internal/adapter/api"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// invitationRouterFixture holds a fully wired router plus the seeded data needed
// to exercise DELETE /api/v1/tenants/:id/invitations/:iid end-to-end.
type invitationRouterFixture struct {
	router        *api.Router
	jwtService    *service.JWTService
	tenant        *domain.Tenant
	owner         *domain.Account
	admin         *domain.Account
	member        *domain.Account
	ownInvitation *domain.TenantInvitation
	foreignInvite *domain.TenantInvitation
	foreignTenant *domain.Tenant
}

// newInvitationRouterFixture builds the real router (auth middleware + rate
// limiter + tenant handler) with a tenant owned by owner, an admin and a plain
// member, plus an invitation belonging to a second tenant.
func newInvitationRouterFixture(t *testing.T) *invitationRouterFixture {
	t.Helper()
	ctx := context.Background()

	accountRepo := mock.NewMockAccountRepository()
	tenantRepo := mock.NewMockTenantRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	invitationRepo := mock.NewMockTenantInvitationRepository()

	owner := factory.ValidAccount()
	admin := factory.ValidAccount()
	member := factory.ValidAccount()
	outsider := factory.ValidAccount()
	for _, account := range []*domain.Account{owner, admin, member, outsider} {
		require.NoError(t, accountRepo.Create(ctx, account))
	}

	tenant := factory.ValidTenant(owner.ID)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))
	require.NoError(t, memberRepo.Create(ctx, factory.AdminMember(tenant.ID, admin.ID)))
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, member.ID, domain.TenantRoleMember)))

	ownInvitation := factory.ValidTenantInvitation(tenant.ID, owner.ID)
	require.NoError(t, invitationRepo.Create(ctx, ownInvitation))

	// Second tenant: caller has no membership there.
	foreignTenant := factory.ValidTenant(outsider.ID)
	require.NoError(t, tenantRepo.Create(ctx, foreignTenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(foreignTenant.ID, outsider.ID)))
	foreignInvitation := factory.ValidTenantInvitation(foreignTenant.ID, outsider.ID)
	require.NoError(t, invitationRepo.Create(ctx, foreignInvitation))

	jwtService := service.NewJWTService(config.AuthConfig{
		JWTSecret: "test-secret-key-for-testing-purposes-only",
		JWTExpiry: 15 * time.Minute,
	})
	authMiddleware := middleware.NewAuthMiddleware(jwtService, mock.NewMockAPIKeyRepository(), accountRepo)
	rateLimiter := middleware.NewRateLimiter(nil)

	tenantService := service.NewTenantService(tenantRepo, memberRepo, invitationRepo, accountRepo)
	tenantHandler := handler.NewTenantHandler(tenantService)

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware: authMiddleware,
		RateLimiter:    rateLimiter,
		TenantHandler:  tenantHandler,
	})

	return &invitationRouterFixture{
		router:        router,
		jwtService:    jwtService,
		tenant:        tenant,
		owner:         owner,
		admin:         admin,
		member:        member,
		ownInvitation: ownInvitation,
		foreignInvite: foreignInvitation,
		foreignTenant: foreignTenant,
	}
}

func (f *invitationRouterFixture) deleteInvitation(t *testing.T, tenantID, invitationID string, account *domain.Account) *http.Response {
	t.Helper()

	token, err := f.jwtService.Generate(account.ID, domain.PlanFree)
	require.NoError(t, err)

	req := testutil.NewDeleteRequest("/api/v1/tenants/" + tenantID + "/invitations/" + invitationID)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := f.router.App().Test(req, -1)
	require.NoError(t, err)
	return resp
}

// TestRevokeInvitationRoute covers the HTTP mapping of RevokeInvitation:
// cross-tenant IDs and unknown IDs must answer 404, and plain members 403.
func TestRevokeInvitationRoute(t *testing.T) {
	t.Run("foreign tenant invitation id is not found", func(t *testing.T) {
		f := newInvitationRouterFixture(t)
		defer f.router.Stop()

		resp := f.deleteInvitation(t, f.tenant.ID.String(), f.foreignInvite.ID.String(), f.admin)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})

	t.Run("unknown invitation id is not found", func(t *testing.T) {
		f := newInvitationRouterFixture(t)
		defer f.router.Stop()

		resp := f.deleteInvitation(t, f.tenant.ID.String(), "00000000-0000-4000-8000-000000000000", f.admin)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})

	t.Run("member is forbidden", func(t *testing.T) {
		f := newInvitationRouterFixture(t)
		defer f.router.Stop()

		resp := f.deleteInvitation(t, f.tenant.ID.String(), f.ownInvitation.ID.String(), f.member)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
		testutil.AssertErrorResponse(t, resp, "forbidden")
	})

	t.Run("admin revokes own tenant invitation", func(t *testing.T) {
		f := newInvitationRouterFixture(t)
		defer f.router.Stop()

		resp := f.deleteInvitation(t, f.tenant.ID.String(), f.ownInvitation.ID.String(), f.admin)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNoContent, resp)
	})
}

// TestInvitationPreviewRoute pins the credentials GET /tenants/invitations/:token
// accepts. The route is declared on v1 but sits under the /tenants prefix, so the
// group's auth middleware covers it: the preview is not public.
func TestInvitationPreviewRoute(t *testing.T) {
	path := func(f *displayNameFixture) string { return "/api/v1/tenants/invitations/" + f.invitation.Token }

	t.Run("without credentials it is unauthorized and leaks nothing", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		status, body := f.do(t, http.MethodGet, path(f), "", nil)
		require.Equal(t, http.StatusUnauthorized, status)
		require.NotContains(t, body, f.tenant.Name)
	})

	t.Run("a garbage bearer token is unauthorized", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		req := testutil.NewRequest(http.MethodGet, path(f), nil)
		req.Header.Set("Authorization", "Bearer not-a-jwt")
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("a logged-in account, member or not, gets the preview", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		status, body := f.do(t, http.MethodGet, path(f), "", f.outsider)
		require.Equal(t, http.StatusOK, status, body)
		require.Contains(t, body, f.tenant.Name)
	})

	t.Run("an API key is accepted too: the route checks no scope", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		req := testutil.NewRequest(http.MethodGet, path(f), nil)
		req.Header.Set("X-API-Key", f.ownerKey)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})
}
