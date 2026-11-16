package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/handler"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
	"github.com/hoka/becounted/internal/testing/testutil"
)

func newGroupHandler(groupService *service.GroupService, eventRepo *mock.MockEventRepository) *handler.GroupHandler {
	return handler.NewGroupHandler(groupService, eventRepo)
}

func TestGroupHandler_ListOwnerFilter(t *testing.T) {
	t.Run("owner absent returns the account's groups", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupHandler := newGroupHandler(service.NewGroupService(groupRepo, triggerRepo, eventRepo), eventRepo)

		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(uuid.New(), account.ID, "tenant", "#00ff00", "folder")))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, group.ID, result[0].ID)
	})

	t.Run("personal returns only the caller's groups", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)
		groupHandler := newGroupHandler(groupService, eventRepo)

		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(uuid.New(), account.ID, "tenant", "#00ff00", "folder")))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=personal")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, group.ID, result[0].ID)
	})

	t.Run("tenant returns tenant groups for a member", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)
		groupHandler := newGroupHandler(groupService, eventRepo)

		account := factory.ValidAccount()
		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))

		require.NoError(t, groupRepo.Create(context.Background(), domain.NewGroup(account.ID, "prod", "#ff0000", "server")))
		tenantGroup := domain.NewTenantGroup(tenantID, account.ID, "tenant", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(context.Background(), tenantGroup))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, tenantGroup.ID, result[0].ID)
	})

	t.Run("returns 403 for a non-member", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)
		groupHandler := newGroupHandler(groupService, eventRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=tenant:" + uuid.New().String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("returns 400 for a malformed owner", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupHandler := newGroupHandler(service.NewGroupService(groupRepo, triggerRepo, eventRepo), eventRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=org:acme")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestGroupHandler_ListOwnerFilter_APIScope(t *testing.T) {
	setup := func(t *testing.T) (*handler.GroupHandler, *domain.Account, uuid.UUID) {
		t.Helper()
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)
		groupHandler := newGroupHandler(groupService, eventRepo)

		account := factory.ValidAccount()

		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(tenantID, account.ID, "tenant", "#00ff00", "folder")))

		return groupHandler, account, tenantID
	}

	t.Run("api key without tenant scope gets 403", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupReadAll()})
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key with tenant scope gets the tenant groups", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupReadAll(), domain.ScopeTenantRead(tenantID.String())})
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups", groupHandler.List)

		req := testutil.NewGetRequest("/groups?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 1)
	})
}

func TestGroupHandler_Create_Tenant(t *testing.T) {
	setup := func(t *testing.T, withMembership bool) (*handler.GroupHandler, *domain.Account, uuid.UUID) {
		t.Helper()
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)
		groupHandler := newGroupHandler(groupService, eventRepo)

		account := factory.ValidAccount()

		tenantID := uuid.New()
		if withMembership {
			require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))
		}

		return groupHandler, account, tenantID
	}

	t.Run("member creates a tenant-owned group", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/groups", groupHandler.Create)

		req := testutil.NewPostRequest(t, "/groups", dto.CreateGroupRequest{
			Name:  "tenant-group",
			Color: "#00ff00",
			Icon:  "folder",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, "tenant-group", result.Name)
		assert.Equal(t, "tenant", result.OwnerType)
		assert.Equal(t, tenantID, result.OwnerID)
	})

	t.Run("non-member gets 403", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t, false)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/groups", groupHandler.Create)

		req := testutil.NewPostRequest(t, "/groups", dto.CreateGroupRequest{
			Name:  "tenant-group",
			Color: "#00ff00",
			Icon:  "folder",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key without tenant:write scope gets 403", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupManage()})
		testApp.RegisterProtectedRoute(http.MethodPost, "/groups", groupHandler.Create)

		req := testutil.NewPostRequest(t, "/groups", dto.CreateGroupRequest{
			Name:  "tenant-group",
			Color: "#00ff00",
			Icon:  "folder",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key with tenant:write scope creates the group", func(t *testing.T) {
		groupHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupManage(), domain.ScopeTenantWrite(tenantID.String())})
		testApp.RegisterProtectedRoute(http.MethodPost, "/groups", groupHandler.Create)

		req := testutil.NewPostRequest(t, "/groups", dto.CreateGroupRequest{
			Name:  "tenant-group",
			Color: "#00ff00",
			Icon:  "folder",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.GroupResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, tenantID, result.OwnerID)
	})
}
