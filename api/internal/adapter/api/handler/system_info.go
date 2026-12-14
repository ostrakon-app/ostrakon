package handler

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// SystemInfoHandler handles the build and deployment info endpoint.
type SystemInfoHandler struct {
	systemInfoService *service.SystemInfoService
}

// NewSystemInfoHandler creates a new system info handler.
func NewSystemInfoHandler(systemInfoService *service.SystemInfoService) *SystemInfoHandler {
	return &SystemInfoHandler{systemInfoService: systemInfoService}
}

// Get handles GET /api/v1/system/info
// @Summary      System info
// @Description  Returns the version, the edition (community or saas) and whether plans are enabled to any authenticated account. Instance admins (plan admin) also get the commit, build date, environment, schema migration state and TimescaleDB version.
// @Tags         System
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.SystemInfoResponse  "System info"
// @Failure      401  {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse       "Internal error"
// @Router       /system/info [get]
func (h *SystemInfoHandler) Get(c *fiber.Ctx) error {
	info, err := h.systemInfoService.Get(c.Context())
	if err != nil {
		slog.Error("get system info failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{Error: "internal error"})
	}
	auth := middleware.GetAuthContext(c)
	admin := auth != nil && auth.Plan == domain.PlanAdmin
	return c.JSON(dto.NewSystemInfoResponse(info, admin))
}
