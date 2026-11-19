package handler_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// setupAPIKeyHandler creates an API key handler with mock repositories.
func setupAPIKeyHandler(apiKeyRepo *mock.MockAPIKeyRepository, triggerRepo *mock.MockTriggerRepository) *handler.APIKeyHandler {
	apiKeyService := service.NewAPIKeyService(apiKeyRepo, triggerRepo)
	return handler.NewAPIKeyHandler(apiKeyService)
}

func TestAPIKeyHandler_List(t *testing.T) {
	t.Run("returns empty list when no keys exist", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/keys", apiKeyHandler.List)

		req := testutil.NewGetRequest("/keys")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result []*dto.APIKeyResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.Empty(t, result)
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/keys", apiKeyHandler.List)

		req := testutil.NewGetRequest("/keys")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}

func TestAPIKeyHandler_Create(t *testing.T) {
	t.Run("creates API key with valid scopes", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/keys", apiKeyHandler.Create)

		req := testutil.NewPostRequest(t, "/keys", dto.CreateAPIKeyRequest{
			Name:   "Test Key",
			Scopes: []string{"trigger:write:*"},
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusCreated, resp)

		var result dto.APIKeyCreatedResponse
		testutil.ParseJSONResponse(t, resp, &result)

		assert.NotEmpty(t, result.Key, "Full key should be returned on creation")
		assert.Equal(t, "Test Key", result.Name)
		assert.Contains(t, result.Scopes, "trigger:write:*")

		stored, err := apiKeyRepo.GetByID(context.Background(), result.ID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.False(t, result.CreatedAt.IsZero(), "created_at must be the real creation time")
		assert.WithinDuration(t, time.Now(), result.CreatedAt, time.Minute)
		assert.True(t, stored.CreatedAt.Equal(result.CreatedAt), "response created_at must equal the stored value")
	})

	t.Run("returns 400 when scopes are empty", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/keys", apiKeyHandler.Create)

		req := testutil.NewPostRequest(t, "/keys", dto.CreateAPIKeyRequest{
			Name:   "No Scopes Key",
			Scopes: []string{},
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 400 for invalid scopes", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodPost, "/keys", apiKeyHandler.Create)

		req := testutil.NewPostRequest(t, "/keys", dto.CreateAPIKeyRequest{
			Name:   "Bad Scopes Key",
			Scopes: []string{"invalid:scope:format"},
		})
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_scopes")
	})
}

func TestAPIKeyHandler_Delete(t *testing.T) {
	t.Run("deletes API key successfully", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		// Create a key directly in the repo
		keyID := "test-key-id"
		apiKey := factory.NewAPIKeyBuilder().
			WithID(keyID).
			WithAccountID(account.ID).
			Build()
		require.NoError(t, apiKeyRepo.Create(context.Background(), apiKey))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/keys/:id", apiKeyHandler.Delete)

		req := testutil.NewDeleteRequest("/keys/" + keyID)
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNoContent, resp)
	})

	t.Run("returns 404 for non-existent key", func(t *testing.T) {
		apiKeyRepo := mock.NewMockAPIKeyRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		apiKeyHandler := setupAPIKeyHandler(apiKeyRepo, triggerRepo)

		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodDelete, "/keys/:id", apiKeyHandler.Delete)

		req := testutil.NewDeleteRequest("/keys/non-existent-key")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusNotFound, resp)
		testutil.AssertErrorResponse(t, resp, "not_found")
	})
}
