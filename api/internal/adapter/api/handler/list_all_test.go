package handler_test

import (
	"context"
	"errors"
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

// allFixture is an account with a personal trigger and group, two organizations it
// belongs to (orgA as member, orgB as viewer), one it left (orgC), a trigger shared
// by grant and third-party triggers that must stay out of owner=all.
type allFixture struct {
	account *domain.Account
	orgA    uuid.UUID
	orgB    uuid.UUID
	orgC    uuid.UUID

	personal, inA, inB, inC, granted, strangerPublic, strangerPrivate *domain.Trigger

	triggerHandler *handler.TriggerHandler
	groupHandler   *handler.GroupHandler
	triggerRepo    *mock.MockTriggerRepository
	tenantRepo     *mock.MockTenantRepository
	groupRepo      *mock.MockGroupRepository
}

func newAllFixture(t *testing.T) *allFixture {
	t.Helper()
	ctx := context.Background()
	accountRepo := mock.NewMockAccountRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	accessRepo := mock.NewMockTriggerAccessRepository()
	groupRepo := mock.NewMockGroupRepository()
	tenantRepo := mock.NewMockTenantRepository()
	quotaRepo := mock.NewMockPublicEventQuotaRepository()

	f := &allFixture{account: factory.ValidAccount(), orgA: uuid.New(), orgB: uuid.New(), orgC: uuid.New(), triggerRepo: triggerRepo, tenantRepo: tenantRepo, groupRepo: groupRepo}
	require.NoError(t, accountRepo.Create(ctx, f.account))
	stranger := uuid.New()

	// Organization A is named: the mock tenant repository lists the tenants a
	// caller owns.
	require.NoError(t, tenantRepo.Create(ctx, factory.NewTenantBuilder().WithID(f.orgA).WithOwnerID(f.account.ID).WithName("Acme").WithSlug("acme").Build()))
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(f.orgA, f.account.ID, domain.TenantRoleMember)))
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(f.orgB, f.account.ID, domain.TenantRoleViewer)))
	// orgC: the account left it, only another member remains.
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(f.orgC, uuid.New(), domain.TenantRoleOwner)))

	seed := func(tr *domain.Trigger) *domain.Trigger {
		require.NoError(t, triggerRepo.Create(ctx, tr))
		return tr
	}
	f.personal = seed(factory.NewTriggerBuilder().WithAccountID(f.account.ID).WithName("personal").WithTags([]string{"prod"}).Build())
	f.inA = seed(factory.NewTriggerBuilder().AsTenantOwned(f.orgA, uuid.New()).WithName("in-a").WithTags([]string{"prod"}).Build())
	f.inB = seed(factory.NewTriggerBuilder().AsTenantOwned(f.orgB, uuid.New()).WithName("in-b").Build())
	f.inC = seed(factory.NewTriggerBuilder().AsTenantOwned(f.orgC, uuid.New()).WithName("in-c").Build())
	f.granted = seed(factory.NewTriggerBuilder().WithAccountID(stranger).WithName("granted").Build())
	require.NoError(t, accessRepo.Grant(ctx, factory.ReadOnlyTriggerAccess(f.granted.ID, f.account.ID, stranger)))
	f.strangerPublic = seed(factory.PublicTrigger(stranger))
	f.strangerPrivate = seed(factory.NewTriggerBuilder().WithAccountID(stranger).WithName("stranger-private").Build())

	require.NoError(t, quotaRepo.Upsert(ctx, factory.ValidQuota(f.personal.ID)))

	resolver := service.NewScopeResolver(triggerRepo, accessRepo, memberRepo, groupRepo)
	triggerService := service.NewTriggerService(triggerRepo, accountRepo).
		WithTenantMemberRepo(memberRepo).
		WithTriggerAccessRepo(accessRepo).
		WithTenantRepo(tenantRepo).
		WithQuotaRepo(quotaRepo).
		WithScopeResolver(resolver)
	f.triggerHandler = handler.NewTriggerHandler(triggerService, eventRepo)

	groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).
		WithTenantMemberRepo(memberRepo).
		WithTenantRepo(tenantRepo)
	f.groupHandler = handler.NewGroupHandler(groupService, eventRepo)
	for _, g := range []*domain.Group{
		domain.NewGroup(f.account.ID, "g-personal", "#ff0000", "server"),
		domain.NewTenantGroup(f.orgA, "g-a", "#00ff00", "folder"),
		domain.NewTenantGroup(f.orgB, "g-b", "#0000ff", "folder"),
		domain.NewTenantGroup(f.orgC, "g-c", "#0000ff", "folder"),
		domain.NewGroup(stranger, "g-stranger", "#0000ff", "folder"),
	} {
		require.NoError(t, groupRepo.Create(ctx, g))
	}
	return f
}

