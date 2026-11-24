package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// groupAuthzEnv wires the group and trigger handlers the way serve.go does:
// real authorization service and tenant member repository behind the services.
type groupAuthzEnv struct {
	groups   *mock.MockGroupRepository
	triggers *mock.MockTriggerRepository
	members  *mock.MockTenantMemberRepository
	groupH   *handler.GroupHandler
	triggerH *handler.TriggerHandler
}

func newGroupAuthzEnv() *groupAuthzEnv {
	e := &groupAuthzEnv{
		groups:   mock.NewMockGroupRepository(),
		triggers: mock.NewMockTriggerRepository(),
		members:  mock.NewMockTenantMemberRepository(),
	}
	events := mock.NewMockEventRepository()
	groupSvc := service.NewGroupService(e.groups, e.triggers, events).WithTenantMemberRepo(e.members)
	authz := service.NewAuthorizationService(e.triggers, mock.NewMockTriggerAccessRepository()).WithTenantMemberRepo(e.members)
	triggerSvc := service.NewTriggerService(e.triggers, mock.NewMockAccountRepository()).
		WithAuthorizationService(authz).
		WithTenantMemberRepo(e.members).
		WithGroupRepo(e.groups)
	e.groupH = handler.NewGroupHandler(groupSvc, events)
	e.triggerH = handler.NewTriggerHandler(triggerSvc, events)
	return e
}

func (e *groupAuthzEnv) app(auth func(*testutil.TestApp)) *testutil.TestApp {
	a := testutil.NewTestApp()
	auth(a)
	a.RegisterProtectedRoute(http.MethodPost, "/groups", e.groupH.Create)
	a.RegisterProtectedRoute(http.MethodGet, "/groups/:id", e.groupH.Get)
	a.RegisterProtectedRoute(http.MethodPatch, "/groups/:id", e.groupH.Update)
	a.RegisterProtectedRoute(http.MethodDelete, "/groups/:id", e.groupH.Delete)
	a.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", e.triggerH.Update)
	return a
}

func (e *groupAuthzEnv) orgGroup(t *testing.T) (*domain.Group, uuid.UUID) {
	t.Helper()
	tenantID := uuid.New()
	g := domain.NewTenantGroup(tenantID, "org", "#00ff00", "folder")
	require.NoError(t, e.groups.Create(context.Background(), g))
	return g, tenantID
}

func (e *groupAuthzEnv) member(t *testing.T, tenantID uuid.UUID, role domain.TenantRole) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, e.members.Create(context.Background(), factory.ValidTenantMember(tenantID, id, role)))
	return id
}

