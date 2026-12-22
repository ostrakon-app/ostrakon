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
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// setupTriggerHandler creates a trigger handler with mock repositories.
func setupTriggerHandler(accountRepo *mock.MockAccountRepository, triggerRepo *mock.MockTriggerRepository, eventRepo *mock.MockEventRepository) *handler.TriggerHandler {
	triggerService := service.NewTriggerService(triggerRepo, accountRepo)
	return handler.NewTriggerHandler(triggerService, eventRepo)
}

// createAccountAndTrigger creates an account and a trigger owned by it in the mock repos.
// Returns (account, trigger).
func createAccountAndTrigger(t *testing.T, accountRepo *mock.MockAccountRepository, triggerRepo *mock.MockTriggerRepository) (*domain.Account, *domain.Trigger) {
	t.Helper()
	account := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(context.Background(), account))

	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))

	return account, trigger
}

func TestTriggerHandler_List(t *testing.T) {
	t.Run("returns triggers for authenticated user", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		// Execute
		req := testutil.NewGetRequest("/triggers")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, trigger.ID, result[0].ID)
		assert.Equal(t, trigger.Name, result[0].Name)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestTriggerHandler_ListOwnerFilter(t *testing.T) {
	t.Run("personal returns only the caller's triggers", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		personal := factory.ValidTrigger(account.ID)
		personal.Name = "personal"
		require.NoError(t, triggerRepo.Create(context.Background(), personal))

		tenantTrigger := factory.TenantTrigger(uuid.New(), account.ID)
		tenantTrigger.Name = "tenant"
		require.NoError(t, triggerRepo.Create(context.Background(), tenantTrigger))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=personal")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, personal.ID, result[0].ID)
	})

	t.Run("tenant returns tenant triggers for a member", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))

		personal := factory.ValidTrigger(account.ID)
		personal.Name = "personal"
		require.NoError(t, triggerRepo.Create(context.Background(), personal))

		tenantTrigger := factory.TenantTrigger(tenantID, account.ID)
		tenantTrigger.Name = "tenant"
		require.NoError(t, triggerRepo.Create(context.Background(), tenantTrigger))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result, 1)
		assert.Equal(t, tenantTrigger.ID, result[0].ID)
	})

	t.Run("returns 403 for a non-member", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=tenant:" + uuid.New().String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("returns 400 for a malformed owner", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=org:acme")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestTriggerHandler_ListOwnerFilter_APIScope(t *testing.T) {
	setup := func(t *testing.T) (*handler.TriggerHandler, *domain.Account, uuid.UUID) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))
		tenantTrigger := factory.TenantTrigger(tenantID, account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), tenantTrigger))

		return triggerHandler, account, tenantID
	}

	t.Run("api key without tenant scope gets 403", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeTriggerReadAll()})
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key with tenant scope gets the tenant triggers", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeTriggerReadAll(), domain.ScopeTenantRead(tenantID.String())})
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers", triggerHandler.List)

		req := testutil.NewGetRequest("/triggers?owner=tenant:" + tenantID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result, 1)
	})
}

