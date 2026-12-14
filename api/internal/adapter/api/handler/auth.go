package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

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
	oidc          *service.OIDCService
	providerNames map[string]string // OIDC provider id to display name
}

// WithProviderNames sets the display names of the configured OIDC providers,
// shown with the linked identities of GET /auth/me.
func (h *AuthHandler) WithProviderNames(names map[string]string) *AuthHandler {
	h.providerNames = names
	return h
}

// WithOIDC enables the step-up confirmation of sensitive actions on accounts
// without a password. Without it such an account can never confirm (403
// stepup_required), which is the only possible state when OIDC is off.
func (h *AuthHandler) WithOIDC(oidc *service.OIDCService) *AuthHandler {
	h.oidc = oidc
	return h
}

// requireStepUp confirms a sensitive action of an account without a password. It
// writes the response and returns false when the confirmation is missing or
// cannot be checked (a Redis failure is a refusal, never a pass).
func (h *AuthHandler) requireStepUp(c *fiber.Ctx, auth *domain.AuthContext) bool {
	if h.oidc == nil {
		_ = stepUpRequired(c)
		return false
	}
	err := h.oidc.RequireConfirmation(c.Context(), auth.AccountID, auth.SessionID, "")
	if err == nil {
		return true
	}
	_ = writeConfirmationError(c, auth.AccountID, err)
	return false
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
// @Failure      400      {object}  dto.ErrorResponse     "Invalid request or field validation failed (invalid_username, username_reserved, ...)"
// @Failure      403      {object}  dto.ErrorResponse     "Registrations are closed (signup.enabled=false)"
// @Failure      409      {object}  dto.ErrorResponse     "Username already taken (username_taken) or the account cannot be created with these details (registration_conflict)"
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
		case errors.Is(err, domain.ErrUsernameReserved):
			return usernameReserved(c)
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
		case errors.Is(err, service.ErrRegistrationConflict):
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "registration_conflict",
				Message: "an account cannot be created with these details",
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
		// Reuse answers like an invalid token: the caller learns nothing about the
		// detection. A wrapped error means the family revocation itself failed.
		if errors.Is(err, service.ErrRefreshTokenReuse) || errors.Is(err, service.ErrInvalidRefreshToken) {
			switch {
			case err != service.ErrRefreshTokenReuse && errors.Is(err, service.ErrRefreshTokenReuse):
				slog.Error("refresh token reuse detected", "error", err)
			case errors.Is(err, service.ErrRefreshTokenReuse):
				slog.Warn("refresh token reuse detected")
			default:
				slog.Debug("refresh failed: invalid token")
			}
			ClearRefreshCookie(c, h.cookieCfg)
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
// @Description  Permanently deletes the account and all its data (triggers, events, groups, API keys, sessions). Access is cut immediately (sessions, API keys and JWTs revoked), data erasure continues in the background. Requires the current password as identity confirmation. An account without a password (SSO-only) needs a recent step-up with its identity provider instead, plus confirm_username as a typo guard. Irreversible.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.DeleteAccountRequest  true  "Identity confirmation (password or confirm_username)"
// @Success      202      {object}  dto.SuccessResponse       "Deletion accepted, erasure in progress"
// @Failure      400      {object}  dto.ErrorResponse         "Missing confirmation credentials"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse         "Invalid confirmation credentials, or step-up required"
// @Failure      404      {object}  dto.ErrorResponse         "Account not found"
// @Failure      409      {object}  dto.ErrorResponse         "The account owns a shared tenant"
// @Failure      503      {object}  dto.ErrorResponse         "Step-up check unavailable"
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

	// An account without a password confirms with a step-up, never with the
	// username alone.
	account, err := h.authService.GetAccount(c.Context(), auth.AccountID)
	if errors.Is(err, service.ErrAccountNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	}
	if err != nil {
		slog.Error("delete account failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete account",
		})
	}
	stepUpConfirmed := false
	if !account.HasPassword() {
		if !h.requireStepUp(c, auth) {
			return nil
		}
		stepUpConfirmed = true
	}

	err = h.authService.DeleteAccount(c.Context(), auth.AccountID, req.Password, req.ConfirmUsername, stepUpConfirmed)
	switch {
	case errors.Is(err, service.ErrConfirmUsernameMismatch):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "confirm_username does not match the account username",
		})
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
// @Description  Returns the profile, plan limits and linked OIDC identities of the authenticated user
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

	// The linked identities are a convenience of this response: without them the
	// account is still served, so a failing lookup must not lock the user out of /me.
	identities, err := h.authService.ListIdentities(c.Context(), auth.AccountID)
	if err != nil {
		slog.Warn("list identities failed", "error", err, "account_id", auth.AccountID)
		identities = nil
	}
	resp := h.accountResponse(account)
	for _, identity := range identities {
		name := h.providerNames[identity.Provider]
		if name == "" {
			name = identity.Provider
		}
		resp.Identities = append(resp.Identities, dto.IdentityResponse{
			Provider:  identity.Provider,
			Name:      name,
			Email:     identity.Email,
			CreatedAt: identity.CreatedAt,
		})
	}

	return c.JSON(resp)
}

