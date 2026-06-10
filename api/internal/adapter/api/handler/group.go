package handler

import (
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/core/service"
)

// GroupHandler handles group endpoints
type GroupHandler struct {
	groupService *service.GroupService
	eventRepo    port.EventRepository
}

// NewGroupHandler creates a new group handler
func NewGroupHandler(groupService *service.GroupService, eventRepo port.EventRepository) *GroupHandler {
	return &GroupHandler{
		groupService: groupService,
		eventRepo:    eventRepo,
	}
}

// List handles GET /api/v1/groups
func (h *GroupHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	groups, err := h.groupService.List(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("list groups failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list groups",
		})
	}

	// Batch fetch triggers per group to get trigger counts and event counts
	response := make([]*dto.GroupResponse, len(groups))
	for i, group := range groups {
		triggers, err := h.groupService.GetTriggers(c.Context(), auth.AccountID, group.ID)
		if err != nil {
			slog.Error("get triggers for group failed", "error", err, "group_id", group.ID)
			triggers = nil
		}

		triggerCount := len(triggers)
		var totalEvents int64

		if triggerCount > 0 {
			triggerIDs := make([]uuid.UUID, triggerCount)
			for j, t := range triggers {
				triggerIDs[j] = t.ID
			}
			eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)
			for _, count := range eventCounts {
				totalEvents += count
			}
		}

		response[i] = dto.NewGroupResponse(group, triggerCount, totalEvents)
	}

	return c.JSON(response)
}

// Create handles POST /api/v1/groups
func (h *GroupHandler) Create(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.CreateGroupRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "name is required",
		})
	}

	group, err := h.groupService.Create(c.Context(), auth.AccountID, req.Name, req.Color, req.Icon)
	if err != nil {
		if errors.Is(err, service.ErrGroupNameExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "name_exists",
				Message: "a group with this name already exists",
			})
		}
		if errors.Is(err, service.ErrGroupInvalidColor) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid hex color format (e.g. #a855f7)",
			})
		}
		if errors.Is(err, service.ErrGroupInvalidIcon) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "icon is required",
			})
		}
		slog.Error("create group failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create group",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.NewGroupResponse(group, 0, 0))
}

// Get handles GET /api/v1/groups/:id
func (h *GroupHandler) Get(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	group, err := h.groupService.GetByIDForAccount(c.Context(), id, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		slog.Error("get group failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get group",
		})
	}

	triggers, err := h.groupService.GetTriggers(c.Context(), auth.AccountID, group.ID)
	if err != nil {
		slog.Error("get triggers for group failed", "error", err, "group_id", group.ID)
		triggers = nil
	}

	triggerCount := len(triggers)
	var totalEvents int64

	if triggerCount > 0 {
		triggerIDs := make([]uuid.UUID, triggerCount)
		for i, t := range triggers {
			triggerIDs[i] = t.ID
		}
		eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)
		for _, count := range eventCounts {
			totalEvents += count
		}
	}

	return c.JSON(dto.NewGroupResponse(group, triggerCount, totalEvents))
}

// Update handles PATCH /api/v1/groups/:id
func (h *GroupHandler) Update(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	var req dto.UpdateGroupRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	if req.Name == nil && req.Color == nil && req.Icon == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one field (name, color, icon) is required",
		})
	}

	group, err := h.groupService.Update(c.Context(), auth.AccountID, id, req.Name, req.Color, req.Icon)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		if errors.Is(err, service.ErrGroupNameExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "name_exists",
				Message: "a group with this name already exists",
			})
		}
		if errors.Is(err, service.ErrGroupInvalidColor) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid hex color format (e.g. #a855f7)",
			})
		}
		if errors.Is(err, service.ErrGroupInvalidIcon) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "icon is required",
			})
		}
		slog.Error("update group failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "update_failed",
			Message: "failed to update group",
		})
	}

	triggers, err := h.groupService.GetTriggers(c.Context(), auth.AccountID, group.ID)
	if err != nil {
		triggers = nil
	}

	triggerCount := len(triggers)
	var totalEvents int64

	if triggerCount > 0 {
		triggerIDs := make([]uuid.UUID, triggerCount)
		for i, t := range triggers {
			triggerIDs[i] = t.ID
		}
		eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)
		for _, count := range eventCounts {
			totalEvents += count
		}
	}

	return c.JSON(dto.NewGroupResponse(group, triggerCount, totalEvents))
}

// Delete handles DELETE /api/v1/groups/:id
func (h *GroupHandler) Delete(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	err = h.groupService.Delete(c.Context(), auth.AccountID, id)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		slog.Error("delete group failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete group",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// GetTriggers handles GET /api/v1/groups/:id/triggers
func (h *GroupHandler) GetTriggers(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	triggers, err := h.groupService.GetTriggers(c.Context(), auth.AccountID, id)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		slog.Error("get group triggers failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get group triggers",
		})
	}

	// Batch fetch event counts
	triggerIDs := make([]uuid.UUID, len(triggers))
	for i, t := range triggers {
		triggerIDs[i] = t.ID
	}

	var eventCounts map[uuid.UUID]int64
	if len(triggerIDs) > 0 {
		eventCounts, _ = h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)
	}

	response := make([]*dto.TriggerResponse, len(triggers))
	for i, trigger := range triggers {
		var totalEvents *int64
		if eventCounts != nil {
			if count, ok := eventCounts[trigger.ID]; ok {
				totalEvents = &count
			}
		}
		response[i] = dto.NewTriggerResponse(trigger, nil, totalEvents)
	}

	return c.JSON(response)
}

// GetStats handles GET /api/v1/groups/:id/stats
func (h *GroupHandler) GetStats(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	var req dto.StatsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Interval == "" {
		req.Interval = "1m"
	}

	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	result, err := h.groupService.GetStats(c.Context(), auth.AccountID, id, req.From, req.To, req.Interval, filter)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		slog.Error("get group stats failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "stats_failed",
			Message: "failed to get group stats",
		})
	}

	return c.JSON(dto.NewGroupStatsResponse(id, result))
}