func TestTriggerHandler_Get(t *testing.T) {
	t.Run("returns trigger by ID for owner", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id", triggerHandler.Get)

		// Execute
		req := testutil.NewGetRequest("/triggers/" + trigger.ID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, trigger.ID, result.ID)
		assert.Equal(t, trigger.Name, result.Name)
		assert.Equal(t, "account", result.OwnerType)
		require.NotNil(t, result.OwnerID)
		assert.Equal(t, account.ID, *result.OwnerID)
		assert.Equal(t, "private", result.Visibility)
	})

	t.Run("returns 404 for non-existent trigger", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, _ := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id", triggerHandler.Get)

		// Execute with random UUID
		req := testutil.NewGetRequest("/triggers/" + uuid.New().String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})

	t.Run("returns 400 for invalid UUID", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, _ := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id", triggerHandler.Get)

		req := testutil.NewGetRequest("/triggers/not-a-uuid")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestTriggerHandler_Create(t *testing.T) {
	t.Run("creates trigger successfully", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		// Execute
		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "my-trigger",
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		// Assert
		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, "my-trigger", result.Name)
		require.NotNil(t, result.AccountID)
		assert.Equal(t, account.ID, *result.AccountID)
	})

	t.Run("returns 400 when name is missing", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "",
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 409 when name already exists", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		existingTrigger := factory.NewTriggerBuilder().
			WithAccountID(account.ID).
			WithName("existing-name").
			Build()
		require.NoError(t, triggerRepo.Create(context.Background(), existingTrigger))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "existing-name",
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusConflict, resp)
		testutil.AssertErrorResponse(t, resp, "name_exists")
	})

	t.Run("creates trigger with group", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupRepo := mock.NewMockGroupRepository()

		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:    "grouped-trigger",
			GroupID: &group.ID,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.NotNil(t, result.GroupID)
		assert.Equal(t, group.ID, *result.GroupID)
	})

	t.Run("returns 400 for foreign group", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupRepo := mock.NewMockGroupRepository()

		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		foreignGroup := domain.NewGroup(uuid.New(), "foreign", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), foreignGroup))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:    "grouped-trigger",
			GroupID: &foreignGroup.ID,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for non-existent group", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupRepo := mock.NewMockGroupRepository()

		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		groupID := uuid.New()
		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:    "grouped-trigger",
			GroupID: &groupID,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestTriggerHandler_Create_Tenant(t *testing.T) {
	setup := func(t *testing.T, withMembership bool) (*handler.TriggerHandler, *domain.Account, uuid.UUID) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		triggerService := service.NewTriggerService(triggerRepo, accountRepo).
			WithTenantMemberRepo(memberRepo).
			WithTenantRepo(tenantRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		tenantID := uuid.New()
		require.NoError(t, tenantRepo.Create(context.Background(), factory.NewTenantBuilder().WithID(tenantID).WithOwnerID(account.ID).Build()))
		if withMembership {
			require.NoError(t, memberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))
		}

		return triggerHandler, account, tenantID
	}

	t.Run("member creates a tenant-owned trigger", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:  "tenant-trigger",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, "tenant-trigger", result.Name)
		assert.Equal(t, "tenant", result.OwnerType)
		require.NotNil(t, result.OwnerID)
		assert.Equal(t, tenantID, *result.OwnerID)
		require.NotNil(t, result.AccountID)
		assert.Equal(t, uuid.Nil, *result.AccountID)
	})

	t.Run("non-member gets 403", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t, false)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:  "tenant-trigger",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key without tenant:write scope gets 403", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeTriggerWriteAll()})
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:  "tenant-trigger",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("api key with tenant:write scope creates the trigger", func(t *testing.T) {
		triggerHandler, account, tenantID := setup(t, true)

		testApp := testutil.NewTestApp()
		testApp.SetAPIKeyAuth(account.ID, []string{domain.ScopeTriggerWriteAll(), domain.ScopeTenantWrite(tenantID.String())})
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name:  "tenant-trigger",
			Owner: "tenant:" + tenantID.String(),
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.NotNil(t, result.OwnerID)
		assert.Equal(t, tenantID, *result.OwnerID)
		require.NotNil(t, result.AccountID)
		assert.Equal(t, uuid.Nil, *result.AccountID)
	})
}

func TestTriggerHandler_Update(t *testing.T) {
	t.Run("updates trigger name successfully", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)

		newName := "updated-name"
		req := testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			Name: &newName,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Equal(t, "updated-name", result.Name)
	})

	t.Run("clears the group when group_id is an empty string", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		groupRepo := mock.NewMockGroupRepository()

		triggerService := service.NewTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)
		triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		trigger := factory.ValidTrigger(account.ID)
		trigger.GroupID = &group.ID
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)

		// encoding/json collapses an explicit null to a nil outer pointer, so an
		// empty string is the wire format for "ungroup".
		empty := ""
		groupID := &empty
		req := testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			GroupID: &groupID,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Nil(t, result.GroupID)
	})

	t.Run("returns 404 for non-existent trigger", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, _ := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)

		newName := "updated-name"
		req := testutil.NewPatchRequest(t, "/triggers/"+uuid.New().String(), dto.UpdateTriggerRequest{
			Name: &newName,
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})
}

