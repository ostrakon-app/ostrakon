package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// APIKeyHandler handles API key endpoints
type APIKeyHandler struct {
	apiKeyService *service.APIKeyService
}

// NewAPIKeyHandler creates a new API key handler
func NewAPIKeyHandler(apiKeyService *service.APIKeyService) *APIKeyHandler {
	return &APIKeyHandler{apiKeyService: apiKeyService}
}

// List handles GET /api/v1/keys
// @Summary      List API keys
// @Description  Returns all API keys of the authenticated account
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.APIKeyResponse  "List of API keys"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse   "Erreur interne"
// @Router       /keys [get]
func (h *APIKeyHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	keys, err := h.apiKeyService.List(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("list API keys failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list API keys",
		})
	}

	response := make([]*dto.APIKeyResponse, len(keys))
	for i, key := range keys {
		response[i] = dto.NewAPIKeyResponse(key)
	}

	return c.JSON(response)
}

// Create handles POST /api/v1/keys
// @Summary      Create an API key
// @Description  Creates a new API key with the specified scopes. Trigger scopes include trigger:create:* (create triggers only, wildcard target only; implied by trigger:manage:*). The full key is shown only once.
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.CreateAPIKeyRequest     true  "Key details"
// @Success      201      {object}  dto.APIKeyCreatedResponse   "Key created (contains the full key)"
// @Failure      400      {object}  dto.ErrorResponse           "Invalid request or scopes"
// @Failure      401      {object}  dto.ErrorResponse           "Unauthorized"
// @Failure      500      {object}  dto.ErrorResponse           "Erreur interne"
// @Router       /keys [post]
func (h *APIKeyHandler) Create(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.CreateAPIKeyRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if len(req.Scopes) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one scope is required",
		})
	}

	result, err := h.apiKeyService.Create(c.Context(), auth.AccountID, req.Name, req.Scopes)
	if err != nil {
		if errors.Is(err, service.ErrInvalidScopes) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_scopes",
				Message: "one or more scopes are invalid",
			})
		}
		if errors.Is(err, service.ErrUnauthorizedTriggerInScope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "unauthorized_trigger",
				Message: "scope references a trigger that does not belong to your account",
			})
		}
		slog.Error("create API key failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create API key",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.APIKeyCreatedResponse{
		ID:        result.ID,
		Key:       result.FullKey,
		Name:      result.Name,
		Scopes:    result.Scopes,
		CreatedAt: result.CreatedAt,
	})
}

// Delete handles DELETE /api/v1/keys/:id
// @Summary      Revoke an API key
// @Description  Permanently revokes an API key
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "API key ID"
// @Success      204  "No Content"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid request"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      404  {object}  dto.ErrorResponse   "Key not found"
// @Failure      500  {object}  dto.ErrorResponse   "Erreur interne"
// @Router       /keys/{id} [delete]
func (h *APIKeyHandler) Delete(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	keyID := c.Params("id")
	if keyID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "key ID is required",
		})
	}

	err := h.apiKeyService.Revoke(c.Context(), auth.AccountID, keyID)
	if err != nil {
		if errors.Is(err, service.ErrAPIKeyNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "API key not found",
			})
		}
		slog.Error("delete API key failed", "error", err, "key_id", keyID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete API key",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}
