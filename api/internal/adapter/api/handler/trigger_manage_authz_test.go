package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// TestTriggerHandler_UpdateDelete_RequireManage wires the trigger service the way
// serve.go does (authorization service + tenant membership) and checks that PATCH
// and DELETE need `manage` on the trigger, not just read access.
func TestTriggerHandler_UpdateDelete_RequireManage(t *testing.T) {
	type fixture struct {
		trigger *domain.Trigger
		caller  uuid.UUID
	}

	ctx := context.Background()

	cases := []struct {
		name string
		// setup seeds the trigger and the caller's relation to it.
		setup  func(t *testing.T, f *fixtureRepos) fixture
		wantOK bool
	}{
		{
			name: "owner",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner := f.account(t)
				return fixture{trigger: f.trigger(t, factory.ValidTrigger(owner)), caller: owner}
			},
			wantOK: true,
		},
		{
			name: "stranger on a public trigger",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner, stranger := f.account(t), f.account(t)
				return fixture{trigger: f.trigger(t, factory.PublicTrigger(owner)), caller: stranger}
			},
		},
		{
			name: "stranger on a private trigger",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner, stranger := f.account(t), f.account(t)
				return fixture{trigger: f.trigger(t, factory.ValidTrigger(owner)), caller: stranger}
			},
		},
		{
			name: "stranger on the Global Clicker (system trigger)",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				system, stranger := f.account(t), f.account(t)
				global := factory.NewTriggerBuilder().
					WithAccountID(system).
					WithOwnerType(domain.OwnerTypeSystem).
					AsPublic().
					Build()
				return fixture{trigger: f.trigger(t, global), caller: stranger}
			},
		},
		{
			name: "read grantee on a public trigger",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner, grantee := f.account(t), f.account(t)
				tr := f.trigger(t, factory.PublicTrigger(owner))
				f.grant(t, factory.ReadOnlyTriggerAccess(tr.ID, grantee, owner))
				return fixture{trigger: tr, caller: grantee}
			},
		},
		{
			name: "read grantee on a private trigger",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner, grantee := f.account(t), f.account(t)
				tr := f.trigger(t, factory.ValidTrigger(owner))
				f.grant(t, factory.ReadOnlyTriggerAccess(tr.ID, grantee, owner))
				return fixture{trigger: tr, caller: grantee}
			},
		},
		{
			name: "manage grantee",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				owner, grantee := f.account(t), f.account(t)
				tr := f.trigger(t, factory.ValidTrigger(owner))
				f.grant(t, factory.FullTriggerAccess(tr.ID, grantee, owner))
				return fixture{trigger: tr, caller: grantee}
			},
			wantOK: true,
		},
		{
			name: "tenant viewer",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				return f.tenantCase(t, domain.TenantRoleViewer)
			},
		},
		{
			name: "tenant member",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				return f.tenantCase(t, domain.TenantRoleMember)
			},
			wantOK: true,
		},
		{
			name: "tenant admin",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				return f.tenantCase(t, domain.TenantRoleAdmin)
			},
			wantOK: true,
		},
		{
			name: "tenant owner",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				return f.tenantCase(t, domain.TenantRoleOwner)
			},
			wantOK: true,
		},
		{
			name: "non-member on a public tenant trigger",
			setup: func(t *testing.T, f *fixtureRepos) fixture {
				fx := f.tenantCase(t, domain.TenantRoleOwner)
				fx.trigger.Visibility = domain.VisibilityPublic
				return fixture{trigger: fx.trigger, caller: f.account(t)}
			},
		},
	}

	for _, tc := range cases {
		t.Run("PATCH "+tc.name, func(t *testing.T) {
			f := newFixtureRepos()
			fx := tc.setup(t, f)
			originalName := fx.trigger.Name

			testApp := testutil.NewTestApp()
			testApp.SetJWTAuth(fx.caller)
			testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", f.handler().Update)

			newName := "hijacked"
			req := testutil.NewPatchRequest(t, "/triggers/"+fx.trigger.ID.String(), dto.UpdateTriggerRequest{Name: &newName})
			resp := testApp.PerformRequestNoError(req)
			defer resp.Body.Close()

			stored, err := f.triggers.GetByID(ctx, fx.trigger.ID)
			require.NoError(t, err)
			require.NotNil(t, stored)

			if tc.wantOK {
				testutil.AssertStatus(t, http.StatusOK, resp)
				assert.Equal(t, newName, stored.Name)
				return
			}
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			assert.Equal(t, originalName, stored.Name, "a refused PATCH must not modify the trigger")
		})

		t.Run("DELETE "+tc.name, func(t *testing.T) {
			f := newFixtureRepos()
			fx := tc.setup(t, f)

			testApp := testutil.NewTestApp()
			testApp.SetJWTAuth(fx.caller)
			testApp.RegisterProtectedRoute(http.MethodDelete, "/triggers/:id", f.handler().Delete)

			resp := testApp.PerformRequestNoError(testutil.NewDeleteRequest("/triggers/" + fx.trigger.ID.String()))
			defer resp.Body.Close()

			stored, err := f.triggers.GetByID(ctx, fx.trigger.ID)
			require.NoError(t, err)

			if tc.wantOK {
				testutil.AssertStatus(t, http.StatusNoContent, resp)
				assert.Nil(t, stored)
				return
			}
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			assert.NotNil(t, stored, "a refused DELETE must not remove the trigger")
		})
	}
}

