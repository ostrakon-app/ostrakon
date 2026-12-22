package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// PublicPaneHandler handles the anonymous pane endpoints of a public trigger.
type PublicPaneHandler struct {
	paneService *service.PublicPaneService
}

// NewPublicPaneHandler creates a new public pane handler.
func NewPublicPaneHandler(paneService *service.PublicPaneService) *PublicPaneHandler {
	return &PublicPaneHandler{paneService: paneService}
}

// ListByTrigger handles GET /api/v1/public/triggers/:id/panes
// @Summary      Public panes of a public trigger
// @Description  Returns the panes the managers of a public trigger made public, in display order (position), without authentication. A pane carries no owner, but its name and its whole config (axes, measure, filter values included) are published as stored. A pane whose stored config reads a server-generated key is left out, and so is a pane whose owner no longer can manage the trigger (it shows again if the right is given back). Each pane is read through GET /public/panes/{id}/data, except a map pane, which reads GET /public/triggers/{id}/geo. 404 when the trigger is private or unknown, or when public triggers are disabled on the instance.
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id   path      string                   true  "Trigger ID (UUID)"
// @Success      200  {array}   dto.PublicPaneResponse   "Public panes"
// @Failure      400  {object}  dto.ErrorResponse        "Invalid trigger ID"
// @Failure      404  {object}  dto.ErrorResponse        "Trigger not found or not public"
// @Failure      500  {object}  dto.ErrorResponse        "Internal error"
// @Router       /public/triggers/{id}/panes [get]
func (h *PublicPaneHandler) ListByTrigger(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	panes, err := h.paneService.ListByTrigger(c.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		slog.Error("list public panes failed", "error", err, "trigger_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list panes",
		})
	}
	response := make([]*dto.PublicPaneResponse, len(panes))
	for i, pane := range panes {
		response[i] = dto.NewPublicPaneResponse(pane)
	}
	return c.JSON(response)
}

// GetData handles GET /api/v1/public/panes/:id/data
// @Summary      Data of a public pane
// @Description  Computes the breakdown of a public pane of a public trigger from its stored config (axis, cross axis, measure and filter): the visitor passes none of them, same response as GET /events/breakdown. The window is the pane range when it has one, otherwise from and to (default: the last 24 hours); in both cases it is bounded to the last 30 days before now: from is moved up to now-30d when older, and a window that ends before that is 400. tz is the time zone of the hour and weekday axes (default UTC). A map pane has no breakdown (400): it reads GET /public/triggers/{id}/geo. A visitor IP runs at most 2 of these calls at once (429 beyond), all visitors 16. 404 when the pane is not public, its trigger is not public, its owner can no longer manage the trigger, or public triggers are disabled on the instance.
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id    path      string  true   "Pane ID (UUID)"
// @Param        from  query     string  false  "Start, for a pane without range (default: now-24h). Supports relative time: now-1h"
// @Param        to    query     string  false  "End, for a pane without range (default: now). Supports relative time"
// @Param        tz    query     string  false  "IANA time zone for hour and weekday (default: UTC)"
// @Success      200   {object}  dto.ScopedBreakdownResponse  "Breakdown"
// @Failure      400   {object}  dto.ErrorResponse            "Invalid request, or map pane"
// @Failure      404   {object}  dto.ErrorResponse            "Pane not found or not public"
// @Failure      429   {object}  dto.ErrorResponse            "Too many concurrent calls"
// @Failure      500   {object}  dto.ErrorResponse            "Internal error"
// @Failure      503   {object}  dto.ErrorResponse            "Timeout"
// @Router       /public/panes/{id}/data [get]
func (h *PublicPaneHandler) GetData(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid pane ID",
		})
	}

	result, err := h.paneService.GetData(c.Context(), middleware.GetClientIP(c), id, c.Query("from"), c.Query("to"), c.Query("tz"))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrPaneNotFound):
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "pane not found or not public",
			})
		case errors.Is(err, service.ErrPublicPaneMap):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: err.Error(),
			})
		case errors.Is(err, service.ErrPanePublicSystemKey):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "this pane reads a server-generated key and cannot be public",
			})
		}
		if resp, handled := scopedMetadataError(c, err); handled {
			return resp
		}
		slog.Error("get public pane data failed", "error", err, "pane_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "breakdown_failed",
			Message: "failed to get pane data",
		})
	}
	return c.JSON(dto.NewScopedBreakdownResponse(result))
}
