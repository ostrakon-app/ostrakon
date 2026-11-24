package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// SessionHandler handles active session endpoints (JWT only).
type SessionHandler struct {
	sessionService *service.SessionService
	cookieCfg      config.CookieConfig
}

// NewSessionHandler creates a new session handler.
func NewSessionHandler(sessionService *service.SessionService) *SessionHandler {
	return &SessionHandler{sessionService: sessionService}
}

// WithCookieConfig adds the cookie configuration used to identify the session
// making the request.
func (h *SessionHandler) WithCookieConfig(cfg config.CookieConfig) *SessionHandler {
	h.cookieCfg = cfg
	return h
}

// List handles GET /api/v1/auth/sessions
// @Summary      List active sessions
// @Description  Returns the authenticated account's active sessions, most recently seen first. The session making the request is flagged with current=true.
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   dto.SessionResponse  "Active sessions"
// @Failure      401  {object}  dto.ErrorResponse    "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse    "Internal error"
// @Router       /auth/sessions [get]
func (h *SessionHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	// The refresh token cookie identifies the session making this request. When
	// it is absent (JSON refresh token flow) no session is flagged as current.
	var currentHash string
	if refreshToken := c.Cookies(h.cookieCfg.Name); refreshToken != "" {
		currentHash = service.HashSHA256(refreshToken)
	}

	sessions, err := h.sessionService.ListActive(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("list sessions failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list sessions",
		})
	}

	return c.JSON(dto.NewSessionResponses(sessions, currentHash))
}

// Revoke handles DELETE /api/v1/auth/sessions/:id
// @Summary      Revoke a session
// @Description  Revokes one of the authenticated account's sessions and invalidates its refresh token.
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Param        id   path  string  true  "Session ID (UUID)"
// @Success      204  "Session revoked"
// @Failure      400  {object}  dto.ErrorResponse  "Invalid session ID"
// @Failure      401  {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      404  {object}  dto.ErrorResponse  "Session not found"
// @Failure      500  {object}  dto.ErrorResponse  "Internal error"
// @Router       /auth/sessions/{id} [delete]
func (h *SessionHandler) Revoke(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid session ID",
		})
	}

	if err := h.sessionService.Revoke(c.Context(), auth.AccountID, id, clientInfo(c)); err != nil {
		if errors.Is(err, service.ErrSessionNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "session not found",
			})
		}
		slog.Error("revoke session failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "revoke_failed",
			Message: "failed to revoke session",
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}