// fixtureRepos bundles the mock repositories of the trigger authorization tests.
type fixtureRepos struct {
	accounts *mock.MockAccountRepository
	triggers *mock.MockTriggerRepository
	access   *mock.MockTriggerAccessRepository
	members  *mock.MockTenantMemberRepository
}

func newFixtureRepos() *fixtureRepos {
	return &fixtureRepos{
		accounts: mock.NewMockAccountRepository(),
		triggers: mock.NewMockTriggerRepository(),
		access:   mock.NewMockTriggerAccessRepository(),
		members:  mock.NewMockTenantMemberRepository(),
	}
}

// handler builds the trigger handler wired like serve.go: authorization service
// with tenant membership behind the trigger service.
func (f *fixtureRepos) handler() *handler.TriggerHandler {
	authz := service.NewAuthorizationService(f.triggers, f.access).WithTenantMemberRepo(f.members)
	svc := service.NewTriggerService(f.triggers, f.accounts).
		WithAuthorizationService(authz).
		WithTenantMemberRepo(f.members)
	return handler.NewTriggerHandler(svc, mock.NewMockEventRepository())
}

func (f *fixtureRepos) account(t *testing.T) uuid.UUID {
	t.Helper()
	a := factory.ValidAccount()
	require.NoError(t, f.accounts.Create(context.Background(), a))
	return a.ID
}

func (f *fixtureRepos) trigger(t *testing.T, tr *domain.Trigger) *domain.Trigger {
	t.Helper()
	require.NoError(t, f.triggers.Create(context.Background(), tr))
	return tr
}

func (f *fixtureRepos) grant(t *testing.T, a *domain.TriggerAccess) {
	t.Helper()
	require.NoError(t, f.access.Grant(context.Background(), a))
}

// tenantCase seeds a tenant-owned trigger and a caller holding the given role.
func (f *fixtureRepos) tenantCase(t *testing.T, role domain.TenantRole) struct {
	trigger *domain.Trigger
	caller  uuid.UUID
} {
	t.Helper()
	creator, caller := f.account(t), f.account(t)
	tenantID := uuid.New()
	tr := f.trigger(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, creator).Build())
	member := factory.ValidTenantMember(tenantID, caller, role)
	require.NoError(t, f.members.Create(context.Background(), member))
	return struct {
		trigger *domain.Trigger
		caller  uuid.UUID
	}{trigger: tr, caller: caller}
}