func (f *allFixture) listTriggers(t *testing.T, auth func(*testutil.TestApp), query string) (int, []*dto.TriggerResponse, http.Header) {
	t.Helper()
	app := testutil.NewTestApp()
	auth(app)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers", f.triggerHandler.List)
	resp := app.PerformRequestNoError(testutil.NewGetRequest("/triggers" + query))
	defer resp.Body.Close()
	var result []*dto.TriggerResponse
	if resp.StatusCode == http.StatusOK {
		testutil.ParseJSONResponse(t, resp, &result)
	}
	return resp.StatusCode, result, resp.Header
}

func (f *allFixture) listGroups(t *testing.T, auth func(*testutil.TestApp), query string) (int, []*dto.GroupResponse) {
	t.Helper()
	app := testutil.NewTestApp()
	auth(app)
	app.RegisterProtectedRoute(http.MethodGet, "/groups", f.groupHandler.List)
	resp := app.PerformRequestNoError(testutil.NewGetRequest("/groups" + query))
	defer resp.Body.Close()
	var result []*dto.GroupResponse
	if resp.StatusCode == http.StatusOK {
		testutil.ParseJSONResponse(t, resp, &result)
	}
	return resp.StatusCode, result
}

func (f *allFixture) jwt() func(*testutil.TestApp) {
	return func(app *testutil.TestApp) { app.SetJWTAuth(f.account.ID) }
}

func (f *allFixture) key(scopes ...string) func(*testutil.TestApp) {
	return func(app *testutil.TestApp) { app.SetAPIKeyAuth(f.account.ID, scopes) }
}

func triggerIDs(list []*dto.TriggerResponse) []uuid.UUID {
	ids := make([]uuid.UUID, len(list))
	for i, tr := range list {
		ids[i] = tr.ID
	}
	return ids
}

func TestTriggerHandler_ListOwnerAll(t *testing.T) {
	t.Run("returns personal, organizations of any role and grants only", func(t *testing.T) {
		f := newAllFixture(t)
		status, result, header := f.listTriggers(t, f.jwt(), "?owner=all")
		require.Equal(t, http.StatusOK, status)

		assert.ElementsMatch(t, []uuid.UUID{f.personal.ID, f.inA.ID, f.inB.ID, f.granted.ID}, triggerIDs(result))
		assert.Empty(t, header.Get("X-Truncated"))

		byID := map[uuid.UUID]*dto.TriggerResponse{}
		for _, tr := range result {
			byID[tr.ID] = tr
		}
		assert.Equal(t, "tenant", byID[f.inA.ID].OwnerType)
		require.NotNil(t, byID[f.inA.ID].OwnerID)
		assert.Equal(t, f.orgA, *byID[f.inA.ID].OwnerID)
		assert.Equal(t, "Acme", byID[f.inA.ID].OwnerName)
		assert.Equal(t, "account", byID[f.personal.ID].OwnerType)
		assert.Empty(t, byID[f.personal.ID].OwnerName)
		assert.NotNil(t, byID[f.personal.ID].PublicQuota, "quotas are kept")
	})

	t.Run("a tenant lookup failure drops owner_name, not the list", func(t *testing.T) {
		f := newAllFixture(t)
		f.tenantRepo.GetByAccountIDErr = errors.New("tenants down")
		status, result, _ := f.listTriggers(t, f.jwt(), "?owner=all")
		require.Equal(t, http.StatusOK, status)
		assert.ElementsMatch(t, []uuid.UUID{f.personal.ID, f.inA.ID, f.inB.ID, f.granted.ID}, triggerIDs(result))
		for _, tr := range result {
			assert.Empty(t, tr.OwnerName)
		}
	})

	t.Run("a list query failure is still 500", func(t *testing.T) {
		f := newAllFixture(t)
		f.triggerRepo.GetByAccessSetErr = errors.New("db down")
		status, _, _ := f.listTriggers(t, f.jwt(), "?owner=all")
		assert.Equal(t, http.StatusInternalServerError, status)
	})

	t.Run("a left organization and third-party triggers are absent", func(t *testing.T) {
		f := newAllFixture(t)
		_, result, _ := f.listTriggers(t, f.jwt(), "?owner=all")
		ids := triggerIDs(result)
		assert.NotContains(t, ids, f.inC.ID)
		assert.NotContains(t, ids, f.strangerPublic.ID)
		assert.NotContains(t, ids, f.strangerPrivate.ID)
	})

	t.Run("api key without tenant:read leaves that organization out", func(t *testing.T) {
		f := newAllFixture(t)
		status, result, _ := f.listTriggers(t, f.key(domain.ScopeTriggerReadAll(), domain.ScopeTenantRead(f.orgA.String())), "?owner=all")
		require.Equal(t, http.StatusOK, status)
		assert.ElementsMatch(t, []uuid.UUID{f.personal.ID, f.inA.ID}, triggerIDs(result))
	})

	t.Run("api key with no tenant scope gets no organization (account grants are not a key's)", func(t *testing.T) {
		f := newAllFixture(t)
		_, result, _ := f.listTriggers(t, f.key(domain.ScopeTriggerReadAll()), "?owner=all")
		assert.ElementsMatch(t, []uuid.UUID{f.personal.ID}, triggerIDs(result))
	})

	t.Run("tags filter the whole set", func(t *testing.T) {
		f := newAllFixture(t)
		_, result, _ := f.listTriggers(t, f.jwt(), "?owner=all&tags=prod,other")
		assert.ElementsMatch(t, []uuid.UUID{f.personal.ID, f.inA.ID}, triggerIDs(result))
	})

	t.Run("sets X-Truncated past the cap", func(t *testing.T) {
		f := newAllFixture(t)
		for i := 0; i < service.MaxScopeTriggersAll; i++ {
			require.NoError(t, f.triggerRepo.Create(context.Background(), factory.ValidTrigger(f.account.ID)))
		}
		status, result, header := f.listTriggers(t, f.jwt(), "?owner=all")
		require.Equal(t, http.StatusOK, status)
		assert.Len(t, result, service.MaxScopeTriggersAll)
		assert.Equal(t, "true", header.Get("X-Truncated"))
	})

	t.Run("without owner the list is unchanged: personal and grants, no organization", func(t *testing.T) {
		f := newAllFixture(t)
		status, result, header := f.listTriggers(t, f.jwt(), "")
		require.Equal(t, http.StatusOK, status)
		assert.Empty(t, header.Get("X-Truncated"))
		for _, tr := range result {
			assert.NotEqual(t, "tenant", tr.OwnerType)
			assert.Empty(t, tr.OwnerName)
		}
	})

	t.Run("an unknown owner is still 400", func(t *testing.T) {
		f := newAllFixture(t)
		status, _, _ := f.listTriggers(t, f.jwt(), "?owner=everything")
		assert.Equal(t, http.StatusBadRequest, status)
	})
}

