package handler

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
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
// @Description  Returns the build identity (version, commit, build date), the environment, the edition (community or saas) and whether plans are enabled, the schema migration state and the TimescaleDB version. Available to any authenticated account.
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
	return c.JSON(dto.NewSystemInfoResponse(info))
}
