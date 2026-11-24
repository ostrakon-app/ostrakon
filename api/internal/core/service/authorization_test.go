package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

type authzFixture struct {
	triggers *mock.MockTriggerRepository
	access   *mock.MockTriggerAccessRepository
	members  *mock.MockTenantMemberRepository
	authz    *AuthorizationService
}

func newAuthzFixture() *authzFixture {
	f := &authzFixture{
		triggers: mock.NewMockTriggerRepository(),
		access:   mock.NewMockTriggerAccessRepository(),
		members:  mock.NewMockTenantMemberRepository(),
	}
	f.authz = NewAuthorizationService(f.triggers, f.access).WithTenantMemberRepo(f.members)
	return f
}

func (f *authzFixture) seed(t *testing.T, tr *domain.Trigger) *domain.Trigger {
	t.Helper()
	require.NoError(t, f.triggers.Create(context.Background(), tr))
	return tr
}

func (f *authzFixture) can(t *testing.T, subject *AuthSubject, tr *domain.Trigger, action domain.Action) bool {
	t.Helper()
	ok, err := f.authz.CanAccessTrigger(context.Background(), subject, tr.ID, action)
	require.NoError(t, err)
	return ok
}

func accountSubject(id uuid.UUID) *AuthSubject {
	return &AuthSubject{Type: "account", AccountID: id}
}

var allTriggerActions = []domain.Action{domain.ActionRead, domain.ActionStats, domain.ActionHit, domain.ActionManage}

func TestAuthorizationService_CanAccessTrigger_NotFound(t *testing.T) {
	f := newAuthzFixture()
	ok, err := f.authz.CanAccessTrigger(context.Background(), accountSubject(uuid.New()), uuid.New(), domain.ActionRead)
	assert.False(t, ok)
	assert.ErrorIs(t, err, ErrResourceNotFound)
}

func TestAuthorizationService_CanAccessTrigger_Owner(t *testing.T) {
	f := newAuthzFixture()
	owner := uuid.New()
	tr := f.seed(t, factory.ValidTrigger(owner))

	for _, action := range allTriggerActions {
		assert.True(t, f.can(t, accountSubject(owner), tr, action), "owner %s", action)
		assert.False(t, f.can(t, accountSubject(uuid.New()), tr, action), "stranger on private %s", action)
	}
}

func TestAuthorizationService_CanAccessTrigger_TenantRoles(t *testing.T) {
	// Every member reads the data of the tenant's triggers: stats follows read
	// (BEC-189, it used to be refused to every role).
	cases := []struct {
		role   domain.TenantRole
		read   bool
		stats  bool
		hit    bool
		manage bool
	}{
		{domain.TenantRoleOwner, true, true, true, true},
		{domain.TenantRoleAdmin, true, true, true, true},
		{domain.TenantRoleMember, true, true, true, true},
		{domain.TenantRoleViewer, true, true, false, false},
	}
	for _, tc := range cases {
		t.Run(string(tc.role), func(t *testing.T) {
			f := newAuthzFixture()
			tenantID, caller := uuid.New(), uuid.New()
			tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build())
			require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, caller, tc.role)))

			s := accountSubject(caller)
			assert.Equal(t, tc.read, f.can(t, s, tr, domain.ActionRead))
			assert.Equal(t, tc.stats, f.can(t, s, tr, domain.ActionStats))
			assert.Equal(t, tc.hit, f.can(t, s, tr, domain.ActionHit))
			assert.Equal(t, tc.manage, f.can(t, s, tr, domain.ActionManage))
		})
	}

	t.Run("non-member", func(t *testing.T) {
		f := newAuthzFixture()
		tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(uuid.New(), uuid.New()).Build())
		for _, action := range allTriggerActions {
			assert.False(t, f.can(t, accountSubject(uuid.New()), tr, action), action)
		}
	})

	t.Run("no tenant repo denies", func(t *testing.T) {
		f := newAuthzFixture()
		f.authz.tenantMemberRepo = nil
		tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(uuid.New(), uuid.New()).Build())
		assert.False(t, f.can(t, accountSubject(uuid.New()), tr, domain.ActionRead))
	})
}

func TestAuthorizationService_CanAccessTrigger_Grants(t *testing.T) {
	cases := []struct {
		name  string
		perms []string
		want  map[domain.Action]bool
	}{
		{"read", []string{domain.PermissionRead}, map[domain.Action]bool{domain.ActionRead: true}},
		{"stats", []string{domain.PermissionStats}, map[domain.Action]bool{domain.ActionStats: true}},
		{"hit", []string{domain.PermissionHit}, map[domain.Action]bool{domain.ActionHit: true}},
		{"manage", []string{domain.PermissionManage}, map[domain.Action]bool{
			domain.ActionRead: true, domain.ActionStats: true, domain.ActionHit: true, domain.ActionManage: true,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAuthzFixture()
			owner, grantee := uuid.New(), uuid.New()
			tr := f.seed(t, factory.ValidTrigger(owner))
			require.NoError(t, f.access.Grant(context.Background(), factory.ValidTriggerAccess(tr.ID, grantee, owner, tc.perms)))

			for _, action := range allTriggerActions {
				assert.Equal(t, tc.want[action], f.can(t, accountSubject(grantee), tr, action), action)
			}
		})
	}
}

