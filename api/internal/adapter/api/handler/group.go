package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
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
// @Summary      List groups
// @Description  Returns all groups for the authenticated account with trigger and event counts. owner=all returns the personal groups and those of every organization the account is a member of (an API key needs tenant:read on it), with owner_name naming the organization.
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner  query     string              false  "Scope the list to an owner workspace: 'personal', 'tenant:<id>' or 'all'"
// @Success      200    {array}   dto.GroupResponse   "List of groups"
// @Failure      400    {object}  dto.ErrorResponse   "Invalid owner filter"
// @Failure      401    {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403    {object}  dto.ErrorResponse   "Not a member of this tenant"
// @Failure      500    {object}  dto.ErrorResponse   "Internal error"
// @Router       /groups [get]
func (h *GroupHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	ownerFilter, err := service.ParseOwnerListFilter(c.Query("owner"), auth.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid owner filter (expected 'personal', 'tenant:<id>' or 'all')",
		})
	}
	listAll := ownerFilter != nil && ownerFilter.All

	// Tenant-scoped lists require the credential's tenant:read:<id> scope in
	// addition to the service-level membership check. JWTs have full access, so
	// the dashboard path is unchanged.
	if ownerFilter != nil && ownerFilter.OwnerType == domain.OwnerTypeTenant {
		requiredScope := domain.ScopeTenantRead(ownerFilter.OwnerID.String())
		if !auth.HasScope(requiredScope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", requiredScope),
			})
		}
	}

	var groups []*domain.Group
	var tenantNames map[uuid.UUID]string
	if listAll {
		var all *service.AllGroups
		if all, err = h.groupService.ListAll(c.Context(), service.NewAuthSubjectFromContext(auth)); err == nil {
			groups, tenantNames = all.Groups, all.TenantNames
		}
	} else if ownerFilter != nil {
		groups, err = h.groupService.ListByOwner(c.Context(), auth.AccountID, ownerFilter)
	} else {
		groups, err = h.groupService.List(c.Context(), auth.AccountID)
	}

	if err != nil {
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		slog.Error("list groups failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list groups",
		})
	}

	// Batch fetch triggers per group to get trigger counts and event counts
	response := make([]*dto.GroupResponse, len(groups))
	for i, group := range groups {
		var triggers []*domain.Trigger
		var groupErr error
		if listAll {
			triggers, groupErr = h.groupService.GetTriggersForOwner(c.Context(), group.ID, group.OwnerType, group.OwnerID)
		} else if ownerFilter != nil {
			triggers, groupErr = h.groupService.GetTriggersForOwner(c.Context(), group.ID, ownerFilter.OwnerType, ownerFilter.OwnerID)
		} else {
			triggers, groupErr = h.groupService.GetTriggers(c.Context(), auth.AccountID, group.ID)
		}
		if groupErr != nil {
			slog.Error("get triggers for group failed", "error", groupErr, "group_id", group.ID)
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
		if listAll && group.OwnerType == domain.OwnerTypeTenant {
			response[i].OwnerName = tenantNames[group.OwnerID]
		}
	}

	return c.JSON(response)
}

// Create handles POST /api/v1/groups
// @Summary      Create a group
// @Description  Creates a new group for organizing triggers. The optional owner ("personal" or "tenant:<id>") attaches the group to a tenant, which requires the tenant:write:<id> scope.
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        request  body      dto.CreateGroupRequest  true  "Group details"
// @Success      201      {object}  dto.GroupResponse       "Group created"
// @Failure      400      {object}  dto.ErrorResponse       "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse       "Not a member of this tenant or insufficient permissions"
// @Failure      409      {object}  dto.ErrorResponse       "Name already exists"
// @Failure      500      {object}  dto.ErrorResponse       "Internal error"
// @Router       /groups [post]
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

	ownerFilter, err := service.ParseOwnerFilter(req.Owner, auth.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid owner (expected 'personal' or 'tenant:<id>')",
		})
	}

	// Tenant-owned creation requires the credential's tenant:write:<id> scope in
	// addition to the service-level membership check. JWTs have full access.
	if ownerFilter != nil && ownerFilter.OwnerType == domain.OwnerTypeTenant {
		requiredScope := domain.ScopeTenantWrite(ownerFilter.OwnerID.String())
		if !auth.HasScope(requiredScope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", requiredScope),
			})
		}
	}

	group, err := h.groupService.Create(c.Context(), auth.AccountID, ownerFilter, req.Name, req.Color, req.Icon)
	if err != nil {
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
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
		slog.Error("create group failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create group",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.NewGroupResponse(group, 0, 0))
}

