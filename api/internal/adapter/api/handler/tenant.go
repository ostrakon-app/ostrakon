package handler

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// TenantHandler handles tenant endpoints
type TenantHandler struct {
	tenantService *service.TenantService
}

// NewTenantHandler creates a new tenant handler
func NewTenantHandler(tenantService *service.TenantService) *TenantHandler {
	return &TenantHandler{tenantService: tenantService}
}

// --- Tenant CRUD ---

// List handles GET /api/v1/tenants
// @Summary      List tenants
// @Description  Returns all tenants where the authenticated account is a member, each with the account's role in it
// @Tags         Tenants
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.TenantWithRoleResponse  "List of tenants with the caller's role"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /tenants [get]
func (h *TenantHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenants, err := h.tenantService.List(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("list tenants failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list tenants",
		})
	}

	response := make([]*dto.TenantWithRoleResponse, len(tenants))
	for i, item := range tenants {
		response[i] = dto.NewTenantWithRoleResponseFromRole(item.Tenant, item.Role)
	}

	return c.JSON(response)
}

// Create handles POST /api/v1/tenants
// @Summary      Create a tenant
// @Description  Creates a new tenant. The authenticated account becomes the owner.
// @Tags         Tenants
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.CreateTenantRequest  true  "Tenant details"
// @Success      201      {object}  dto.TenantResponse       "Tenant created"
// @Failure      400      {object}  dto.ErrorResponse        "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse        "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse        "Tenant limit reached"
// @Failure      409      {object}  dto.ErrorResponse        "Slug already exists"
// @Failure      500      {object}  dto.ErrorResponse        "Internal error"
// @Router       /tenants [post]
func (h *TenantHandler) Create(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.CreateTenantRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "name is required",
		})
	}

	tenant, err := h.tenantService.Create(c.Context(), auth.AccountID, req.Name, req.Slug, req.Description, req.Color)
	if err != nil {
		if errors.Is(err, service.ErrTenantLimitReached) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "limit_reached",
				Message: "tenant limit reached for your plan",
			})
		}
		if errors.Is(err, service.ErrTenantSlugExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "slug_exists",
				Message: "a tenant with this slug already exists",
			})
		}
		if errors.Is(err, service.ErrInvalidSlug) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "slug must be 3-50 lowercase alphanumeric characters with hyphens",
			})
		}
		if errors.Is(err, service.ErrInvalidColor) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "color must be a hex value like #6366f1",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create tenant",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.NewTenantResponse(tenant))
}

// Get handles GET /api/v1/tenants/:id
// @Summary      Get a tenant
// @Description  Returns details of a specific tenant (must be a member)
// @Tags         Tenants
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string                     true  "Tenant ID (UUID)"
// @Success      200  {object}  dto.TenantWithRoleResponse "Tenant details with user's role"
// @Failure      400  {object}  dto.ErrorResponse          "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse          "Not a member"
// @Failure      404  {object}  dto.ErrorResponse          "Tenant not found"
// @Failure      500  {object}  dto.ErrorResponse          "Internal error"
// @Router       /tenants/{id} [get]
func (h *TenantHandler) Get(c *fiber.Ctx) error {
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
			Message: "invalid tenant ID",
		})
	}

	tenant, member, err := h.tenantService.GetByIDForAccount(c.Context(), id, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get tenant",
		})
	}

	return c.JSON(dto.NewTenantWithRoleResponse(tenant, member))
}

// Update handles PATCH /api/v1/tenants/:id
// @Summary      Update a tenant
// @Description  Updates tenant details. Requires admin or owner role.
// @Tags         Tenants
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                    true  "Tenant ID (UUID)"
// @Param        request  body      dto.UpdateTenantRequest   true  "Updated details"
// @Success      200      {object}  dto.TenantResponse        "Updated tenant"
// @Failure      400      {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse         "Insufficient permissions"
// @Failure      404      {object}  dto.ErrorResponse         "Tenant not found"
// @Failure      500      {object}  dto.ErrorResponse         "Internal error"
// @Router       /tenants/{id} [patch]
func (h *TenantHandler) Update(c *fiber.Ctx) error {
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
			Message: "invalid tenant ID",
		})
	}

	var req dto.UpdateTenantRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.Name == nil && req.Description == nil && req.Color == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one field (name, description or color) is required",
		})
	}

	tenant, err := h.tenantService.Update(c.Context(), auth.AccountID, id, req.Name, req.Description, req.Color)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		if errors.Is(err, service.ErrInvalidColor) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "color must be a hex value like #6366f1",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "update_failed",
			Message: "failed to update tenant",
		})
	}

	return c.JSON(dto.NewTenantResponse(tenant))
}

