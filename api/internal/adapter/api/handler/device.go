package handler

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

const (
	// Budgets on top of the public limiter. Every lookup, approve and deny counts
	// against the account and the IP, so guessing a user code is a slow game.
	deviceNewLimit     = 20
	deviceNewWindow    = time.Hour
	deviceAccountLimit = 20
	deviceIPLimit      = 30
	deviceGuessWindow  = 10 * time.Minute
	deviceClientName   = "ostra CLI"
)

// DeviceHandler handles the device authorization grant (the CLI login without a
// local browser).
type DeviceHandler struct {
	device          *service.DeviceGrantService
	redirectBaseURL string // plain origin: no trailing slash, no fragment
	cookieName      string
	rateLimiter     *middleware.RateLimiter
}

// NewDeviceHandler creates the handler. redirectBaseURL is the public base URL of
// the instance (auth.oidc.redirect_base_url), where the confirm page lives.
// cookieName is the refresh cookie approve and deny must come with.
func NewDeviceHandler(device *service.DeviceGrantService, redirectBaseURL, cookieName string, rateLimiter *middleware.RateLimiter) *DeviceHandler {
	return &DeviceHandler{
		device:          device,
		redirectBaseURL: normalizeBaseURL(redirectBaseURL),
		cookieName:      cookieName,
		rateLimiter:     rateLimiter,
	}
}

// Code handles POST /api/v1/auth/device/code
// @Summary      Start a device login
// @Description  The CLI gets a device code to poll with and a user code the person confirms in the web app at verification_uri. 404 device_flow_disabled when the instance has no public base URL or no Redis.
// @Tags         Auth
// @Produce      json
// @Success      200  {object}  dto.DeviceCodeResponse  "Device code"
// @Failure      404  {object}  dto.ErrorResponse       "Device flow disabled"
// @Failure      429  {object}  dto.ErrorResponse       "Too many requests"
// @Failure      503  {object}  dto.ErrorResponse       "Store unavailable"
// @Router       /auth/device/code [post]
func (h *DeviceHandler) Code(c *fiber.Ctx) error {
	if h == nil {
		return deviceFlowDisabled(c)
	}
	client := clientInfo(c)
	if allowed, _ := h.rateLimiter.AllowN(c.Context(), "device:new:"+client.IP, deviceNewLimit, deviceNewWindow); !allowed {
		return rateLimited(c)
	}
	code, err := h.device.Create(c.Context(), client)
	if err != nil {
		return deviceUnavailable(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(dto.DeviceCodeResponse{
		DeviceCode:              code.DeviceCode,
		UserCode:                code.UserCode,
		VerificationURI:         spaURL(h.redirectBaseURL, "/device"),
		VerificationURIComplete: spaURL(h.redirectBaseURL, "/device?code="+code.UserCode),
		ExpiresIn:               code.ExpiresIn,
		Interval:                code.Interval,
	})
}

// Token handles POST /api/v1/auth/device/token
// @Summary      Poll a device login
// @Description  Returns the session once the request is approved, the same tokens as a login (no cookie is set). Until then 400 with error authorization_pending, slow_down (polled faster than the interval, add 5 s), expired_token (unknown, expired or already collected) or access_denied.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      dto.DeviceTokenRequest  true  "Device code"
// @Success      200      {object}  dto.LoginResponse       "Approved"
// @Failure      400      {object}  dto.ErrorResponse       "Invalid request or pending, slow_down, expired_token, access_denied"
// @Failure      404      {object}  dto.ErrorResponse       "Device flow disabled"
// @Failure      503      {object}  dto.ErrorResponse       "Store unavailable"
// @Router       /auth/device/token [post]
func (h *DeviceHandler) Token(c *fiber.Ctx) error {
	if h == nil {
		return deviceFlowDisabled(c)
	}
	var req dto.DeviceTokenRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	if req.DeviceCode == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "device_code is required",
		})
	}
	result, err := h.device.Token(c.Context(), req.DeviceCode, clientInfo(c))
	switch {
	case errors.Is(err, service.ErrDeviceAuthorizationPending),
		errors.Is(err, service.ErrDeviceSlowDown),
		errors.Is(err, service.ErrDeviceExpired),
		errors.Is(err, service.ErrDeviceAccessDenied):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{Error: err.Error()})
	case err != nil:
		return deviceUnavailable(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(dto.LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
	})
}

// Lookup handles POST /api/v1/auth/device/lookup
// @Summary      Look up a device login request
// @Description  Shows who asked for a user code: the client, its IP and user agent, and when. Also returns the viewer's own IP to compare. 404 device_code_not_found for an unknown, expired, malformed or decided code. Counts against a per-account and per-IP budget. JWT only.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.DeviceUserCodeRequest  true  "User code"
// @Success      200      {object}  dto.DeviceLookupResponse   "Pending request"
// @Failure      400      {object}  dto.ErrorResponse          "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse          "Unauthorized"
// @Failure      404      {object}  dto.ErrorResponse          "Unknown code, or device flow disabled"
// @Failure      429      {object}  dto.ErrorResponse          "Too many attempts"
// @Failure      503      {object}  dto.ErrorResponse          "Store unavailable"
// @Router       /auth/device/lookup [post]
func (h *DeviceHandler) Lookup(c *fiber.Ctx) error {
	if h == nil {
		return deviceFlowDisabled(c)
	}
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}
	userCode, ok := h.userCode(c)
	if !ok {
		return nil
	}
	if !h.allowGuess(c, auth.AccountID.String()) {
		return nil
	}
	grant, err := h.device.Lookup(c.Context(), userCode)
	switch {
	case errors.Is(err, service.ErrDeviceCodeNotFound):
		return deviceCodeNotFound(c)
	case err != nil:
		return deviceUnavailable(c, err)
	}
	return c.JSON(dto.DeviceLookupResponse{
		Client:    deviceClientName,
		IP:        grant.IP,
		UserAgent: grant.UserAgent,
		CreatedAt: grant.CreatedAt,
		ExpiresAt: grant.ExpiresAt,
		ViewerIP:  middleware.GetClientIP(c),
	})
}

