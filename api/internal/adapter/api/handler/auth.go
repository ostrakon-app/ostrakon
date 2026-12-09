package handler

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// AuthHandler handles authentication endpoints
type AuthHandler struct {
	authService   *service.AuthService
	rateLimiter   *middleware.RateLimiter
	cookieCfg     config.CookieConfig
	refreshMaxAge int // Cookie max-age in seconds (from Auth.RefreshExpiry)
	plansDisabled bool
	signupClosed  bool
}

// WithSignupClosed makes POST /auth/register answer 403 (signup.enabled=false).
func (h *AuthHandler) WithSignupClosed() *AuthHandler {
	h.signupClosed = true
	return h
}

// WithPlansDisabled reports unlimited limits on the account (community edition).
func (h *AuthHandler) WithPlansDisabled() *AuthHandler {
	h.plansDisabled = true
	return h
}

// accountResponse builds the account response, with unlimited limits when plans
// are disabled.
func (h *AuthHandler) accountResponse(account *domain.Account) *dto.AccountResponse {
	resp := dto.NewAccountResponse(account)
	if h.plansDisabled {
		resp.Limits = dto.NewLimitsResponse(domain.UnlimitedLimits())
	}
	return resp
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(authService *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

// WithRateLimiter adds rate limiter for usage tracking
func (h *AuthHandler) WithRateLimiter(rl *middleware.RateLimiter) *AuthHandler {
	h.rateLimiter = rl
	return h
}

// WithCookieConfig adds cookie configuration and refresh token max-age
func (h *AuthHandler) WithCookieConfig(cfg config.CookieConfig, refreshMaxAge int) *AuthHandler {
	h.cookieCfg = cfg
	h.refreshMaxAge = refreshMaxAge
	return h
}

// Register handles POST /api/v1/auth/register
// @Summary      Create a new account
// @Description  Creates an account with username, email and password, returns JWT tokens and sets the refresh cookie
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      dto.RegisterRequest   true  "Registration details"
// @Success      201      {object}  dto.RegisterResponse  "Account created successfully"
// @Failure      400      {object}  dto.ErrorResponse     "Invalid request or field validation failed"
// @Failure      403      {object}  dto.ErrorResponse     "Registrations are closed (signup.enabled=false)"
// @Failure      409      {object}  dto.ErrorResponse     "Username or email already taken"
// @Failure      500      {object}  dto.ErrorResponse     "Internal error"
// @Router       /auth/register [post]
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	if h.signupClosed {
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "registration_disabled",
			Message: "registrations are closed on this instance",
		})
	}

	var req dto.RegisterRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	result, err := h.authService.Register(c.Context(), req.Username, req.Email, req.Password, clientInfo(c))
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidUsername):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_username",
				Message: fmt.Sprintf("username must be %d to %d characters: lowercase letters, digits, ., _ or -, starting and ending with a letter or digit", domain.MinUsernameLength, domain.MaxUsernameLength),
			})
		case errors.Is(err, domain.ErrInvalidEmail):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_email",
				Message: "valid email address is required",
			})
		case errors.Is(err, domain.ErrInvalidPassword):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_password",
				Message: fmt.Sprintf("password must be between %d and %d bytes", domain.MinPasswordBytes, domain.MaxPasswordBytes),
			})
		case errors.Is(err, service.ErrUsernameTaken):
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "username_taken",
				Message: "username is already taken",
			})
		case errors.Is(err, service.ErrEmailTaken):
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "email_taken",
				Message: "email is already taken",
			})
		default:
			slog.Error("registration failed", "error", err)
			return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
				Error:   "registration_failed",
				Message: "failed to create account",
			})
		}
	}

	SetRefreshCookie(c, result.RefreshToken, h.refreshMaxAge, h.cookieCfg)

	return c.Status(fiber.StatusCreated).JSON(dto.RegisterResponse{
		AccountID:    result.AccountID,
		Username:     result.Username,
		Email:        result.Email,
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
	})
}