// Delete handles DELETE /api/v1/tenants/:id
// @Summary      Delete a tenant
// @Description  Deletes a tenant. Owner only. With transfer_triggers=true its triggers move to the owner's personal account (private, out of any group); with false (the default when the body is omitted) they are deleted with their events, panes and access grants. Returns 409 trigger_name_conflict, with the colliding names, when a transferred trigger shares its name with one the owner already has; nothing is changed.
// @Tags         Tenants
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                  true  "Tenant ID (UUID)"
// @Param        request  body      dto.DeleteTenantRequest false "Delete options"
// @Success      204      "No Content"
// @Failure      400      {object}  dto.ErrorResponse       "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse       "Not the owner"
// @Failure      404      {object}  dto.ErrorResponse       "Tenant not found"
// @Failure      409      {object}  dto.TriggerNameConflictResponse "Trigger name conflict on transfer"
// @Failure      500      {object}  dto.ErrorResponse       "Internal error"
// @Router       /tenants/{id} [delete]
func (h *TenantHandler) Delete(c *fiber.Ctx) error {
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
			Message: "invalid tenant ID",
		})
	}

	var req dto.DeleteTenantRequest
	// Optional body: a missing or malformed one is ignored, an unknown field is not.
	if err := bindJSON(c, &req); err != nil {
		var unknown *unknownFieldError
		if errors.As(err, &unknown) {
			return bindError(c, err)
		}
	}

	err = h.tenantService.Delete(c.Context(), auth.AccountID, id, req.TransferTriggers)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "only the owner can delete a tenant",
			})
		}
		var conflict *service.TransferNameConflictError
		if errors.As(err, &conflict) {
			return c.Status(fiber.StatusConflict).JSON(dto.TriggerNameConflictResponse{
				Error:   "trigger_name_conflict",
				Message: "trigger names already used by the owner",
				Names:   conflict.Names,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete tenant",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// --- Member Management ---

// ListMembers handles GET /api/v1/tenants/:id/members
// @Summary      List members
// @Description  Returns all members of a tenant
// @Tags         Tenant Members
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string                     true  "Tenant ID (UUID)"
// @Success      200  {array}   dto.TenantMemberResponse   "List of members"
// @Failure      400  {object}  dto.ErrorResponse          "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse          "Not a member"
// @Failure      404  {object}  dto.ErrorResponse          "Tenant not found"
// @Failure      500  {object}  dto.ErrorResponse          "Internal error"
// @Router       /tenants/{id}/members [get]
func (h *TenantHandler) ListMembers(c *fiber.Ctx) error {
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
			Message: "invalid tenant ID",
		})
	}

	members, err := h.tenantService.ListMembers(c.Context(), auth.AccountID, id)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list members",
		})
	}

	response := make([]*dto.TenantMemberResponse, len(members))
	for i, member := range members {
		response[i] = dto.NewTenantMemberResponse(member)
	}

	return c.JSON(response)
}

