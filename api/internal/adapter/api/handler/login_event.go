package handler

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
)

// LoginHistoryHandler handles the authentication audit log endpoint (JWT only).
type LoginHistoryHandler struct {
	loginEventService *service.LoginEventService
}

// NewLoginHistoryHandler creates a new login history handler.
func NewLoginHistoryHandler(loginEventService *service.LoginEventService) *LoginHistoryHandler {
	return &LoginHistoryHandler{loginEventService: loginEventService}
}

// List handles GET /api/v1/auth/login-history
// @Summary      Login history
// @Description  Returns the authenticated account's authentication events, newest first. The history is capped at the 100 most recent events per account.
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Param        limit   query     int     false  "Page size (default: 20, max: 100)"
// @Param        cursor  query     string  false  "Opaque cursor from next_cursor (<RFC3339>|<uuid>)"
// @Success      200     {object}  dto.LoginHistoryResponse  "Login history page"
// @Failure      400     {object}  dto.ErrorResponse         "Invalid limit or cursor"
// @Failure      401     {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      500     {object}  dto.ErrorResponse         "Internal error"
// @Router       /auth/login-history [get]
func (h *LoginHistoryHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	limit := service.LoginHistoryDefaultLimit
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > service.LoginHistoryMaxLimit {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "limit must be an integer between 1 and 100",
			})
		}
		limit = parsed
	}

	var cursor *domain.LoginEventCursor
	if raw := c.Query("cursor"); raw != "" {
		parsed, err := parseLoginCursor(raw)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid cursor format (expected <RFC3339 timestamp>|<uuid>)",
			})
		}
		cursor = parsed
	}

	page, err := h.loginEventService.List(c.Context(), auth.AccountID, limit, cursor)
	if err != nil {
		slog.Error("list login history failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list login history",
		})
	}

	return c.JSON(dto.NewLoginHistoryResponse(page.Events, page.NextCursor, page.HasMore))
}

// parseLoginCursor decodes the opaque "<RFC3339 timestamp>|<uuid>" cursor
// produced by next_cursor. The id breaks ties between events sharing a
// timestamp.
func parseLoginCursor(raw string) (*domain.LoginEventCursor, error) {
	separator := strings.LastIndex(raw, "|")
	if separator <= 0 || separator == len(raw)-1 {
		return nil, errors.New("malformed cursor")
	}

	createdAt, err := time.Parse(time.RFC3339Nano, raw[:separator])
	if err != nil {
		createdAt, err = time.Parse(time.RFC3339, raw[:separator])
		if err != nil {
			return nil, err
		}
	}

	id, err := uuid.Parse(raw[separator+1:])
	if err != nil {
		return nil, err
	}

	return &domain.LoginEventCursor{CreatedAt: createdAt, ID: id}, nil
}