// Login handles POST /api/v1/auth/login
// @Summary      Log in with username or email and password
// @Description  Authenticates with a username or email and password and returns JWT tokens
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      dto.LoginRequest   true  "Credentials"
// @Success      200      {object}  dto.LoginResponse  "Login successful"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse  "Invalid credentials"
// @Failure      500      {object}  dto.ErrorResponse  "Internal error"
// @Router       /auth/login [post]
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req dto.LoginRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.Identifier == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "identifier and password are required",
		})
	}

	result, err := h.authService.Login(c.Context(), req.Identifier, req.Password, clientInfo(c))
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			slog.Debug("login failed: invalid credentials")
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "invalid_credentials",
				Message: "invalid credentials",
			})
		}
		slog.Error("login failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "login_failed",
			Message: "failed to authenticate",
		})
	}

	// Set HttpOnly cookie (Phase 1: also returned in JSON for backward compat)
	SetRefreshCookie(c, result.RefreshToken, h.refreshMaxAge, h.cookieCfg)

	return c.JSON(dto.LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
	})
}

// Refresh handles POST /api/v1/auth/refresh
// @Summary      Refresh the access token
// @Description  Exchanges a refresh token for new tokens. Replaying the previous refresh token within the grace window (refresh_reuse_grace) only returns an access token, without refresh_token or cookie
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      dto.RefreshRequest  true  "Refresh token"
// @Success      200      {object}  dto.LoginResponse   "Tokens refreshed"
// @Failure      400      {object}  dto.ErrorResponse   "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse   "Invalid or expired refresh token"
// @Failure      500      {object}  dto.ErrorResponse   "Erreur interne"
// @Router       /auth/refresh [post]
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	// Try cookie first, fallback to JSON body (backward compat)
	refreshToken := c.Cookies(h.cookieCfg.Name)
	if refreshToken == "" {
		var req dto.RefreshRequest
		if err := bindJSON(c, &req); err != nil {
			return bindError(c, err)
		}
		refreshToken = req.RefreshToken
	}

	if refreshToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "refresh_token is required",
		})
	}

	result, err := h.authService.Refresh(c.Context(), refreshToken)
	if err != nil {
		if errors.Is(err, service.ErrInvalidRefreshToken) {
			slog.Debug("refresh failed: invalid token")
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "invalid_token",
				Message: "invalid or expired refresh token",
			})
		}
		slog.Error("refresh failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "refresh_failed",
			Message: "failed to refresh token",
		})
	}

	// Set new HttpOnly cookie with rotated refresh token. A replay inside the
	// reuse grace window carries none: the cookie jar keeps the child issued by
	// the first response.
	if result.RefreshToken != "" {
		SetRefreshCookie(c, result.RefreshToken, h.refreshMaxAge, h.cookieCfg)
	}

	return c.JSON(dto.LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
	})
}

// Logout handles POST /api/v1/auth/logout
// @Summary      Log out
// @Description  Invalidates the given refresh token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.LogoutRequest     true  "Refresh token to invalidate"
// @Success      200      {object}  dto.SuccessResponse   "Logout successful"
// @Failure      400      {object}  dto.ErrorResponse     "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse     "Unauthorized"
// @Failure      500      {object}  dto.ErrorResponse     "Erreur interne"
// @Router       /auth/logout [post]
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	// Try cookie first, fallback to JSON body (backward compat)
	refreshToken := c.Cookies(h.cookieCfg.Name)
	if refreshToken == "" {
		var req dto.LogoutRequest
		if err := bindJSON(c, &req); err != nil {
			return bindError(c, err)
		}
		refreshToken = req.RefreshToken
	}

	if refreshToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "refresh_token is required",
		})
	}

	if err := h.authService.Logout(c.Context(), refreshToken, clientInfo(c)); err != nil {
		slog.Error("logout failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "logout_failed",
			Message: "failed to logout",
		})
	}

	// Clear the refresh token cookie
	ClearRefreshCookie(c, h.cookieCfg)

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "logged out successfully",
	})
}