func TestAuthorizationService_CanAccessTrigger_PublicTrigger(t *testing.T) {
	cases := []struct {
		name              string
		allowPublicEvents bool
		want              map[domain.Action]bool
	}{
		{"events closed", false, map[domain.Action]bool{domain.ActionRead: true, domain.ActionStats: true}},
		{"events open", true, map[domain.Action]bool{domain.ActionRead: true, domain.ActionStats: true, domain.ActionHit: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAuthzFixture()
			tr := factory.PublicTrigger(uuid.New())
			tr.AllowPublicEvents = tc.allowPublicEvents
			f.seed(t, tr)

			subjects := map[string]*AuthSubject{
				"authenticated stranger": accountSubject(uuid.New()),
				"anonymous":              NewPublicSubject(),
			}
			for name, s := range subjects {
				for _, action := range allTriggerActions {
					assert.Equal(t, tc.want[action], f.can(t, s, tr, action), "%s %s", name, action)
				}
			}
		})
	}
}

func TestAuthorizationService_CanAccessTrigger_SystemTrigger(t *testing.T) {
	f := newAuthzFixture()
	tr := f.seed(t, factory.NewTriggerBuilder().
		WithAccountID(uuid.New()).
		WithOwnerType(domain.OwnerTypeSystem).
		AsPublic().
		Build())
	tr.AllowPublicEvents = true

	s := accountSubject(uuid.New())
	assert.True(t, f.can(t, s, tr, domain.ActionRead))
	assert.True(t, f.can(t, s, tr, domain.ActionStats))
	assert.True(t, f.can(t, s, tr, domain.ActionHit))
	assert.False(t, f.can(t, s, tr, domain.ActionManage), "nobody manages the system trigger through authz")
}

// The API key scope applies before the ownership short-circuit: a key without a
// matching scope never reaches a trigger, even one its account owns.
func TestAuthorizationService_CanAccessTrigger_APIKeyScope(t *testing.T) {
	f := newAuthzFixture()
	owner := uuid.New()
	tr := f.seed(t, factory.ValidTrigger(owner))
	other := f.seed(t, factory.ValidTrigger(owner))

	key := &AuthSubject{Type: "api_key", AccountID: owner, Scopes: []string{"trigger:read:" + tr.ID.String()}}

	assert.True(t, f.can(t, key, tr, domain.ActionRead))
	assert.False(t, f.can(t, key, tr, domain.ActionManage), "read scope must not grant manage on its own trigger")
	assert.False(t, f.can(t, key, other, domain.ActionRead), "scope is bound to one trigger")

	wildcard := &AuthSubject{Type: "api_key", AccountID: owner, Scopes: []string{"trigger:manage:*"}}
	assert.True(t, f.can(t, wildcard, other, domain.ActionManage))
}

// BEC-189: GetEffectivePermissions must say what CanAccessTrigger says for a
// tenant member, per role.
func TestAuthorizationService_GetEffectivePermissions_TenantRoles(t *testing.T) {
	all := []domain.Action{
		domain.ActionRead, domain.ActionWrite, domain.ActionDelete, domain.ActionHit,
		domain.ActionStats, domain.ActionShare, domain.ActionManage, domain.ActionTransfer,
	}
	cases := []struct {
		role domain.TenantRole
		want []domain.Action
	}{
		{domain.TenantRoleOwner, all},
		{domain.TenantRoleAdmin, all},
		{domain.TenantRoleMember, all},
		{domain.TenantRoleViewer, []domain.Action{domain.ActionRead, domain.ActionStats}},
	}
	for _, tc := range cases {
		t.Run(string(tc.role), func(t *testing.T) {
			f := newAuthzFixture()
			tenantID, caller := uuid.New(), uuid.New()
			tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build())
			require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, caller, tc.role)))

			got, err := f.authz.GetEffectivePermissions(context.Background(), accountSubject(caller), tr.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, got)

			// The two entry points agree on every action.
			for _, action := range all {
				assert.Equal(t, containsAction(got, action), f.can(t, accountSubject(caller), tr, action), action)
			}
		})
	}

	t.Run("viewer with a read grant gets no duplicate", func(t *testing.T) {
		f := newAuthzFixture()
		tenantID, caller := uuid.New(), uuid.New()
		tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build())
		require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, caller, domain.TenantRoleViewer)))
		require.NoError(t, f.access.Grant(context.Background(), factory.ValidTriggerAccess(tr.ID, caller, uuid.New(), []string{domain.PermissionRead})))

		got, err := f.authz.GetEffectivePermissions(context.Background(), accountSubject(caller), tr.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []domain.Action{domain.ActionRead, domain.ActionStats}, got)
	})

	t.Run("non-member", func(t *testing.T) {
		f := newAuthzFixture()
		tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(uuid.New(), uuid.New()).Build())
		got, err := f.authz.GetEffectivePermissions(context.Background(), accountSubject(uuid.New()), tr.ID)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

// A caller who qualifies several ways (tenant role, grant, public visibility)
// still gets each action once, whatever the role.
func TestAuthorizationService_GetEffectivePermissions_NoDuplicates(t *testing.T) {
	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			f := newAuthzFixture()
			tenantID, caller := uuid.New(), uuid.New()
			tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().WithAllowPublicEvents(true).Build())
			require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, caller, role)))
			require.NoError(t, f.access.Grant(context.Background(),
				factory.ValidTriggerAccess(tr.ID, caller, uuid.New(), []string{domain.PermissionRead, domain.PermissionStats, domain.PermissionHit})))

			got, err := f.authz.GetEffectivePermissions(context.Background(), accountSubject(caller), tr.ID)
			require.NoError(t, err)
			seen := map[domain.Action]int{}
			for _, a := range got {
				seen[a]++
			}
			for action, n := range seen {
				assert.Equal(t, 1, n, "%s listed %d times", action, n)
			}
			assert.Contains(t, got, domain.ActionStats)
		})
	}
}
