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
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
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
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(uuid.New(), "tenant", "#00ff00", "folder")))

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
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(uuid.New(), "tenant", "#00ff00", "folder")))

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
		tenantGroup := domain.NewTenantGroup(tenantID, "tenant", "#00ff00", "folder")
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
		require.NoError(t, groupRepo.Create(context.Background(), domain.NewTenantGroup(tenantID, "tenant", "#00ff00", "folder")))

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

func TestGroupHandler_GetGeo(t *testing.T) {
	setup := func(t *testing.T) (*handler.GroupHandler, *mock.MockEventRepository, *domain.Account, *domain.Group, []*domain.Trigger) {
		t.Helper()
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupHandler := newGroupHandler(service.NewGroupService(groupRepo, triggerRepo, eventRepo), eventRepo)

		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		triggers := make([]*domain.Trigger, 0, 3)
		for i := 0; i < 3; i++ {
			trigger := factory.ValidTrigger(account.ID)
			if i < 2 {
				trigger.GroupID = &group.ID
			}
			require.NoError(t, triggerRepo.Create(context.Background(), trigger))
			triggers = append(triggers, trigger)
		}
		return groupHandler, eventRepo, account, group, triggers
	}

	t.Run("aggregates over the group's triggers only", func(t *testing.T) {
		groupHandler, eventRepo, account, group, triggers := setup(t)
		eventRepo.GeoResult = &port.GeoStatsResult{
			Countries: map[string]int64{"FR": 5},
			Cities:    []port.GeoCityCount{{Name: "Rennes", Lat: 48.1, Lon: -1.6, Count: 5}},
		}

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", groupHandler.GetGeo)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo?filter=%7B%22page%22%3A%22%2Fhome%22%7D"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		var body dto.GroupGeoStatsResponse
		testutil.ParseJSONResponse(t, resp, &body)
		assert.Equal(t, group.ID, body.GroupID)
		assert.Equal(t, int64(5), body.Countries["FR"])
		require.Len(t, body.Cities, 1)
		assert.Equal(t, "Rennes", body.Cities[0].Name)

		assert.ElementsMatch(t, []uuid.UUID{triggers[0].ID, triggers[1].ID}, eventRepo.LastGeoQuery.TriggerIDs)
		assert.Equal(t, "now-24h", eventRepo.LastGeoQuery.From)
		assert.Equal(t, "/home", eventRepo.LastGeoQuery.Filter["page"])
	})

	t.Run("group of another account gets 404", func(t *testing.T) {
		groupHandler, _, _, group, _ := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(uuid.New())
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", groupHandler.GetGeo)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})

	t.Run("invalid filter gets 400", func(t *testing.T) {
		groupHandler, _, account, group, _ := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", groupHandler.GetGeo)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo?filter=notjson"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("group:stats scope is required", func(t *testing.T) {
		groupHandler, _, account, group, _ := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupReadAll()})
		testApp.RegisterRoute(http.MethodGet, "/groups/:id/geo", testApp.MockAuthRequired(), middleware.RequireScope(domain.ScopeGroupStatsAll()), groupHandler.GetGeo)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusForbidden, resp)

		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeGroupStatsAll()})
		resp = testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
	})
}

func TestGroupHandler_OrgGroup(t *testing.T) {
	setup := func(t *testing.T) (*handler.GroupHandler, *mock.MockEventRepository, *domain.Group, uuid.UUID, uuid.UUID, []*domain.Trigger) {
		t.Helper()
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		tenantID := uuid.New()
		memberID := uuid.New()
		require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, memberID, domain.TenantRoleMember)))

		group := domain.NewTenantGroup(tenantID, "org", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		triggers := make([]*domain.Trigger, 0, 2)
		for i := 0; i < 2; i++ {
			trigger := factory.TenantTrigger(tenantID, uuid.New())
			trigger.GroupID = &group.ID
			require.NoError(t, triggerRepo.Create(context.Background(), trigger))
			triggers = append(triggers, trigger)
		}
		return newGroupHandler(groupService, eventRepo), eventRepo, group, tenantID, memberID, triggers
	}

	register := func(testApp *testutil.TestApp, h *handler.GroupHandler) {
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", h.GetGeo)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/stats", h.GetStats)
		testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/triggers", h.GetTriggers)
	}

	t.Run("member sees the tenant triggers, stats and geo", func(t *testing.T) {
		groupHandler, eventRepo, group, _, memberID, triggers := setup(t)
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(memberID)
		register(testApp, groupHandler)

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
		assert.ElementsMatch(t, []uuid.UUID{triggers[0].ID, triggers[1].ID}, eventRepo.LastGeoQuery.TriggerIDs)

		resp = testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/stats"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)

		resp = testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/triggers"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
		var result []*dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Len(t, result, 2)
	})

	t.Run("non-member gets 404", func(t *testing.T) {
		groupHandler, _, group, _, _, _ := setup(t)
		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(uuid.New())
		register(testApp, groupHandler)

		for _, suffix := range []string{"/geo", "/stats", "/triggers"} {
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + suffix))
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			resp.Body.Close()
		}
	})

	t.Run("api key without tenant:read is refused", func(t *testing.T) {
		groupHandler, _, group, tenantID, memberID, _ := setup(t)
		testApp := testutil.NewTestApp()
		register(testApp, groupHandler)

		testApp.SetAPIKeyAuth(memberID, []string{domain.ScopeGroupReadAll(), domain.ScopeGroupStatsAll()})
		for _, suffix := range []string{"/geo", "/stats", "/triggers"} {
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + suffix))
			testutil.AssertStatus(t, http.StatusForbidden, resp)
			resp.Body.Close()
		}

		testApp.SetAPIKeyAuth(memberID, []string{domain.ScopeGroupReadAll(), domain.ScopeGroupStatsAll(), domain.ScopeTenantRead(tenantID.String())})
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, resp)
	})
}
