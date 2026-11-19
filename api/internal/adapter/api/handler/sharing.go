package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/service"
)

// SharingHandler handles trigger sharing endpoints
type SharingHandler struct {
	permissionService *service.PermissionService
}

// NewSharingHandler creates a new sharing handler
func NewSharingHandler(permissionService *service.PermissionService) *SharingHandler {
	return &SharingHandler{permissionService: permissionService}
}

// GrantAccess handles POST /api/v1/triggers/:id/access
// @Summary      Grant access to a trigger
// @Description  Grants access to a trigger for another account
// @Tags         Sharing
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                   true  "Trigger ID (UUID)"
// @Param        request  body      dto.GrantAccessRequest   true  "Access grant details"
// @Success      201      {object}  dto.TriggerAccessResponse
// @Failure      400      {object}  dto.ErrorResponse
// @Failure      401      {object}  dto.ErrorResponse
// @Failure      403      {object}  dto.ErrorResponse
// @Failure      404      {object}  dto.ErrorResponse
// @Router       /triggers/{id}/access [post]
func (h *SharingHandler) GrantAccess(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse request body
	var req dto.GrantAccessRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	// Parse target account ID
	targetAccountID, err := uuid.Parse(req.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid account ID",
		})
	}

	// Grant access
	access, err := h.permissionService.GrantAccess(c.Context(), triggerID, auth.AccountID, targetAccountID, req.Permissions)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		if errors.Is(err, service.ErrCannotShareWithSelf) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "cannot share trigger with yourself",
			})
		}
		if errors.Is(err, service.ErrInvalidPermissions) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid permissions",
			})
		}
		slog.Error("grant access failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "grant_failed",
			Message: "failed to grant access",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.TriggerAccessResponse{
		ID:          access.ID.String(),
		TriggerID:   access.TriggerID.String(),
		AccountID:   access.SubjectID.String(),
		Permissions: access.Permissions,
		GrantedBy:   access.GrantedBy.String(),
		GrantedAt:   access.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// ListAccess handles GET /api/v1/triggers/:id/access
// @Summary      List access grants
// @Description  Lists all access grants for a trigger
// @Tags         Sharing
// @Produce      json
// @Security     BearerAuth
// @Param        id  path      string  true  "Trigger ID (UUID)"
// @Success      200 {object}  dto.AccessListResponse
// @Failure      401 {object}  dto.ErrorResponse
// @Failure      403 {object}  dto.ErrorResponse
// @Failure      404 {object}  dto.ErrorResponse
// @Router       /triggers/{id}/access [get]
func (h *SharingHandler) ListAccess(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// List access grants
	accesses, err := h.permissionService.ListAccess(c.Context(), triggerID, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		slog.Error("list access grants failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "list_failed",
			Message: "failed to list access grants",
		})
	}

	// Map to response
	response := dto.AccessListResponse{
		Accesses: make([]dto.TriggerAccessResponse, len(accesses)),
	}
	for i, access := range accesses {
		response.Accesses[i] = dto.TriggerAccessResponse{
			ID:          access.ID.String(),
			TriggerID:   access.TriggerID.String(),
			AccountID:   access.SubjectID.String(),
			Permissions: access.Permissions,
			GrantedBy:   access.GrantedBy.String(),
			GrantedAt:   access.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	return c.JSON(response)
}

// RevokeAccess handles DELETE /api/v1/triggers/:id/access/:accessId
// @Summary      Revoke access
// @Description  Revokes an access grant for a trigger
// @Tags         Sharing
// @Produce      json
// @Security     BearerAuth
// @Param        id        path      string  true  "Trigger ID (UUID)"
// @Param        accessId  path      string  true  "Access ID (UUID)"
// @Success      204       "No Content"
// @Failure      401       {object}  dto.ErrorResponse
// @Failure      403       {object}  dto.ErrorResponse
// @Failure      404       {object}  dto.ErrorResponse
// @Router       /triggers/{id}/access/{accessId} [delete]
func (h *SharingHandler) RevokeAccess(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse access ID
	accessIDStr := c.Params("accessId")
	accessID, err := uuid.Parse(accessIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid access ID",
		})
	}

	// Revoke access
	err = h.permissionService.RevokeAccess(c.Context(), triggerID, auth.AccountID, accessID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		if errors.Is(err, service.ErrAccessNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "access grant not found",
			})
		}
		slog.Error("revoke access failed", "error", err, "trigger_id", triggerID, "access_id", accessID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "revoke_failed",
			Message: "failed to revoke access",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// CreateInvitation handles POST /api/v1/triggers/:id/invitations
// @Summary      Create invitation
// @Description  Creates a sharing invitation for a trigger
// @Tags         Sharing
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                      true  "Trigger ID (UUID)"
// @Param        request  body      dto.CreateInvitationRequest true  "Invitation details"
// @Success      201      {object}  dto.InvitationResponse
// @Failure      400      {object}  dto.ErrorResponse
// @Failure      401      {object}  dto.ErrorResponse
// @Failure      403      {object}  dto.ErrorResponse
// @Failure      404      {object}  dto.ErrorResponse
// @Router       /triggers/{id}/invitations [post]
func (h *SharingHandler) CreateInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse request body
	var req dto.CreateInvitationRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	// Default to 24 hours if not specified
	if req.ExpiresInHours == 0 {
		req.ExpiresInHours = 24
	}

	// Create invitation
	invitation, err := h.permissionService.CreateInvitation(c.Context(), triggerID, auth.AccountID, req.Permissions, req.ExpiresInHours)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		if errors.Is(err, service.ErrInvalidPermissions) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid permissions",
			})
		}
		slog.Error("create invitation failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create invitation",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.InvitationResponse{
		ID:          invitation.ID.String(),
		TriggerID:   invitation.TriggerID.String(),
		Token:       invitation.Token,
		Permissions: invitation.Permissions,
		ExpiresAt:   invitation.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		Used:        false,
		CreatedAt:   invitation.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// AcceptInvitation handles POST /api/v1/invitations/:token/accept
// @Summary      Accept invitation
// @Description  Accepts a sharing invitation
// @Tags         Sharing
// @Produce      json
// @Security     BearerAuth
// @Param        token  path      string  true  "Invitation token"
// @Success      201    {object}  dto.TriggerAccessResponse
// @Failure      400    {object}  dto.ErrorResponse
// @Failure      401    {object}  dto.ErrorResponse
// @Failure      404    {object}  dto.ErrorResponse
// @Failure      410    {object}  dto.ErrorResponse  "Invitation expired or already used"
// @Router       /invitations/{token}/accept [post]
func (h *SharingHandler) AcceptInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Get token from path
	token := c.Params("token")
	if token == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "token is required",
		})
	}

	// Accept invitation
	access, err := h.permissionService.AcceptInvitation(c.Context(), token, auth.AccountID)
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
		if errors.Is(err, service.ErrCannotShareWithSelf) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "cannot accept your own invitation",
			})
		}
		slog.Error("accept invitation failed", "error", err, "token", token)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "accept_failed",
			Message: "failed to accept invitation",
		})
	}

	return c.Status(fiber.StatusCreated).JSON(dto.TriggerAccessResponse{
		ID:          access.ID.String(),
		TriggerID:   access.TriggerID.String(),
		AccountID:   access.SubjectID.String(),
		Permissions: access.Permissions,
		GrantedBy:   access.GrantedBy.String(),
		GrantedAt:   access.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// ListInvitations handles GET /api/v1/triggers/:id/invitations
// @Summary      List invitations
// @Description  Lists all invitations for a trigger
// @Tags         Sharing
// @Produce      json
// @Security     BearerAuth
// @Param        id  path      string  true  "Trigger ID (UUID)"
// @Success      200 {object}  dto.InvitationListResponse
// @Failure      401 {object}  dto.ErrorResponse
// @Failure      403 {object}  dto.ErrorResponse
// @Failure      404 {object}  dto.ErrorResponse
// @Router       /triggers/{id}/invitations [get]
func (h *SharingHandler) ListInvitations(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// List invitations
	invitations, err := h.permissionService.ListInvitations(c.Context(), triggerID, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		slog.Error("list invitations failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "list_failed",
			Message: "failed to list invitations",
		})
	}

	// Map to response
	response := dto.InvitationListResponse{
		Invitations: make([]dto.InvitationResponse, len(invitations)),
	}
	for i, inv := range invitations {
		resp := dto.InvitationResponse{
			ID:           inv.ID.String(),
			TriggerID:    inv.TriggerID.String(),
			TokenPreview: tokenPreview(inv.Token),
			Permissions:  inv.Permissions,
			ExpiresAt:    inv.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
			Used:         inv.IsUsed(),
			CreatedAt:    inv.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
		if inv.UsedBy != nil {
			usedBy := inv.UsedBy.String()
			resp.UsedBy = &usedBy
		}
		if inv.UsedAt != nil {
			usedAt := inv.UsedAt.Format("2006-01-02T15:04:05Z07:00")
			resp.UsedAt = &usedAt
		}
		response.Invitations[i] = resp
	}

	return c.JSON(response)
}

// DeleteInvitation handles DELETE /api/v1/triggers/:id/invitations/:invitationId
// @Summary      Delete invitation
// @Description  Deletes a sharing invitation
// @Tags         Sharing
// @Produce      json
// @Security     BearerAuth
// @Param        id            path      string  true  "Trigger ID (UUID)"
// @Param        invitationId  path      string  true  "Invitation ID (UUID)"
// @Success      204           "No Content"
// @Failure      401           {object}  dto.ErrorResponse
// @Failure      403           {object}  dto.ErrorResponse
// @Failure      404           {object}  dto.ErrorResponse
// @Router       /triggers/{id}/invitations/{invitationId} [delete]
func (h *SharingHandler) DeleteInvitation(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse invitation ID
	invitationIDStr := c.Params("invitationId")
	invitationID, err := uuid.Parse(invitationIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid invitation ID",
		})
	}

	// Delete invitation
	err = h.permissionService.DeleteInvitation(c.Context(), triggerID, auth.AccountID, invitationID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrInvitationNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "invitation not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "you do not own this trigger",
			})
		}
		slog.Error("delete invitation failed", "error", err, "trigger_id", triggerID, "invitation_id", invitationID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete invitation",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// tokenPreview returns the first 8 chars of a token for safe display in lists.
func tokenPreview(token string) string {
	if len(token) > 8 {
		return token[:8] + "..."
	}
	return token
}