// UpdateMemberRole handles PATCH /api/v1/tenants/:id/members/:mid
// @Summary      Update member role
// @Description  Updates a member's role. Requires admin or owner role.
// @Tags         Tenant Members
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                     true  "Tenant ID (UUID)"
// @Param        mid      path      string                     true  "Member ID (UUID)"
// @Param        request  body      dto.UpdateMemberRoleRequest true "New role"
// @Success      200      {object}  dto.TenantMemberResponse   "Updated member"
// @Failure      400      {object}  dto.ErrorResponse          "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse          "Insufficient permissions"
// @Failure      404      {object}  dto.ErrorResponse          "Member not found"
// @Failure      500      {object}  dto.ErrorResponse          "Internal error"
// @Router       /tenants/{id}/members/{mid} [patch]
func (h *TenantHandler) UpdateMemberRole(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	memberID, err := uuid.Parse(c.Params("mid"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid member ID",
		})
	}

	var req dto.UpdateMemberRoleRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Validate role
	role := domain.TenantRole(req.Role)
	if !role.IsValid() {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid role, must be: admin, member, or viewer",
		})
	}

	member, err := h.tenantService.UpdateMemberRole(c.Context(), auth.AccountID, tenantID, memberID, role)
	if err != nil {
		if errors.Is(err, service.ErrMemberNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "member not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		if errors.Is(err, service.ErrCannotChangeOwnerRole) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "cannot change owner's role",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "update_failed",
			Message: "failed to update member role",
		})
	}

	return c.JSON(dto.NewTenantMemberResponse(member))
}

// RemoveMember handles DELETE /api/v1/tenants/:id/members/:mid
// @Summary      Remove a member
// @Description  Removes a member from the tenant. Requires admin or owner role.
// @Tags         Tenant Members
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "Tenant ID (UUID)"
// @Param        mid  path      string              true  "Member ID (UUID)"
// @Success      200  {object}  dto.SuccessResponse "Member removed"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse   "Insufficient permissions or trying to remove owner"
// @Failure      404  {object}  dto.ErrorResponse   "Member not found"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /tenants/{id}/members/{mid} [delete]
func (h *TenantHandler) RemoveMember(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	memberID, err := uuid.Parse(c.Params("mid"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid member ID",
		})
	}

	err = h.tenantService.RemoveMember(c.Context(), auth.AccountID, tenantID, memberID)
	if err != nil {
		if errors.Is(err, service.ErrMemberNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "member not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		if errors.Is(err, service.ErrCannotRemoveOwner) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "cannot remove the owner from tenant",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to remove member",
		})
	}

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "member removed successfully",
	})
}

// Leave handles POST /api/v1/tenants/:id/leave
// @Summary      Leave a tenant
// @Description  Allows the authenticated user to leave a tenant (owner cannot leave)
// @Tags         Tenant Members
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "Tenant ID (UUID)"
// @Success      200  {object}  dto.SuccessResponse "Left successfully"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse   "Owner cannot leave"
// @Failure      404  {object}  dto.ErrorResponse   "Tenant not found"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /tenants/{id}/leave [post]
func (h *TenantHandler) Leave(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	err = h.tenantService.LeaveTenant(c.Context(), auth.AccountID, tenantID)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		if errors.Is(err, service.ErrCannotRemoveOwner) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "owner cannot leave, transfer ownership or delete the tenant",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "leave_failed",
			Message: "failed to leave tenant",
		})
	}

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "left tenant successfully",
	})
}

// --- Invitation Management ---

// ListInvitations handles GET /api/v1/tenants/:id/invitations
// @Summary      List invitations
// @Description  Returns all invitations for a tenant. Requires admin or owner role.
// @Tags         Tenant Invitations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string                        true  "Tenant ID (UUID)"
// @Success      200  {array}   dto.TenantInvitationResponse  "List of invitations"
// @Failure      400  {object}  dto.ErrorResponse             "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse             "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse             "Insufficient permissions"
// @Failure      404  {object}  dto.ErrorResponse             "Tenant not found"
// @Failure      500  {object}  dto.ErrorResponse             "Internal error"
// @Router       /tenants/{id}/invitations [get]
func (h *TenantHandler) ListInvitations(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	invitations, err := h.tenantService.ListInvitations(c.Context(), auth.AccountID, tenantID)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list invitations",
		})
	}

	response := make([]*dto.TenantInvitationResponse, len(invitations))
	for i, inv := range invitations {
		resp := dto.NewTenantInvitationResponse(inv)
		resp.TokenPreview = tokenPreview(inv.Token)
		resp.Token = "" // Never expose full token in list responses
		response[i] = resp
	}

	return c.JSON(response)
}