func TestGroupHandler_ListOwnerAll(t *testing.T) {
	names := func(list []*dto.GroupResponse) []string {
		out := make([]string, len(list))
		for i, g := range list {
			out[i] = g.Name
		}
		return out
	}

	t.Run("returns personal groups and those of every organization of the account", func(t *testing.T) {
		f := newAllFixture(t)
		status, result := f.listGroups(t, f.jwt(), "?owner=all")
		require.Equal(t, http.StatusOK, status)
		assert.ElementsMatch(t, []string{"g-personal", "g-a", "g-b"}, names(result))
		for _, g := range result {
			if g.Name == "g-a" {
				assert.Equal(t, "Acme", g.OwnerName)
				assert.Equal(t, "tenant", g.OwnerType)
			}
		}
	})

	t.Run("a tenant lookup failure drops owner_name, not the list", func(t *testing.T) {
		f := newAllFixture(t)
		f.tenantRepo.GetByAccountIDErr = errors.New("tenants down")
		status, result := f.listGroups(t, f.jwt(), "?owner=all")
		require.Equal(t, http.StatusOK, status)
		assert.ElementsMatch(t, []string{"g-personal", "g-a", "g-b"}, names(result))
		for _, g := range result {
			assert.Empty(t, g.OwnerName)
		}
	})

	t.Run("a list query failure is still 500", func(t *testing.T) {
		f := newAllFixture(t)
		f.groupRepo.GetByOwnerErr = errors.New("db down")
		status, _ := f.listGroups(t, f.jwt(), "?owner=all")
		assert.Equal(t, http.StatusInternalServerError, status)
	})

	t.Run("api key without tenant:read leaves that organization out", func(t *testing.T) {
		f := newAllFixture(t)
		_, result := f.listGroups(t, f.key(domain.ScopeGroupReadAll(), domain.ScopeTenantRead(f.orgA.String())), "?owner=all")
		assert.ElementsMatch(t, []string{"g-personal", "g-a"}, names(result))
	})

	t.Run("without owner only personal groups are listed", func(t *testing.T) {
		f := newAllFixture(t)
		_, result := f.listGroups(t, f.jwt(), "")
		assert.Equal(t, []string{"g-personal"}, names(result))
	})

	t.Run("an unknown owner is still 400", func(t *testing.T) {
		f := newAllFixture(t)
		status, _ := f.listGroups(t, f.jwt(), "?owner=everything")
		assert.Equal(t, http.StatusBadRequest, status)
	})
}