// TestGroupHandler_GetUpdateDelete_OwnerAware checks that an org group can be
// read by any member but only renamed or deleted by a role that manages
// triggers, and that a refused mutation answers 404 and leaves the group intact.
func TestGroupHandler_GetUpdateDelete_OwnerAware(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name       string
		role       *domain.TenantRole // nil: caller is not a member
		wantRead   int
		wantMutate bool
	}{
		{"tenant owner", rolePtr(domain.TenantRoleOwner), http.StatusOK, true},
		{"tenant admin", rolePtr(domain.TenantRoleAdmin), http.StatusOK, true},
		{"tenant member", rolePtr(domain.TenantRoleMember), http.StatusOK, true},
		{"tenant viewer", rolePtr(domain.TenantRoleViewer), http.StatusOK, false},
		{"non-member", nil, http.StatusNotFound, false},
	}

	for _, tc := range cases {
		caller := func(e *groupAuthzEnv, tenantID uuid.UUID, t *testing.T) uuid.UUID {
			if tc.role == nil {
				return uuid.New()
			}
			return e.member(t, tenantID, *tc.role)
		}

		t.Run("GET "+tc.name, func(t *testing.T) {
			e := newGroupAuthzEnv()
			g, tenantID := e.orgGroup(t)
			app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(caller(e, tenantID, t)) })

			resp := app.PerformRequestNoError(testutil.NewGetRequest("/groups/" + g.ID.String()))
			defer resp.Body.Close()
			testutil.AssertStatus(t, tc.wantRead, resp)
		})

		t.Run("PATCH "+tc.name, func(t *testing.T) {
			e := newGroupAuthzEnv()
			g, tenantID := e.orgGroup(t)
			app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(caller(e, tenantID, t)) })

			newName := "renamed"
			resp := app.PerformRequestNoError(testutil.NewPatchRequest(t, "/groups/"+g.ID.String(), dto.UpdateGroupRequest{Name: &newName}))
			defer resp.Body.Close()

			stored, err := e.groups.GetByID(ctx, g.ID)
			require.NoError(t, err)
			require.NotNil(t, stored)
			if tc.wantMutate {
				testutil.AssertStatus(t, http.StatusOK, resp)
				assert.Equal(t, newName, stored.Name)
				return
			}
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			assert.Equal(t, "org", stored.Name, "a refused PATCH must not modify the group")
		})

		t.Run("DELETE "+tc.name, func(t *testing.T) {
			e := newGroupAuthzEnv()
			g, tenantID := e.orgGroup(t)
			app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(caller(e, tenantID, t)) })

			resp := app.PerformRequestNoError(testutil.NewDeleteRequest("/groups/" + g.ID.String()))
			defer resp.Body.Close()

			stored, err := e.groups.GetByID(ctx, g.ID)
			require.NoError(t, err)
			if tc.wantMutate {
				testutil.AssertStatus(t, http.StatusNoContent, resp)
				assert.Nil(t, stored)
				return
			}
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			assert.NotNil(t, stored, "a refused DELETE must not remove the group")
		})
	}

	t.Run("viewer cannot create an org group", func(t *testing.T) {
		e := newGroupAuthzEnv()
		tenantID := uuid.New()
		viewer := e.member(t, tenantID, domain.TenantRoleViewer)
		app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(viewer) })

		resp := app.PerformRequestNoError(testutil.NewPostRequest(t, "/groups", dto.CreateGroupRequest{
			Name: "g", Color: "#00ff00", Icon: "folder", Owner: "tenant:" + tenantID.String(),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)
		list, err := e.groups.GetByOwner(ctx, string(domain.OwnerTypeTenant), tenantID)
		require.NoError(t, err)
		assert.Empty(t, list)
	})

	t.Run("personal group is unchanged: owner manages, stranger gets 404", func(t *testing.T) {
		e := newGroupAuthzEnv()
		owner := uuid.New()
		g := domain.NewGroup(owner, "mine", "#ff0000", "server")
		require.NoError(t, e.groups.Create(ctx, g))
		newName := "renamed"

		app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(owner) })
		resp := app.PerformRequestNoError(testutil.NewPatchRequest(t, "/groups/"+g.ID.String(), dto.UpdateGroupRequest{Name: &newName}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		stranger := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(uuid.New()) })
		for _, req := range []*http.Request{
			testutil.NewGetRequest("/groups/" + g.ID.String()),
			testutil.NewPatchRequest(t, "/groups/"+g.ID.String(), dto.UpdateGroupRequest{Name: &newName}),
			testutil.NewDeleteRequest("/groups/" + g.ID.String()),
		} {
			r := stranger.PerformRequestNoError(req)
			testutil.AssertStatus(t, http.StatusNotFound, r)
			r.Body.Close()
		}
		stored, err := e.groups.GetByID(ctx, g.ID)
		require.NoError(t, err)
		require.NotNil(t, stored)
	})

	t.Run("api key scopes: read needs tenant:read, mutations need tenant:write", func(t *testing.T) {
		e := newGroupAuthzEnv()
		g, tenantID := e.orgGroup(t)
		memberID := e.member(t, tenantID, domain.TenantRoleMember)
		viewerID := e.member(t, tenantID, domain.TenantRoleViewer)
		tid := tenantID.String()
		newName := "renamed"

		do := func(account uuid.UUID, scopes []string, req *http.Request) int {
			app := e.app(func(a *testutil.TestApp) { a.SetAPIKeyAuth(account, scopes) })
			resp := app.PerformRequestNoError(req)
			defer resp.Body.Close()
			return resp.StatusCode
		}
		patch := func() *http.Request {
			return testutil.NewPatchRequest(t, "/groups/"+g.ID.String(), dto.UpdateGroupRequest{Name: &newName})
		}

		readOnly := []string{domain.ScopeGroupReadAll(), domain.ScopeGroupManage(), domain.ScopeTenantRead(tid)}
		assert.Equal(t, http.StatusOK, do(memberID, readOnly, testutil.NewGetRequest("/groups/"+g.ID.String())))
		assert.Equal(t, http.StatusForbidden, do(memberID, readOnly, patch()))
		assert.Equal(t, http.StatusForbidden, do(memberID, readOnly, testutil.NewDeleteRequest("/groups/"+g.ID.String())))

		writer := append([]string{domain.ScopeTenantWrite(tid)}, readOnly...)
		// A viewer holding tenant:write still cannot mutate: the role check wins.
		assert.Equal(t, http.StatusNotFound, do(viewerID, writer, patch()))
		assert.Equal(t, http.StatusOK, do(memberID, writer, patch()))
	})
}

