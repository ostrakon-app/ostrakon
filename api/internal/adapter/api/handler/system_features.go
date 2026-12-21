package handler

import (
	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
)

// SystemFeaturesHandler reports the instance switches the front needs before login.
type SystemFeaturesHandler struct {
	features dto.SystemFeaturesResponse
}

// NewSystemFeaturesHandler creates the handler from the effective configuration.
func NewSystemFeaturesHandler(edition string, publicTriggers, signup bool) *SystemFeaturesHandler {
	return &SystemFeaturesHandler{features: dto.SystemFeaturesResponse{
		Edition:        edition,
		PublicTriggers: publicTriggers,
		Signup:         signup,
	}}
}

// Get handles GET /api/v1/system/features
// @Summary      Instance features
// @Description  Returns the edition and the switches of this instance (public triggers, signup). No authentication, rate limited per IP.
// @Tags         System
// @Produce      json
// @Success      200  {object}  dto.SystemFeaturesResponse  "Instance features"
// @Failure      429  {object}  dto.ErrorResponse           "Too many requests"
// @Router       /system/features [get]
func (h *SystemFeaturesHandler) Get(c *fiber.Ctx) error {
	return c.JSON(h.features)
}
