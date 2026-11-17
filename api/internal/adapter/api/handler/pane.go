package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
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
// @Description  Returns the authenticated account's Explore panes attached to a trigger. The first call of an account on a trigger it can read also creates its default pinned panes (country map, punch card, plus bars and heatmap when the trigger has metadata fields), once: panes deleted later are not recreated.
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
// @Description  Returns the authenticated account's Explore panes attached to a group. The first call of an account on a group it can read also creates its default pinned panes (country map, punch card, plus bars and heatmap when the group has metadata fields), once: panes deleted later are not recreated.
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
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	panes, err := h.paneService.Reorder(c.Context(), auth.AccountID, scopeType, id, req.PaneIDs)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(newPaneResponses(panes))
}

// ListPinned handles GET /api/v1/panes/pinned
// @Summary      List pinned panes
// @Description  Returns all pinned Explore panes for the authenticated account
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.PaneResponse    "List of pinned panes"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /panes/pinned [get]
func (h *PaneHandler) ListPinned(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	panes, err := h.paneService.ListPinned(c.Context(), auth.AccountID)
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
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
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
		req.Pinned,
	)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(dto.NewPaneResponse(pane))
}

// Update handles PATCH /api/v1/panes/:id
// @Summary      Update a pane
// @Description  Updates a pane's name, config, pinned state, or width (half or full)
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                 true  "Pane ID (UUID)"
// @Param        request  body      dto.UpdatePaneRequest  true  "Fields to update"
// @Success      200      {object}  dto.PaneResponse       "Pane updated"
// @Failure      400      {object}  dto.ErrorResponse      "Invalid request or config"
// @Failure      401      {object}  dto.ErrorResponse      "Unauthorized"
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
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}
	if req.Name == nil && req.Config == nil && req.Pinned == nil && req.Width == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one field (name, config, pinned, width) is required",
		})
	}
	var width *domain.PaneWidth
	if req.Width != nil {
		w := domain.PaneWidth(*req.Width)
		width = &w
	}

	pane, err := h.paneService.Update(c.Context(), auth.AccountID, id, req.Name, req.Config, req.Pinned, width)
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

// Pin handles POST /api/v1/panes/:id/pin
// @Summary      Pin or unpin a pane
// @Description  Sets the pinned state of a pane. When pinned is omitted, the current state is toggled.
// @Tags         Panes
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string              true   "Pane ID (UUID)"
// @Param        request  body      dto.PinPaneRequest  false  "Pinned state (omit to toggle)"
// @Success      200      {object}  dto.PaneResponse    "Pane updated"
// @Failure      400      {object}  dto.ErrorResponse   "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      404      {object}  dto.ErrorResponse   "Pane not found"
// @Failure      500      {object}  dto.ErrorResponse   "Internal error"
// @Router       /panes/{id}/pin [post]
func (h *PaneHandler) Pin(c *fiber.Ctx) error {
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

	var req dto.PinPaneRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid request body",
			})
		}
	}

	pane, err := h.paneService.SetPinned(c.Context(), auth.AccountID, id, req.Pinned)
	if err != nil {
		return paneErrorResponse(c, err)
	}
	return c.JSON(dto.NewPaneResponse(pane))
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
		errors.Is(err, service.ErrPaneInvalidConfig):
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
