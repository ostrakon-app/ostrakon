package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/service"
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
// @Summary      Lister les clés API
// @Description  Retourne toutes les clés API du compte authentifié
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.APIKeyResponse  "Liste des clés API"
// @Failure      401  {object}  dto.ErrorResponse   "Non autorisé"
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
// @Summary      Créer une clé API
// @Description  Crée une nouvelle clé API avec les scopes spécifiés. La clé complète n'est affichée qu'une seule fois.
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.CreateAPIKeyRequest     true  "Détails de la clé"
// @Success      201      {object}  dto.APIKeyCreatedResponse   "Clé créée (contient la clé complète)"
// @Failure      400      {object}  dto.ErrorResponse           "Requête ou scopes invalides"
// @Failure      401      {object}  dto.ErrorResponse           "Non autorisé"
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
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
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
	})
}

// Delete handles DELETE /api/v1/keys/:id
// @Summary      Révoquer une clé API
// @Description  Révoque définitivement une clé API
// @Tags         API Keys
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "ID de la clé API"
// @Success      200  {object}  dto.SuccessResponse "Clé révoquée"
// @Failure      400  {object}  dto.ErrorResponse   "Requête invalide"
// @Failure      401  {object}  dto.ErrorResponse   "Non autorisé"
// @Failure      404  {object}  dto.ErrorResponse   "Clé non trouvée"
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

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "API key revoked successfully",
	})
}