// TestTriggerHandler_Visibility covers BEC-188: visibility is an explicit
// private|public field, validated, and public events require a public trigger.
func TestTriggerHandler_Visibility(t *testing.T) {
	setup := func(t *testing.T) (*testutil.TestApp, *domain.Account, *mock.MockTriggerRepository) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, mock.NewMockEventRepository())

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)
		return testApp, account, triggerRepo
	}
	str := func(s string) *string { return &s }
	yes := true

	t.Run("create public with public events", func(t *testing.T) {
		testApp, _, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "pub", Visibility: str("public"), AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "public", result.Visibility)
		assert.True(t, result.AllowPublicEvents)
	})

	t.Run("create ignores the public tag", func(t *testing.T) {
		testApp, _, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "tagged", Tags: []string{"public"},
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "private", result.Visibility)
	})

	t.Run("create rejects an unknown visibility", func(t *testing.T) {
		testApp, _, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "bad", Visibility: str("tenant"),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("create rejects public events on a private trigger", func(t *testing.T) {
		testApp, _, _ := setup(t)
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{
			Name: "bad", AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("update rejects an unknown visibility", func(t *testing.T) {
		testApp, account, triggerRepo := setup(t)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			Visibility: str("internal"),
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("update alone is a valid change and round trips", func(t *testing.T) {
		testApp, account, triggerRepo := setup(t)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		for _, step := range []struct {
			visibility string
			allow      *bool
			wantAllow  bool
		}{
			{"public", &yes, true},
			{"private", nil, false},
			{"public", nil, false},
		} {
			resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
				Visibility: str(step.visibility), AllowPublicEvents: step.allow,
			}))
			testutil.AssertStatus(t, http.StatusOK, resp)

			var result dto.TriggerResponse
			testutil.ParseJSONResponse(t, resp, &result)
			resp.Body.Close()
			assert.Equal(t, step.visibility, result.Visibility)
			assert.Equal(t, step.wantAllow, result.AllowPublicEvents)
		}
	})

	t.Run("update rejects public events on a private trigger", func(t *testing.T) {
		testApp, account, triggerRepo := setup(t)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), dto.UpdateTriggerRequest{
			AllowPublicEvents: &yes,
		}))
		defer resp.Body.Close()
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})
}

// TestTriggerHandler_UpdatesSSEStreamsOnTriggerChange covers BEC-118: a stream
// resolves its subscriptions once, at connect, so a trigger created or deleted
// while the account is connected must be pushed to the open streams.
func TestTriggerHandler_UpdatesSSEStreamsOnTriggerChange(t *testing.T) {
	t.Run("create subscribes the account's streams to the new trigger", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		streams := mock.NewMockStreamRegistry()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo).WithStreamSubscriptions(streams)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{Name: "first-trigger"})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var created dto.TriggerResponse
		testutil.ParseJSONResponse(t, resp, &created)

		assert.Equal(t, []mock.TriggerSubscription{
			{AccountID: account.ID, TriggerID: created.ID, OwnerType: domain.OwnerTypeAccount, OwnerID: account.ID},
		}, streams.Subscribed(), "the creator's streams must follow the new trigger")
		assert.Empty(t, streams.Unsubscribed())
	})

	t.Run("delete unsubscribes the account's streams from the trigger", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		streams := mock.NewMockStreamRegistry()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo).WithStreamSubscriptions(streams)

		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/triggers/:id", triggerHandler.Delete)

		req := testutil.NewDeleteRequest("/triggers/" + trigger.ID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNoContent, resp)
		assert.Equal(t, []mock.TriggerSubscription{
			{AccountID: account.ID, TriggerID: trigger.ID},
		}, streams.Unsubscribed(), "the account's streams must drop the deleted trigger")
		assert.Empty(t, streams.Subscribed())
	})

	t.Run("a failed create leaves the streams alone", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		streams := mock.NewMockStreamRegistry()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo).WithStreamSubscriptions(streams)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		req := testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{Name: ""})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		assert.Empty(t, streams.Subscribed(), "nothing changed, so the streams must not be disturbed")
	})
}

func TestTriggerHandler_Delete(t *testing.T) {
	t.Run("deletes trigger successfully", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/triggers/:id", triggerHandler.Delete)

		req := testutil.NewDeleteRequest("/triggers/" + trigger.ID.String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNoContent, resp)
	})

	t.Run("returns 404 for non-existent trigger", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, _ := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/triggers/:id", triggerHandler.Delete)

		req := testutil.NewDeleteRequest("/triggers/" + uuid.New().String())
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})

	t.Run("returns 400 for invalid UUID", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account, _ := createAccountAndTrigger(t, accountRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/triggers/:id", triggerHandler.Delete)

		req := testutil.NewDeleteRequest("/triggers/invalid-uuid")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})
}

