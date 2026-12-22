package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// PaneHandler handles Explore pane endpoints (JWT only).
type PaneHandler struct {
	paneService *service.PaneService
}

// NewPaneHandler creates a new pane handler.
func NewPaneHandler(paneService *service.PaneService) *PaneHandler {
	return &PaneHandler{paneService: paneService}
}

// ListByTrigger handles GET /api/v1/triggers/:id/panes
// @Summary      List trigger panes
// @Description  Returns the authenticated account's Explore panes attached to a trigger. The first call of an account with the manage right on the trigger also creates its default panes (country map, punch card, plus bars and heatmap when the trigger has metadata fields), once: panes deleted later are not recreated. Other readers get only the panes they already have, possibly none.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "Trigger ID (UUID)"
// @Success      200  {array}   dto.PaneResponse    "List of panes"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid trigger ID"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse   "No access to this trigger"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /triggers/{id}/panes [get]
func (h *PaneHandler) ListByTrigger(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	panes, err := h.paneService.ListByScope(c.Context(), auth.AccountID, domain.PaneScopeTrigger, id)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(newPaneResponses(panes))
}

// ListByGroup handles GET /api/v1/groups/:id/panes
// @Summary      List group panes
// @Description  Returns the authenticated account's Explore panes attached to a group. The first call of an account with the manage right on the group also creates its default panes (country map, punch card, plus bars and heatmap when the group has metadata fields), once: panes deleted later are not recreated. Other readers get only the panes they already have, possibly none.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "Group ID (UUID)"
// @Success      200  {array}   dto.PaneResponse    "List of panes"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid group ID"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse   "No access to this group"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /groups/{id}/panes [get]
func (h *PaneHandler) ListByGroup(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	panes, err := h.paneService.ListByScope(c.Context(), auth.AccountID, domain.PaneScopeGroup, id)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(newPaneResponses(panes))
}

// ReorderByTrigger handles PUT /api/v1/triggers/:id/panes/order
// @Summary      Reorder trigger panes
// @Description  Sets the display order of the account's panes on a trigger. pane_ids lists the panes in their new order; every id must be a pane of the account on that trigger, without duplicates. Returns the trigger's panes in the new order.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                   true  "Trigger ID (UUID)"
// @Param        request  body      dto.ReorderPanesRequest  true  "Pane ids in the new order"
// @Success      200      {array}   dto.PaneResponse         "Panes in the new order"
// @Failure      400      {object}  dto.ErrorResponse        "Invalid trigger ID, empty or duplicate ids"
// @Failure      401      {object}  dto.ErrorResponse        "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse        "No access to this trigger"
// @Failure      404      {object}  dto.ErrorResponse        "A pane id is unknown or not on this trigger"
// @Failure      500      {object}  dto.ErrorResponse        "Internal error"
// @Router       /triggers/{id}/panes/order [put]
func (h *PaneHandler) ReorderByTrigger(c *fiber.Ctx) error {
	return h.reorder(c, domain.PaneScopeTrigger, "invalid trigger ID")
}

// ReorderByGroup handles PUT /api/v1/groups/:id/panes/order
// @Summary      Reorder group panes
// @Description  Sets the display order of the account's panes on a group. pane_ids lists the panes in their new order; every id must be a pane of the account on that group, without duplicates. Returns the group's panes in the new order.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                   true  "Group ID (UUID)"
// @Param        request  body      dto.ReorderPanesRequest  true  "Pane ids in the new order"
// @Success      200      {array}   dto.PaneResponse         "Panes in the new order"
// @Failure      400      {object}  dto.ErrorResponse        "Invalid group ID, empty or duplicate ids"
// @Failure      401      {object}  dto.ErrorResponse        "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse        "No access to this group"
// @Failure      404      {object}  dto.ErrorResponse        "A pane id is unknown or not on this group"
// @Failure      500      {object}  dto.ErrorResponse        "Internal error"
// @Router       /groups/{id}/panes/order [put]
func (h *PaneHandler) ReorderByGroup(c *fiber.Ctx) error {
	return h.reorder(c, domain.PaneScopeGroup, "invalid group ID")
}

func (h *PaneHandler) reorder(c *fiber.Ctx, scopeType domain.PaneScopeType, invalidIDMessage string) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: invalidIDMessage,
		})
	}

	var req dto.ReorderPanesRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	panes, err := h.paneService.Reorder(c.Context(), auth.AccountID, scopeType, id, req.PaneIDs)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(newPaneResponses(panes))
}

// ListByAccount handles GET /api/v1/panes
// @Summary      List panes
// @Description  Returns all Explore panes of the authenticated account, most recently updated first
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.PaneResponse    "List of panes"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /panes [get]
func (h *PaneHandler) ListByAccount(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	panes, err := h.paneService.ListByAccount(c.Context(), auth.AccountID)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(newPaneResponses(panes))
}