// CreateInvitation handles POST /api/v1/tenants/:id/invitations
// @Summary      Create an invitation
// @Description  Creates a new invitation link. Requires admin or owner role. The expires_in field is in hours (1 to 720, default 168), not seconds.
// @Tags         Tenant Invitations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                        true  "Tenant ID (UUID)"
// @Param        request  body      dto.CreateTenantInvitationRequest   true  "Invitation details"
// @Success      201      {object}  dto.TenantInvitationResponse  "Invitation created"
// @Failure      400      {object}  dto.ErrorResponse             "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse             "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse             "Insufficient permissions"
// @Failure      404      {object}  dto.ErrorResponse             "Tenant not found"
// @Failure      500      {object}  dto.ErrorResponse             "Internal error"
// @Router       /tenants/{id}/invitations [post]
func (h *TenantHandler) CreateInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	var req dto.CreateTenantInvitationRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Default role is member
	role := domain.TenantRoleMember
	if req.Role != "" {
		role = domain.TenantRole(req.Role)
		if !role.IsValid() || role == domain.TenantRoleOwner {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid role, must be: admin, member, or viewer",
			})
		}
	}

	// expires_in is in hours: omitted or 0 means the 7 day default, otherwise 1 to 720 (30 days)
	if req.ExpiresIn < 0 || req.ExpiresIn > 720 {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "expires_in must be between 1 and 720 hours",
		})
	}
	expiresIn := time.Duration(req.ExpiresIn) * time.Hour
	if expiresIn == 0 {
		expiresIn = 168 * time.Hour
	}

	invitation, err := h.tenantService.CreateInvitation(c.Context(), auth.AccountID, tenantID, role, expiresIn)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create invitation",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.NewTenantInvitationResponse(invitation))
}

// RevokeInvitation handles DELETE /api/v1/tenants/:id/invitations/:iid
// @Summary      Revoke an invitation
// @Description  Revokes an invitation. Requires admin or owner role.
// @Tags         Tenant Invitations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string              true  "Tenant ID (UUID)"
// @Param        iid  path      string              true  "Invitation ID (UUID)"
// @Success      204  "No Content"
// @Failure      400  {object}  dto.ErrorResponse   "Invalid ID"
// @Failure      401  {object}  dto.ErrorResponse   "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse   "Insufficient permissions"
// @Failure      404  {object}  dto.ErrorResponse   "Invitation not found"
// @Failure      500  {object}  dto.ErrorResponse   "Internal error"
// @Router       /tenants/{id}/invitations/{iid} [delete]
func (h *TenantHandler) RevokeInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid tenant ID",
		})
	}

	invitationID, err := uuid.Parse(c.Params("iid"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid invitation ID",
		})
	}

	err = h.tenantService.RevokeInvitation(c.Context(), auth.AccountID, tenantID, invitationID)
	if err != nil {
		if errors.Is(err, service.ErrTenantNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "tenant not found",
			})
		}
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions",
			})
		}
		if errors.Is(err, service.ErrInvitationNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "invitation not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "revoke_failed",
			Message: "failed to revoke invitation",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// GetInvitationByToken handles GET /api/v1/tenants/invitations/:token
// @Summary      Preview an invitation
// @Description  Returns invitation details (for preview before accepting). Requires a logged-in account (JWT or API key): the tenant name and the inviter display name are not exposed to whoever holds the token.
// @Tags         Tenant Invitations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        token  path      string                        true  "Invitation token"
// @Success      200    {object}  dto.InvitationPreviewResponse "Invitation preview"
// @Failure      400    {object}  dto.ErrorResponse             "Invalid token"
// @Failure      401    {object}  dto.ErrorResponse             "Unauthorized"
// @Failure      404    {object}  dto.ErrorResponse             "Invitation not found or expired"
// @Failure      410    {object}  dto.ErrorResponse             "Invitation already used"
// @Failure      500    {object}  dto.ErrorResponse             "Internal error"
// @Router       /tenants/invitations/{token} [get]
func (h *TenantHandler) GetInvitationByToken(c *fiber.Ctx) error {
	token := c.Params("token")
	if token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "token is required",
		})
	}

	invitation, tenant, err := h.tenantService.GetInvitationByToken(c.Context(), token)
	if err != nil {
		if errors.Is(err, service.ErrInvitationNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "invitation not found",
			})
		}
		if errors.Is(err, service.ErrInvitationExpired) {
			return c.Status(fiber.StatusGone).JSON(dto.ErrorResponse{
				Error:   "expired",
				Message: "invitation has expired",
			})
		}
		if errors.Is(err, service.ErrInvitationAlreadyUsed) {
			return c.Status(fiber.StatusGone).JSON(dto.ErrorResponse{
				Error:   "already_used",
				Message: "invitation has already been used",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get invitation",
		})
	}

	return c.JSON(dto.NewInvitationPreviewResponse(invitation, tenant))
}