// Approve handles POST /api/v1/auth/device/approve
// @Summary      Approve a device login
// @Description  The CLI that showed the user code gets a session of this account at its next poll. Needs the refresh cookie of the session the access token belongs to, so a stolen access token is not enough. A pending-deletion account is refused. JWT only.
// @Tags         Auth
// @Accept       json
// @Security     BearerAuth
// @Param        request  body  dto.DeviceUserCodeRequest  true  "User code"
// @Success      204      "Approved"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse  "No live session cookie matching the token (session_required), or account gone (account_not_found)"
// @Failure      404      {object}  dto.ErrorResponse  "Unknown, expired or decided code, or device flow disabled"
// @Failure      429      {object}  dto.ErrorResponse  "Too many attempts"
// @Failure      503      {object}  dto.ErrorResponse  "Store unavailable"
// @Router       /auth/device/approve [post]
func (h *DeviceHandler) Approve(c *fiber.Ctx) error {
	return h.decide(c, true)
}

// Deny handles POST /api/v1/auth/device/deny
// @Summary      Deny a device login
// @Description  The CLI gets access_denied at its next poll. Same guards as approve. JWT only.
// @Tags         Auth
// @Accept       json
// @Security     BearerAuth
// @Param        request  body  dto.DeviceUserCodeRequest  true  "User code"
// @Success      204      "Denied"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse  "No live session cookie matching the token (session_required), or account gone (account_not_found)"
// @Failure      404      {object}  dto.ErrorResponse  "Unknown, expired or decided code, or device flow disabled"
// @Failure      429      {object}  dto.ErrorResponse  "Too many attempts"
// @Failure      503      {object}  dto.ErrorResponse  "Store unavailable"
// @Router       /auth/device/deny [post]
func (h *DeviceHandler) Deny(c *fiber.Ctx) error {
	return h.decide(c, false)
}

func (h *DeviceHandler) decide(c *fiber.Ctx, approve bool) error {
	if h == nil {
		return deviceFlowDisabled(c)
	}
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}
	userCode, ok := h.userCode(c)
	if !ok {
		return nil
	}
	if !h.allowGuess(c, auth.AccountID.String()) {
		return nil
	}
	err := h.device.Decide(c.Context(), auth.AccountID, auth.SessionID, c.Cookies(h.cookieName), userCode, approve)
	switch {
	case errors.Is(err, service.ErrDeviceSessionRequired):
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "session_required",
			Message: "sign in again to confirm",
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	case errors.Is(err, service.ErrDeviceCodeNotFound):
		return deviceCodeNotFound(c)
	case err != nil:
		return deviceUnavailable(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// userCode binds the body. It writes the response and returns false on a bad body.
func (h *DeviceHandler) userCode(c *fiber.Ctx) (string, bool) {
	var req dto.DeviceUserCodeRequest
	if err := bindJSON(c, &req); err != nil {
		_ = bindError(c, err)
		return "", false
	}
	if strings.TrimSpace(req.UserCode) == "" {
		_ = c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "user_code is required",
		})
		return "", false
	}
	return req.UserCode, true
}

// allowGuess counts one attempt at a user code against the account and the IP.
// It writes a 429 and returns false when either budget is spent.
func (h *DeviceHandler) allowGuess(c *fiber.Ctx, accountID string) bool {
	byAccount, _ := h.rateLimiter.AllowN(c.Context(), "device:lookup:"+accountID, deviceAccountLimit, deviceGuessWindow)
	byIP, _ := h.rateLimiter.AllowN(c.Context(), "device:lookup:"+middleware.GetClientIP(c), deviceIPLimit, deviceGuessWindow)
	if byAccount && byIP {
		return true
	}
	_ = rateLimited(c)
	return false
}

func rateLimited(c *fiber.Ctx) error {
	return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
		Error:   "rate_limited",
		Message: "too many attempts, try again later",
	})
}

func deviceFlowDisabled(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
		Error:   "device_flow_disabled",
		Message: "device login is not enabled on this instance",
	})
}

func deviceCodeNotFound(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
		Error:   "device_code_not_found",
		Message: "unknown or expired code",
	})
}

// deviceUnavailable answers a store failure: closed, never a pass.
func deviceUnavailable(c *fiber.Ctx, err error) error {
	slog.Error("device grant failed", "error", err)
	return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
		Error:   "service_unavailable",
		Message: "could not process the request, try again",
	})
}