// Get handles GET /api/v1/groups/:id
// @Summary      Get a group
// @Description  Returns details of a specific group with trigger and event counts. Personal groups belong to their owner; tenant groups are readable by any tenant member (tenant:read:<id> scope for API keys).
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string               true  "Group ID (UUID)"
// @Success      200  {object}  dto.GroupResponse    "Group details"
// @Failure      400  {object}  dto.ErrorResponse    "Invalid group ID"
// @Failure      401  {object}  dto.ErrorResponse    "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse    "Credential lacks tenant:read:<id> for a tenant group"
// @Failure      404  {object}  dto.ErrorResponse    "Group not found or not accessible"
// @Failure      500  {object}  dto.ErrorResponse    "Internal error"
// @Router       /groups/{id} [get]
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

	if done, err := h.requireGroupReadScope(c, auth, id); done {
		return err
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
// @Summary      Update a group
// @Description  Updates a group's name, color, or icon. Tenant groups need a role that can manage triggers (not viewer) and the tenant:write:<id> scope.
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id       path      string                    true  "Group ID (UUID)"
// @Param        request  body      dto.UpdateGroupRequest    true  "Group fields to update"
// @Success      200      {object}  dto.GroupResponse         "Group updated"
// @Failure      400      {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404      {object}  dto.ErrorResponse         "Group not found"
// @Failure      409      {object}  dto.ErrorResponse         "Name already exists"
// @Failure      500      {object}  dto.ErrorResponse         "Internal error"
// @Router       /groups/{id} [patch]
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

	if done, err := h.requireGroupWriteScope(c, auth, id); done {
		return err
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
// @Summary      Delete a group
// @Description  Deletes a group (triggers are ungrouped, not deleted). Tenant groups need a role that can manage triggers (not viewer) and the tenant:write:<id> scope.
// @Tags         Groups
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string               true  "Group ID (UUID)"
// @Success      204  "No Content"
// @Failure      400  {object}  dto.ErrorResponse    "Invalid group ID"
// @Failure      401  {object}  dto.ErrorResponse    "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse    "Credential lacks tenant:write:<id> for a tenant group"
// @Failure      404  {object}  dto.ErrorResponse    "Group not found or not manageable (non-member, viewer)"
// @Failure      500  {object}  dto.ErrorResponse    "Internal error"
// @Router       /groups/{id} [delete]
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

	if done, err := h.requireGroupWriteScope(c, auth, id); done {
		return err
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

// requireGroupReadScope checks that the caller can read the group and, for a
// tenant group, that the credential carries tenant:read:<id>. Membership is
// checked first so a non-member sees a 404 rather than a scope error. It
// returns done=true with the response error when the request was answered.
func (h *GroupHandler) requireGroupReadScope(c *fiber.Ctx, auth *domain.AuthContext, id uuid.UUID) (bool, error) {
	return h.requireGroupScope(c, auth, id, domain.ActionRead)
}

// requireGroupWriteScope checks that the caller may manage the group (a viewer
// is refused with the same 404 as a non-member) and, for a tenant group, that
// the credential carries tenant:write:<id>, like tenant-owned creation.
func (h *GroupHandler) requireGroupWriteScope(c *fiber.Ctx, auth *domain.AuthContext, id uuid.UUID) (bool, error) {
	return h.requireGroupScope(c, auth, id, domain.ActionManage)
}

func (h *GroupHandler) requireGroupScope(c *fiber.Ctx, auth *domain.AuthContext, id uuid.UUID, action domain.Action) (bool, error) {
	var group *domain.Group
	var err error
	if action == domain.ActionManage {
		group, err = h.groupService.GetManageableByID(c.Context(), id, auth.AccountID)
	} else {
		group, err = h.groupService.GetAccessibleByID(c.Context(), id, auth.AccountID)
	}
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return true, c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		slog.Error("get group failed", "error", err, "group_id", id)
		return true, c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get group",
		})
	}
	if group.OwnerType == domain.OwnerTypeTenant {
		requiredScope := domain.ScopeTenantRead(group.OwnerID.String())
		if action == domain.ActionManage {
			requiredScope = domain.ScopeTenantWrite(group.OwnerID.String())
		}
		if !auth.HasScope(requiredScope) {
			return true, c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", requiredScope),
			})
		}
	}
	return false, nil
}