// LogoutAll handles POST /api/v1/auth/logout-all
// @Summary      Logout all sessions
// @Description  Invalidates all refresh tokens for the authenticated account. JWT only: API keys are rejected with 403.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.SuccessResponse  "All sessions logged out"
// @Failure      401  {object}  dto.ErrorResponse    "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse    "API keys are not allowed"
// @Failure      500  {object}  dto.ErrorResponse    "Internal error"
// @Router       /auth/logout-all [post]
func (h *AuthHandler) LogoutAll(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	if err := h.authService.LogoutAll(c.Context(), auth.AccountID, clientInfo(c)); err != nil {
		slog.Error("logout all failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "logout_failed",
			Message: "failed to logout all sessions",
		})
	}

	// Clear the refresh token cookie
	ClearRefreshCookie(c, h.cookieCfg)

	return c.JSON(dto.SuccessResponse{
		Success: true,
		Message: "all sessions logged out successfully",
	})
}

// DeleteAccount handles DELETE /api/v1/auth/account
// @Summary      Delete the authenticated account
// @Description  Permanently deletes the account and all its data (triggers, events, groups, API keys, sessions). Access is cut immediately (sessions, API keys and JWTs revoked), data erasure continues in the background. Requires the current password (or confirm_username for passwordless SSO accounts) as identity confirmation. Irreversible.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.DeleteAccountRequest  true  "Identity confirmation (password or confirm_username)"
// @Success      202      {object}  dto.SuccessResponse       "Deletion accepted, erasure in progress"
// @Failure      400      {object}  dto.ErrorResponse         "Missing confirmation credentials"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse         "Invalid confirmation credentials"
// @Failure      404      {object}  dto.ErrorResponse         "Account not found"
// @Failure      409      {object}  dto.ErrorResponse         "The account owns a shared tenant"
// @Failure      500      {object}  dto.ErrorResponse         "Internal error"
// @Router       /auth/account [delete]
func (h *AuthHandler) DeleteAccount(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.DeleteAccountRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.Password == "" && req.ConfirmUsername == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "password or confirm_username is required",
		})
	}

	err := h.authService.DeleteAccount(c.Context(), auth.AccountID, req.Password, req.ConfirmUsername)
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		// 403, not 401: the caller is authenticated, it just failed the
		// identity confirmation. A 401 would make clients attempt a refresh.
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "invalid_credentials",
			Message: "invalid confirmation credentials",
		})
	case errors.Is(err, service.ErrAccountOwnsSharedTenant):
		return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
			Error:   "account_owns_shared_tenant",
			Message: "transfer or delete the tenant before deleting the account",
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	case err != nil:
		slog.Error("delete account failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete account",
		})
	}

	// The session backing this request no longer exists.
	ClearRefreshCookie(c, h.cookieCfg)
	slog.Info("account deletion accepted", "account_id", auth.AccountID)

	return c.Status(fiber.StatusAccepted).JSON(dto.SuccessResponse{
		Success: true,
		Message: "account deletion accepted",
	})
}

// Me handles GET /api/v1/auth/me
// @Summary      Account information
// @Description  Returns the profile and plan limits of the authenticated user
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.AccountResponse  "Account information"
// @Failure      401  {object}  dto.ErrorResponse    "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse    "Erreur interne"
// @Router       /auth/me [get]
func (h *AuthHandler) Me(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	account, err := h.authService.GetAccount(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("get account failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get account info",
		})
	}

	return c.JSON(h.accountResponse(account))
}

// UpdateMe handles PATCH /api/v1/auth/me
// @Summary      Update the account display name
// @Description  Sets or clears the optional display name shown to the members of the tenants the account shares and to the people it invites. display_name: an empty string clears it; absent or null is refused. A name is trimmed, at most 20 characters, letters, digits, space, - _ and . only. Not unique. JWT only.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.UpdateAccountRequest  true  "Display name"
// @Success      200      {object}  dto.AccountResponse       "Updated account"
// @Failure      400      {object}  dto.ErrorResponse         "Invalid request or display name"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404      {object}  dto.ErrorResponse         "Account not found"
// @Failure      500      {object}  dto.ErrorResponse         "Internal error"
// @Router       /auth/me [patch]
func (h *AuthHandler) UpdateMe(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.UpdateAccountRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.DisplayName == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "display_name is required",
		})
	}

	// "" clears the name.
	name := *req.DisplayName
	if name != nil && *name == "" {
		name = nil
	}

	account, err := h.authService.UpdateDisplayName(c.Context(), auth.AccountID, name)
	switch {
	case errors.Is(err, domain.ErrInvalidDisplayName):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_display_name",
			Message: fmt.Sprintf("display_name must be 1 to %d characters: letters, digits, space, - _ and .", domain.MaxDisplayNameLength),
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	case err != nil:
		slog.Error("update display name failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "update_failed",
			Message: "failed to update account",
		})
	}

	return c.JSON(h.accountResponse(account))
}