func TestTriggerHandler_ListPublic(t *testing.T) {
	t.Run("exposes tags and owner", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		trigger := factory.NewTriggerBuilder().
			WithAccountID(account.ID).
			AsPublic().
			WithTags([]string{"analytics", "signup"}).
			Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		testApp := testutil.NewTestApp()
		testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers", triggerHandler.ListPublic)

		req := testutil.NewGetRequest("/public/triggers")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PublicTriggerListResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result.Triggers, 1)
		assert.Equal(t, []string{"analytics", "signup"}, result.Triggers[0].Tags)
		assert.Equal(t, "account", result.Triggers[0].OwnerType)
		// Accounts have no display name: the owner is a short form of the id.
		assert.Equal(t, account.ID.String()[:8], result.Triggers[0].Owner)
	})

	t.Run("reports the tenant name as owner", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		trigger := factory.NewTriggerBuilder().
			AsTenantOwned(uuid.New(), uuid.New()).
			AsPublic().
			WithOwnerName("Acme Corp").
			WithTags([]string{"tenant"}).
			Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		testApp := testutil.NewTestApp()
		testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers", triggerHandler.ListPublic)

		req := testutil.NewGetRequest("/public/triggers")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PublicTriggerListResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result.Triggers, 1)
		assert.Equal(t, "tenant", result.Triggers[0].OwnerType)
		assert.Equal(t, "Acme Corp", result.Triggers[0].Owner)
		assert.Equal(t, []string{"tenant"}, result.Triggers[0].Tags)
	})

	t.Run("resolves a tenant owner label when none is set", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)

		tenantID := uuid.New()
		trigger := factory.NewTriggerBuilder().
			AsTenantOwned(tenantID, uuid.New()).
			AsPublic().
			Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		testApp := testutil.NewTestApp()
		testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers", triggerHandler.ListPublic)

		req := testutil.NewGetRequest("/public/triggers")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.PublicTriggerListResponse
		testutil.ParseJSONResponse(t, resp, &result)

		require.Len(t, result.Triggers, 1)
		assert.Equal(t, "tenant", result.Triggers[0].OwnerType)
		assert.NotEmpty(t, result.Triggers[0].Owner)
		assert.Equal(t, "tenant-"+tenantID.String()[:8], result.Triggers[0].Owner)
	})
}

// A slug held by another owner only fails at the DB constraint; the response
// must be the same 409 slug_exists as a same-owner conflict, with no owner info.
func TestTriggerHandler_SlugTakenByAnotherOwner(t *testing.T) {
	const wantMessage = "a trigger with this slug already exists"

	t.Run("create returns 409 slug_exists", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, mock.NewMockEventRepository())
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(context.Background(), account))
		triggerRepo.CreateErr = port.ErrTriggerSlugTaken

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/triggers", triggerHandler.Create)

		slug := "taken-slug"
		resp := testApp.PerformRequestNoError(testutil.NewPostRequest(t, "/triggers", dto.CreateTriggerRequest{Name: "t", Slug: &slug}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusConflict, resp)
		var result dto.ErrorResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "slug_exists", result.Error)
		assert.Equal(t, wantMessage, result.Message)
	})

	t.Run("update returns 409 slug_exists", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, mock.NewMockEventRepository())
		account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)
		triggerRepo.UpdateErr = port.ErrTriggerSlugTaken

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)

		resp := testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), map[string]any{"slug": "taken-slug"}))
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusConflict, resp)
		var result dto.ErrorResponse
		testutil.ParseJSONResponse(t, resp, &result)
		assert.Equal(t, "slug_exists", result.Error)
		assert.Equal(t, wantMessage, result.Message)
	})
}

// TestTriggerHandler_Update_StaleVersion covers BEC-196: a PATCH carrying a version
// older than the trigger's updated_at is refused with 409 stale_update.
func TestTriggerHandler_Update_StaleVersion(t *testing.T) {
	accountRepo := mock.NewMockAccountRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	triggerHandler := setupTriggerHandler(accountRepo, triggerRepo, eventRepo)
	account, trigger := createAccountAndTrigger(t, accountRepo, triggerRepo)

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodPatch, "/triggers/:id", triggerHandler.Update)
	patch := func(req dto.UpdateTriggerRequest) *http.Response {
		return testApp.PerformRequestNoError(testutil.NewPatchRequest(t, "/triggers/"+trigger.ID.String(), req))
	}

	version := trigger.UpdatedAt
	first, second := "first", "second"

	resp := patch(dto.UpdateTriggerRequest{Name: &first, Version: &version})
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)
	var ok dto.TriggerResponse
	testutil.ParseJSONResponse(t, resp, &ok)
	assert.True(t, ok.UpdatedAt.After(version), "response carries the new version")

	resp = patch(dto.UpdateTriggerRequest{Name: &second, Version: &version})
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusConflict, resp)
	var errResp dto.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &errResp)
	assert.Equal(t, "stale_update", errResp.Error)

	// Without a version the write still applies.
	resp = patch(dto.UpdateTriggerRequest{Name: &second})
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)
}