// GetTriggers handles GET /api/v1/groups/:id/triggers
// @Summary      Get group triggers
// @Description  Returns all triggers in a group with event counts
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string                  true  "Group ID (UUID)"
// @Success      200  {array}   dto.TriggerResponse     "List of triggers in group"
// @Failure      400  {object}  dto.ErrorResponse       "Invalid group ID"
// @Failure      401  {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      404  {object}  dto.ErrorResponse       "Group not found"
// @Failure      500  {object}  dto.ErrorResponse       "Internal error"
// @Router       /groups/{id}/triggers [get]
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

	if done, err := h.requireGroupReadScope(c, auth, id); done {
		return err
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
// @Summary      Get group stats
// @Description  Returns aggregated event statistics for all triggers in a group
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id        path      string             true   "Group ID (UUID)"
// @Param        from      query     string             false  "Start time (default: now-1h)"
// @Param        to        query     string             false  "End time (default: now)"
// @Param        interval  query     string             false  "Bucket interval (default: 1m)"
// @Param        filter    query     string             false  "JSON metadata filter"
// @Success      200       {object}  dto.GroupStatsResponse  "Group statistics"
// @Failure      400       {object}  dto.ErrorResponse       "Invalid request"
// @Failure      401       {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      404       {object}  dto.ErrorResponse       "Group not found"
// @Failure      500       {object}  dto.ErrorResponse       "Internal error"
// @Router       /groups/{id}/stats [get]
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

	if done, err := h.requireGroupReadScope(c, auth, id); done {
		return err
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

// GetGeo handles GET /api/v1/groups/:id/geo
// @Summary      Get group geo breakdown
// @Description  Returns event counts per country and per city across all triggers in a group
// @Tags         Groups
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id      path      string  true   "Group ID (UUID)"
// @Param        from    query     string  false  "Start time (default: now-24h). Supports relative time: now-1h, now-24h"
// @Param        to      query     string  false  "End time (default: now). Supports relative time"
// @Param        filter  query     string  false  "JSON metadata filter"
// @Success      200     {object}  dto.GroupGeoStatsResponse  "Geographic breakdown of group events"
// @Failure      400     {object}  dto.ErrorResponse          "Invalid request or filter format"
// @Failure      401     {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      404     {object}  dto.ErrorResponse          "Group not found"
// @Failure      500     {object}  dto.ErrorResponse          "Internal error"
// @Router       /groups/{id}/geo [get]
func (h *GroupHandler) GetGeo(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid group ID",
		})
	}

	var req dto.GeoRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	if req.From == "" {
		req.From = "now-24h"
	}
	if req.To == "" {
		req.To = "now"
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

	if done, err := h.requireGroupReadScope(c, auth, id); done {
		return err
	}

	result, err := h.groupService.GetGeo(c.Context(), auth.AccountID, id, req.From, req.To, filter)
	if err != nil {
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "group not found",
			})
		}
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		slog.Error("get group geo stats failed", "error", err, "group_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "geo_failed",
			Message: "failed to get group geo stats",
		})
	}

	return c.JSON(dto.NewGroupGeoStatsResponse(id, result))
}