// ChangePassword handles POST /api/v1/auth/password
// @Summary      Change the account password
// @Description  Verifies the current password, sets a new password, and revokes all refresh tokens and active sessions. JWT only: API keys are rejected with 403.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.ChangePasswordRequest  true  "Current and new password"
// @Success      200      {object}  dto.StatusResponse         "Password updated"
// @Failure      400      {object}  dto.ErrorResponse          "Invalid request or new password"
// @Failure      401      {object}  dto.ErrorResponse          "Unauthorized or invalid current password"
// @Failure      403      {object}  dto.ErrorResponse          "API keys are not allowed"
// @Failure      404      {object}  dto.ErrorResponse          "Account not found"
// @Failure      500      {object}  dto.ErrorResponse          "Internal error"
// @Router       /auth/password [post]
func (h *AuthHandler) ChangePassword(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ChangePasswordRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "current_password and new_password are required",
		})
	}

	err := h.authService.ChangePassword(c.Context(), auth.AccountID, req.CurrentPassword, req.NewPassword, clientInfo(c))
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error:   "invalid_credentials",
			Message: "invalid current password",
		})
	case errors.Is(err, domain.ErrInvalidPassword):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_password",
			Message: fmt.Sprintf("new_password must be between %d and %d bytes", domain.MinPasswordBytes, domain.MaxPasswordBytes),
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	case err != nil:
		slog.Error("change password failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "password_change_failed",
			Message: "failed to change password",
		})
	}

	ClearRefreshCookie(c, h.cookieCfg)

	return c.JSON(dto.StatusResponse{
		Status: "ok",
	})
}

// Usage handles GET /api/v1/account/usage
// @Summary      Account usage statistics
// @Description  Returns current usage statistics including triggers, events, and API requests
// @Tags         Account
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.UsageResponse  "Usage statistics"
// @Failure      401  {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      500  {object}  dto.ErrorResponse  "Internal error"
// @Router       /account/usage [get]
func (h *AuthHandler) Usage(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Get usage stats from service
	usage, err := h.authService.GetUsage(c.Context(), auth.AccountID)
	if err != nil {
		slog.Error("get usage failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get usage info",
		})
	}

	// Get current RPM from rate limiter
	currentRPM := 0
	if h.rateLimiter != nil {
		read, write, stats, ingest, err := h.rateLimiter.GetCurrentUsage(c.Context(), auth.AccountID)
		if err == nil {
			// Use max of all current RPM values
			currentRPM = maxInt(read, maxInt(write, maxInt(stats, ingest)))
		}
	}

	// Build response
	response := dto.UsageResponse{
		Period: usage.Period,
		Triggers: dto.UsageMetric{
			Current: usage.TriggerCount,
			Max:     usage.TriggerMax,
		},
		Events: dto.UsageMetric{
			Current: int(usage.EventCount),
			Max:     int(usage.EventMax),
		},
		APIRequests: dto.APIRequestsMetric{
			CurrentRPM: currentRPM,
			MaxRPM:     usage.MaxRPM,
		},
	}

	return c.JSON(response)
}

// maxInt returns the maximum of two integers
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// clientInfo extracts the request metadata recorded on sessions and login
// events. The service layer never touches the HTTP framework.
func clientInfo(c *fiber.Ctx) domain.ClientInfo {
	return domain.ClientInfo{
		IP:        middleware.GetClientIP(c),
		UserAgent: c.Get("User-Agent"),
	}
}