// AcceptInvitation handles POST /api/v1/tenants/invitations/:token/accept
// @Summary      Accept an invitation
// @Description  Accepts an invitation and joins the tenant
// @Tags         Tenant Invitations
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        token  path      string                    true  "Invitation token"
// @Success      200    {object}  dto.TenantMemberResponse  "Membership created"
// @Failure      400    {object}  dto.ErrorResponse         "Invalid token"
// @Failure      401    {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404    {object}  dto.ErrorResponse         "Invitation not found or expired"
// @Failure      409    {object}  dto.ErrorResponse         "Already a member"
// @Failure      410    {object}  dto.ErrorResponse         "Invitation already used"
// @Failure      500    {object}  dto.ErrorResponse         "Internal error"
// @Router       /tenants/invitations/{token}/accept [post]
func (h *TenantHandler) AcceptInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	token := c.Params("token")
	if token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "token is required",
		})
	}

	member, err := h.tenantService.AcceptInvitation(c.Context(), auth.AccountID, token)
	if err != nil {
		if errors.Is(err, service.ErrInvitationNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "invitation not found",
			})
		}
		if errors.Is(err, service.ErrInvitationExpired) {
			return c.Status(fiber.StatusGone).JSON(dto.ErrorResponse{
				Error:   "expired",
				Message: "invitation has expired",
			})
		}
		if errors.Is(err, service.ErrInvitationAlreadyUsed) {
			return c.Status(fiber.StatusGone).JSON(dto.ErrorResponse{
				Error:   "already_used",
				Message: "invitation has already been used",
			})
		}
		if errors.Is(err, service.ErrAlreadyMember) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "already_member",
				Message: "you are already a member of this tenant",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "accept_failed",
			Message: "failed to accept invitation",
		})
	}

	return c.JSON(dto.NewTenantMemberResponse(member))
}

// --- Trigger Transfer ---

// TransferTrigger handles POST /api/v1/triggers/:id/transfer
// @Summary      Transfer a trigger
// @Description  Transfers a trigger between account and tenant
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                     true  "Trigger ID (UUID)"
// @Param        request  body      dto.TransferTriggerRequest true  "Transfer details"
// @Success      200      {object}  dto.SuccessResponse        "Transfer successful"
// @Failure      400      {object}  dto.ErrorResponse          "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse          "Insufficient permissions"
// @Failure      404      {object}  dto.ErrorResponse          "Trigger not found"
// @Failure      500      {object}  dto.ErrorResponse          "Internal error"
// @Router       /triggers/{id}/transfer [post]
func (h *TenantHandler) TransferTrigger(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	triggerID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	var req dto.TransferTriggerRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.TargetType != "account" && req.TargetType != "tenant" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "target_type must be 'account' or 'tenant'",
		})
	}

	if req.TargetID == uuid.Nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "target_id is required",
		})
	}

	if req.TargetType == "tenant" {
		err = h.tenantService.TransferTriggerToTenant(c.Context(), auth.AccountID, triggerID, req.TargetID)
	} else {
		err = h.tenantService.TransferTriggerToAccount(c.Context(), auth.AccountID, triggerID, req.TargetID)
	}

	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrAccountNotFound) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "target account not found",
			})
		}
		if errors.Is(err, service.ErrTriggerTransferForbidden) || errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "insufficient permissions to transfer trigger",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "transfer_failed",
			Message: "failed to transfer trigger",
		})
	}

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "trigger transferred successfully",
	})
}