// TestGroupAssignment_RequiresSameOwner checks that a trigger can only be put in
// a group of its own owner, in both directions (personal trigger in an org group
// and org trigger in a personal group).
func TestGroupAssignment_RequiresSameOwner(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name string
		// seed returns the caller, the trigger and the group to assign it to.
		seed   func(t *testing.T, e *groupAuthzEnv) (uuid.UUID, *domain.Trigger, *domain.Group)
		wantOK bool
	}{
		{
			name: "personal trigger into an org group",
			seed: func(t *testing.T, e *groupAuthzEnv) (uuid.UUID, *domain.Trigger, *domain.Group) {
				g, tenantID := e.orgGroup(t)
				caller := e.member(t, tenantID, domain.TenantRoleOwner)
				tr := factory.ValidTrigger(caller)
				require.NoError(t, e.triggers.Create(ctx, tr))
				return caller, tr, g
			},
		},
		{
			name: "org trigger into a personal group",
			seed: func(t *testing.T, e *groupAuthzEnv) (uuid.UUID, *domain.Trigger, *domain.Group) {
				tenantID := uuid.New()
				caller := e.member(t, tenantID, domain.TenantRoleOwner)
				tr := factory.TenantTrigger(tenantID, caller)
				require.NoError(t, e.triggers.Create(ctx, tr))
				g := domain.NewGroup(caller, "mine", "#ff0000", "server")
				require.NoError(t, e.groups.Create(ctx, g))
				return caller, tr, g
			},
		},
		{
			name: "org trigger into another org's group",
			seed: func(t *testing.T, e *groupAuthzEnv) (uuid.UUID, *domain.Trigger, *domain.Group) {
				tenantID := uuid.New()
				caller := e.member(t, tenantID, domain.TenantRoleOwner)
				tr := factory.TenantTrigger(tenantID, caller)
				require.NoError(t, e.triggers.Create(ctx, tr))
				g, otherTenant := e.orgGroup(t)
				require.NoError(t, e.members.Create(ctx, factory.ValidTenantMember(otherTenant, caller, domain.TenantRoleOwner)))
				return caller, tr, g
			},
		},
		{
			name: "org trigger into its own org's group",
			seed: func(t *testing.T, e *groupAuthzEnv) (uuid.UUID, *domain.Trigger, *domain.Group) {
				g, tenantID := e.orgGroup(t)
				caller := e.member(t, tenantID, domain.TenantRoleMember)
				tr := factory.TenantTrigger(tenantID, caller)
				require.NoError(t, e.triggers.Create(ctx, tr))
				return caller, tr, g
			},
			wantOK: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newGroupAuthzEnv()
			caller, tr, g := tc.seed(t, e)
			app := e.app(func(a *testutil.TestApp) { a.SetJWTAuth(caller) })

			gid := g.ID.String()
			gidPtr := &gid
			resp := app.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+tr.ID.String(), dto.UpdateTriggerRequest{GroupID: &gidPtr}))
			defer resp.Body.Close()

			stored, err := e.triggers.GetByID(ctx, tr.ID)
			require.NoError(t, err)
			require.NotNil(t, stored)
			if tc.wantOK {
				testutil.AssertStatus(t, http.StatusOK, resp)
				require.NotNil(t, stored.GroupID)
				assert.Equal(t, g.ID, *stored.GroupID)
				return
			}
			testutil.AssertStatus(t, http.StatusBadRequest, resp)
			assert.Nil(t, stored.GroupID, "a refused assignment must not change the trigger")
		})
	}
}

func rolePtr(r domain.TenantRole) *domain.TenantRole { return &r }