// Create handles POST /api/v1/panes
// @Summary      Create a pane
// @Description  Creates an Explore pane on a trigger or group the account can access
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.CreatePaneRequest  true  "Pane details"
// @Success      201      {object}  dto.PaneResponse       "Pane created"
// @Failure      400      {object}  dto.ErrorResponse      "Invalid request or config"
// @Failure      401      {object}  dto.ErrorResponse      "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse      "No access to this scope"
// @Failure      500      {object}  dto.ErrorResponse      "Internal error"
// @Router       /panes [post]
func (h *PaneHandler) Create(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	var req dto.CreatePaneRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	if !domain.ValidatePaneScopeType(req.ScopeType) {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "scope_type must be one of: trigger, group",
		})
	}
	if req.ScopeID == uuid.Nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "scope_id is required",
		})
	}

	pane, err := h.paneService.Create(
		c.Context(),
		auth.AccountID,
		domain.PaneScopeType(req.ScopeType),
		req.ScopeID,
		req.Name,
		req.Config,
	)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(dto.NewPaneResponse(pane))
}

// Update handles PATCH /api/v1/panes/:id
// @Summary      Update a pane
// @Description  Updates a pane's name, config, width (half or full), or public flag. public=true shows the pane to anonymous visitors of its trigger (GET /public/triggers/{id}/panes): it needs a pane of a trigger the account can manage (403 otherwise) and a config with no axis, cross axis, filter or measure key starting with _ (400); a map pane is allowed. public=false always works for the owner. An account that does not own the pane but can manage its trigger may send public=false, as the only field (a field sent as null counts as absent), to take a public pane down; anything else on the pane of another account is 404. The same config rule applies to a config change on a pane that is already public.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                 true  "Pane ID (UUID)"
// @Param        request  body      dto.UpdatePaneRequest  true  "Fields to update"
// @Success      200      {object}  dto.PaneResponse       "Pane updated"
// @Failure      400      {object}  dto.ErrorResponse      "Invalid request or config"
// @Failure      401      {object}  dto.ErrorResponse      "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse      "No right to manage the trigger of the pane"
// @Failure      404      {object}  dto.ErrorResponse      "Pane not found"
// @Failure      500      {object}  dto.ErrorResponse      "Internal error"
// @Router       /panes/{id} [patch]
func (h *PaneHandler) Update(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid pane ID",
		})
	}

	var req dto.UpdatePaneRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	if req.Name == nil && req.Config == nil && req.Width == nil && req.Public == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one field (name, config, width, public) is required",
		})
	}
	var width *domain.PaneWidth
	if req.Width != nil {
		w := domain.PaneWidth(*req.Width)
		width = &w
	}

	pane, err := h.paneService.Update(c.Context(), auth.AccountID, id, req.Name, req.Config, width, req.Public)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(dto.NewPaneResponse(pane))
}

// Delete handles DELETE /api/v1/panes/:id
// @Summary      Delete a pane
// @Description  Deletes an Explore pane owned by the account
// @Tags         Panes
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string             true  "Pane ID (UUID)"
// @Success      204  "No Content"
// @Failure      400  {object}  dto.ErrorResponse  "Invalid pane ID"
// @Failure      401  {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      404  {object}  dto.ErrorResponse  "Pane not found"
// @Failure      500  {object}  dto.ErrorResponse  "Internal error"
// @Router       /panes/{id} [delete]
func (h *PaneHandler) Delete(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid pane ID",
		})
	}

	if err := h.paneService.Delete(c.Context(), auth.AccountID, id); err != nil {
		return paneErrorResponse(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func newPaneResponses(panes []*domain.Pane) []*dto.PaneResponse {
	response := make([]*dto.PaneResponse, len(panes))
	for i, pane := range panes {
		response[i] = dto.NewPaneResponse(pane)
	}
	return response
}

func paneErrorResponse(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, service.ErrPaneNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "not_found",
			Message: "pane not found",
		})
	case errors.Is(err, service.ErrPaneForbidden):
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "forbidden",
			Message: "no access to this scope",
		})
	case errors.Is(err, service.ErrPaneInvalidScopeType),
		errors.Is(err, service.ErrPaneInvalidWidth),
		errors.Is(err, service.ErrPaneInvalidOrder),
		errors.Is(err, service.ErrPaneInvalidName),
		errors.Is(err, service.ErrPaneInvalidConfig),
		errors.Is(err, service.ErrPanePublicScope),
		errors.Is(err, service.ErrPanePublicSystemKey):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: err.Error(),
		})
	default:
		slog.Error("pane request failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "internal_error",
			Message: "pane request failed",
		})
	}
}