// UpdateMe handles PATCH /api/v1/auth/me
// @Summary      Update the account display name or username
// @Description  display_name: an empty string clears it; absent or null leaves it unchanged. A name is trimmed, at most 20 characters, letters, digits, space, - _ and . only. Not unique. username: renames the account (3 to 32 characters from a-z 0-9 . _ -, case-insensitive, unique), 5 renames per hour. At least one of the two is required. JWT only.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.UpdateAccountRequest  true  "Display name and/or username"
// @Success      200      {object}  dto.AccountResponse       "Updated account"
// @Failure      400      {object}  dto.ErrorResponse         "Invalid request, display name, username or reserved username (username_reserved)"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404      {object}  dto.ErrorResponse         "Account not found"
// @Failure      409      {object}  dto.ErrorResponse         "Username already taken"
// @Failure      429      {object}  dto.ErrorResponse         "Too many renames"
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

	if req.DisplayName == nil && req.Username == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "display_name or username is required",
		})
	}

	// Validate everything before writing anything.
	var name *string
	if req.DisplayName != nil {
		// "" clears the name.
		name = *req.DisplayName
		if name != nil && *name == "" {
			name = nil
		}
		if name != nil {
			if _, err := domain.NormalizeDisplayName(*name); err != nil {
				return invalidDisplayName(c)
			}
		}
	}
	if req.Username != nil {
		if _, err := domain.ValidateNewUsername(*req.Username); err != nil {
			if errors.Is(err, domain.ErrUsernameReserved) {
				return usernameReserved(c)
			}
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_username",
				Message: "username must be 3 to 32 characters: a-z, 0-9, . _ -, starting and ending with a letter or digit",
			})
		}
		allowed, _ := h.rateLimiter.AllowN(c.Context(), "rename:"+auth.AccountID.String(), renameLimit, renameWindow)
		if !allowed {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limited",
				Message: "too many username changes, try again later",
			})
		}
	}

	// The username goes first: it is the write that can still fail on a conflict
	// (409), and a refusal must leave the display name unchanged. The display name
	// write re-reads the account, so it returns the new username too.
	var account *domain.Account
	var err error
	if req.Username != nil {
		account, err = h.authService.UpdateUsername(c.Context(), auth.AccountID, *req.Username)
		if err != nil {
			return h.updateMeError(c, auth, err)
		}
	}
	if req.DisplayName != nil {
		account, err = h.authService.UpdateDisplayName(c.Context(), auth.AccountID, name)
		if err != nil {
			return h.updateMeError(c, auth, err)
		}
	}

	return c.JSON(h.accountResponse(account))
}

// renameLimit renames are allowed per renameWindow and account.
const (
	renameLimit  = 5
	renameWindow = time.Hour
)

func usernameReserved(c *fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
		Error:   "username_reserved",
		Message: "this username is reserved, choose another one",
	})
}

func invalidDisplayName(c *fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
		Error:   "invalid_display_name",
		Message: fmt.Sprintf("display_name must be 1 to %d characters: letters, digits, space, - _ and .", domain.MaxDisplayNameLength),
	})
}

// updateMeError maps the errors of the PATCH /auth/me writes.
func (h *AuthHandler) updateMeError(c *fiber.Ctx, auth *domain.AuthContext, err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidDisplayName):
		return invalidDisplayName(c)
	case errors.Is(err, service.ErrUsernameTaken):
		return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
			Error:   "username_taken",
			Message: "username already taken",
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "account_not_found",
			Message: "account not found",
		})
	}
	slog.Error("update account failed", "error", err, "account_id", auth.AccountID)
	return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
		Error:   "update_failed",
		Message: "failed to update account",
	})
}

// ChangePassword handles POST /api/v1/auth/password
// @Summary      Change or set the account password
// @Description  Verifies the current password, sets a new password, and revokes all refresh tokens and active sessions. An account without a password (SSO-only) sets its first one without current_password, after a recent step-up with its identity provider (403 stepup_required otherwise). JWT only: API keys are rejected with 403.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      dto.ChangePasswordRequest  true  "Current and new password"
// @Success      200      {object}  dto.StatusResponse         "Password updated"
// @Failure      400      {object}  dto.ErrorResponse          "Invalid request or new password"
// @Failure      401      {object}  dto.ErrorResponse          "Missing or invalid access token"
// @Failure      403      {object}  dto.ErrorResponse          "Invalid current password, API keys are not allowed, or step-up required"
// @Failure      404      {object}  dto.ErrorResponse          "Account not found"
// @Failure      409      {object}  dto.ErrorResponse          "A password is already set"
// @Failure      500      {object}  dto.ErrorResponse          "Internal error"
// @Failure      503      {object}  dto.ErrorResponse          "Step-up check unavailable"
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

	account, err := h.authService.GetAccount(c.Context(), auth.AccountID)
	switch {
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

	// An SSO-only account has no current password: it proves the action with a
	// step-up on this session instead.
	firstPassword := !account.HasPassword()
	if req.NewPassword == "" || (!firstPassword && req.CurrentPassword == "") {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "current_password and new_password are required",
		})
	}
	if firstPassword {
		if !h.requireStepUp(c, auth) {
			return nil
		}
		err = h.authService.SetFirstPassword(c.Context(), auth.AccountID, req.NewPassword, clientInfo(c))
	} else {
		err = h.authService.ChangePassword(c.Context(), auth.AccountID, req.CurrentPassword, req.NewPassword, clientInfo(c))
	}
	switch {
	case errors.Is(err, service.ErrPasswordAlreadySet):
		return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
			Error:   "password_already_set",
			Message: "a password is already set, use current_password",
		})
	case errors.Is(err, service.ErrInvalidCredentials):
		// 403, not 401: the caller is authenticated, it just failed the
		// confirmation. A 401 would make clients attempt a refresh.
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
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
