package handler

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// OIDCHandler handles the OpenID Connect login, link and step-up endpoints.
type OIDCHandler struct {
	oidc            *service.OIDCService
	redirectBaseURL string // plain origin: no trailing slash, no fragment
	cookieCfg       config.CookieConfig
	refreshMaxAge   int // refresh cookie max-age in seconds (from Auth.RefreshExpiry)
}

// NewOIDCHandler creates the handler. redirectBaseURL is the public base URL of
// the instance (auth.oidc.redirect_base_url): every redirect goes to a fixed route
// of the SPA under it. A trailing slash or "#" on the base is dropped.
func NewOIDCHandler(oidc *service.OIDCService, redirectBaseURL string, cookieCfg config.CookieConfig, refreshMaxAge int) *OIDCHandler {
	return &OIDCHandler{
		oidc:            oidc,
		redirectBaseURL: normalizeBaseURL(redirectBaseURL),
		cookieCfg:       cookieCfg,
		refreshMaxAge:   refreshMaxAge,
	}
}

// Providers handles GET /api/v1/auth/oidc/providers
// @Summary      List the OIDC login providers
// @Description  Returns the providers configured on this instance, in configuration order, or an empty list when OIDC is off. The sign-in button links to start_url; the instance must be served on the host of redirect_base_url.
// @Tags         OIDC
// @Produce      json
// @Success      200  {array}  dto.OIDCProviderResponse  "Configured providers"
// @Router       /auth/oidc/providers [get]
func (h *OIDCHandler) Providers(c *fiber.Ctx) error {
	out := []dto.OIDCProviderResponse{}
	if h != nil {
		for _, p := range h.oidc.Providers() {
			out = append(out, dto.OIDCProviderResponse{
				ID:       p.ID(),
				Name:     p.Name(),
				StartURL: h.redirectBaseURL + "/api/v1/auth/oidc/" + p.ID() + "/start",
			})
		}
	}
	return c.JSON(out)
}

// Start handles GET /api/v1/auth/oidc/:id/start
// @Summary      Start an OIDC login
// @Description  Sets the flow state cookie and redirects (302) to the provider. Any failure redirects to /auth/login?error=oidc_failed.
// @Tags         OIDC
// @Param        id   path  string  true  "Provider id"
// @Success      302  "Redirect to the provider"
// @Failure      404  {object}  dto.ErrorResponse  "Unknown provider"
// @Router       /auth/oidc/{id}/start [get]
func (h *OIDCHandler) Start(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	id := c.Params("id")
	if _, ok := h.oidc.Provider(id); !ok {
		return providerNotFound(c)
	}
	state, authURL, err := h.oidc.Start(c.Context(), id, port.OIDCModeLogin, uuid.Nil, uuid.Nil)
	if err != nil {
		slog.Warn("oidc start failed", "provider", id, "error", err)
		return h.redirectError(c, service.ErrOIDCFailed)
	}
	setOIDCStateCookie(c, state, h.cookieCfg)
	return c.Redirect(authURL, fiber.StatusFound)
}

// CLIStart handles GET /api/v1/auth/oidc/:id/cli/start
// @Summary      Start an OIDC login for the ostra CLI (loopback)
// @Description  RFC 8252 loopback flow with PKCE S256. Validates the request, sets the CLI flow state cookie (os_oidc_cli_state, apart from the browser login cookie) and redirects (302) to the provider; the shared callback then redirects the browser to the SPA confirmation page (/cli/confirm), and only after the user approves there (POST /auth/oidc/cli/confirm) does the browser go to redirect_uri?code=<code>&state=<state>. On failure the callback redirects to redirect_uri?error=<code>&state=<state> (access_denied when the user declined at the provider or cancelled). The code is single use, valid 60 seconds, traded at POST /auth/cli/token. The browser's own session is not touched. An unknown or replayed flow falls back to the SPA login error page.
// @Tags         OIDC
// @Param        id                     path   string  true  "Provider id"
// @Param        redirect_uri           query  string  true  "Loopback URL of the CLI: http://127.0.0.1:<port>/ or http://[::1]:<port>/"
// @Param        code_challenge         query  string  true  "PKCE challenge, base64url SHA-256 of the verifier (43 characters)"
// @Param        code_challenge_method  query  string  true  "Must be S256"  Enums(S256)
// @Param        state                  query  string  true  "CLI state, 16 to 128 URL-safe characters, echoed back"
// @Success      302  "Redirect to the provider"
// @Failure      400  {object}  dto.ErrorResponse  "Invalid request"
// @Failure      404  {object}  dto.ErrorResponse  "Unknown provider or OIDC off"
// @Router       /auth/oidc/{id}/cli/start [get]
func (h *OIDCHandler) CLIStart(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	id := c.Params("id")
	if _, ok := h.oidc.Provider(id); !ok {
		return providerNotFound(c)
	}
	// Copy out of the request: fiber reuses the buffers, and these are stored.
	redirectURI := strings.Clone(c.Query("redirect_uri"))
	challenge := strings.Clone(c.Query("code_challenge"))
	cliState := strings.Clone(c.Query("state"))
	if method := c.Query("code_challenge_method"); method != "S256" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "code_challenge_method must be S256",
		})
	}
	state, authURL, err := h.oidc.StartCLI(c.Context(), id, redirectURI, challenge, cliState, clientInfo(c))
	var invalid *service.InvalidCLIRequestError
	switch {
	case errors.As(err, &invalid):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{Error: "invalid_request", Message: invalid.Message})
	case err != nil:
		// The request is valid here: tell the CLI instead of leaving it waiting.
		slog.Warn("oidc cli start failed", "provider", id, "error", err)
		return redirectLoopback(c, redirectURI, url.Values{"error": {"oidc_failed"}, "state": {cliState}})
	}
	setNamedOIDCStateCookie(c, oidcCLIStateCookie, state, h.cookieCfg, oidcStateMaxAge)
	return c.Redirect(authURL, fiber.StatusFound)
}

// CLIToken handles POST /api/v1/auth/cli/token
// @Summary      Trade a CLI login code for a session
// @Description  Ends the ostra CLI loopback SSO flow: returns the same tokens as POST /auth/login. The code is single use and valid 60 seconds; code_verifier must match the code_challenge of the start request and redirect_uri must be the same. No cookie is set.
// @Tags         OIDC
// @Accept       json
// @Produce      json
// @Param        request  body      dto.CLITokenRequest  true  "Code, PKCE verifier and redirect URI"
// @Success      200      {object}  dto.LoginResponse    "Session tokens"
// @Failure      400      {object}  dto.ErrorResponse    "invalid_request (missing field) or invalid_grant (unknown, expired or used code, wrong verifier or redirect_uri, account gone)"
// @Failure      404      {object}  dto.ErrorResponse    "OIDC is not configured"
// @Failure      500      {object}  dto.ErrorResponse    "Internal error"
// @Failure      503      {object}  dto.ErrorResponse    "Code store unavailable"
// @Router       /auth/cli/token [post]
func (h *OIDCHandler) CLIToken(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	var req dto.CLITokenRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	c.Set("Cache-Control", "no-store")
	result, err := h.oidc.ExchangeCLICode(c.Context(), service.CLITokenInput{
		Code: req.Code, CodeVerifier: req.CodeVerifier, RedirectURI: req.RedirectURI, Client: clientInfo(c),
	})
	switch {
	case errors.Is(err, service.ErrCLIGrantInvalid):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_grant",
			Message: "the code is invalid, expired or already used",
		})
	case errors.Is(err, service.ErrCLIStoreUnavailable):
		return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
			Error:   "service_unavailable",
			Message: "could not verify the code, try again",
		})
	case err != nil:
		slog.Error("oidc cli token failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "token_failed",
			Message: "failed to issue the session",
		})
	}
	return c.JSON(dto.LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
	})
}

// CLIConfirmLookup handles POST /api/v1/auth/oidc/cli/confirm/lookup
// @Summary      Describe a pending CLI login
// @Description  For the confirmation page the SPA shows after the provider login of a CLI flow. Needs the os_oidc_cli_confirm cookie set by the callback in the browser that ran the login; no JWT, that browser has no session. Consumes nothing.
// @Tags         OIDC
// @Accept       json
// @Produce      json
// @Param        request  body      dto.CLIConfirmLookupRequest   true  "Pending request id"
// @Success      200      {object}  dto.CLIConfirmLookupResponse  "Account and request details"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      404      {object}  dto.ErrorResponse  "cli_request_not_found: unknown, expired, decided, or another browser"
// @Failure      503      {object}  dto.ErrorResponse  "Store unavailable"
// @Router       /auth/oidc/cli/confirm/lookup [post]
func (h *OIDCHandler) CLIConfirmLookup(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	var req dto.CLIConfirmLookupRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	c.Set("Cache-Control", "no-store")
	approval, err := h.oidc.LookupCLIApproval(c.Context(), req.Req, c.Cookies(oidcCLIConfirmCookie))
	if err != nil {
		return cliConfirmError(c, err)
	}
	return c.JSON(dto.CLIConfirmLookupResponse{
		Username:    approval.Username,
		DisplayName: approval.DisplayName,
		Provider:    approval.Provider,
		Client:      "ostra CLI",
		CreatedAt:   approval.CreatedAt,
	})
}

// CLIConfirm handles POST /api/v1/auth/oidc/cli/confirm
// @Summary      Approve or cancel a pending CLI login
// @Description  Settles the confirmation of a CLI flow, once. Needs the os_oidc_cli_confirm cookie. On approve the one-time code is created and redirect is <loopback>?code=<code>&state=<state>; on cancel it is <loopback>?error=access_denied&state=<state>. The SPA navigates to it. Clears the cookie.
// @Tags         OIDC
// @Accept       json
// @Produce      json
// @Param        request  body      dto.CLIConfirmRequest   true  "Pending request id and decision"
// @Success      200      {object}  dto.CLIConfirmResponse  "Where to send the browser"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      404      {object}  dto.ErrorResponse  "cli_request_not_found: unknown, expired, decided, or another browser"
// @Failure      500      {object}  dto.ErrorResponse  "Internal error"
// @Failure      503      {object}  dto.ErrorResponse  "Store unavailable"
// @Router       /auth/oidc/cli/confirm [post]
func (h *OIDCHandler) CLIConfirm(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	var req dto.CLIConfirmRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	c.Set("Cache-Control", "no-store")
	decision, err := h.oidc.DecideCLIApproval(c.Context(), req.Req, c.Cookies(oidcCLIConfirmCookie), *req.Approve)
	if err != nil {
		return cliConfirmError(c, err)
	}
	clearOIDCStateCookie(c, oidcCLIConfirmCookie, h.cookieCfg)
	q := url.Values{"state": {decision.State}}
	if decision.Denied {
		q.Set("error", "access_denied")
	} else {
		q.Set("code", decision.Code)
	}
	return c.JSON(dto.CLIConfirmResponse{Redirect: decision.RedirectURI + "?" + q.Encode()})
}

func cliConfirmError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, service.ErrCLIRequestNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "cli_request_not_found",
			Message: "this login request is unknown, expired or already used",
		})
	case errors.Is(err, service.ErrCLIStoreUnavailable):
		return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
			Error:   "service_unavailable",
			Message: "could not check the request, try again",
		})
	}
	slog.Error("oidc cli confirm failed", "error", err)
	return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
		Error:   "confirm_failed",
		Message: "failed to complete the request",
	})
}

// Callback handles GET /api/v1/auth/oidc/:id/callback
// @Summary      Complete an OIDC flow
// @Description  The provider redirects the browser here. Always clears the state cookie and redirects (302) to a fixed hash route of the SPA (<base>/#<route>), or, for a CLI flow, to /cli/confirm?req=<id> of the SPA (a confirmation step, with the os_oidc_cli_confirm cookie), or to the loopback redirect_uri of the CLI with error and state on failure: /auth/callback after a login (the refresh cookie is set), /settings/security?linked=<id> after a link, ?stepup=ok after a step-up (on /settings/security, or /settings/danger when the step-up started there), /auth/login?error=<code> or ?error=<code> on the settings page of the flow on failure.
// @Tags         OIDC
// @Param        id     path   string  true   "Provider id"
// @Param        state  query  string  false  "Flow state"
// @Param        code   query  string  false  "Authorization code"
// @Param        error  query  string  false  "Provider error"
// @Success      302    "Redirect to the SPA"
// @Failure      404    {object}  dto.ErrorResponse  "OIDC is not configured"
// @Router       /auth/oidc/{id}/callback [get]
func (h *OIDCHandler) Callback(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}

	// The state cookies are single use, whatever happens next. A flow answers to
	// one of them: the CLI cookie for a cli flow, the browser one otherwise. Only
	// the one that matches the query state is cleared, so a CLI flow never ends a
	// login the same browser has in progress.
	cookieState := c.Cookies(oidcStateCookie)
	cliCookieState := c.Cookies(oidcCLIStateCookie)
	queryState := strings.Clone(c.Query("state"))
	if cliCookieState != "" && cliCookieState == queryState {
		clearOIDCStateCookie(c, oidcCLIStateCookie, h.cookieCfg)
	} else {
		clearOIDCStateCookie(c, oidcStateCookie, h.cookieCfg)
	}

	id := c.Params("id")
	result, err := h.oidc.Callback(c.Context(), service.CallbackInput{
		ProviderID:     id,
		CookieState:    cookieState,
		CLICookieState: cliCookieState,
		QueryState:     queryState,
		Code:           c.Query("code"),
		IdPError:       c.Query("error"),
		RefreshToken:   c.Cookies(h.cookieCfg.Name),
		Client:         clientInfo(c),
	})
	if err != nil {
		return h.redirectError(c, err)
	}

	switch result.Mode {
	case port.OIDCModeCLI:
		// The loopback is the CLI, not the SPA: no refresh cookie, no spaURL.
		if result.Silent {
			return redirectLoopback(c, result.CLI.RedirectURI, url.Values{"error": {"access_denied"}, "state": {result.CLI.State}})
		}
		// No code yet: the user confirms in the SPA, bound to this browser by a cookie.
		setNamedOIDCStateCookie(c, oidcCLIConfirmCookie, result.CLI.Binder, h.cookieCfg, oidcCLIConfirmMaxAge)
		return h.redirect(c, "/cli/confirm?req="+result.CLI.Req)
	case port.OIDCModeLogin:
		if result.Silent {
			return h.redirect(c, "/auth/login")
		}
		SetRefreshCookie(c, result.Login.RefreshToken, h.refreshMaxAge, h.cookieCfg)
		return h.redirect(c, "/auth/callback")
	case port.OIDCModeLink:
		if result.Silent {
			return h.redirect(c, "/settings/security")
		}
		return h.redirect(c, "/settings/security?linked="+url.QueryEscape(id))
	case port.OIDCModeStepUp:
		path := returnPath(result.Return)
		if result.Silent {
			return h.redirect(c, path)
		}
		return h.redirect(c, path+"?stepup=ok")
	}
	return h.redirectError(c, service.ErrOIDCFailed)
}

// StepUp handles POST /api/v1/auth/oidc/:id/stepup
// @Summary      Start a step-up with a linked provider
// @Description  For an account without a password: returns the provider URL where the user signs in again. On return, sensitive actions are allowed for 5 minutes on this session. JWT only.
// @Tags         OIDC
// @Produce      json
// @Security     BearerAuth
// @Param        id      path      string  true   "Provider id"
// @Param        return  query     string  false  "Page to come back to after the step-up"  Enums(security, danger)  default(security)
// @Success      200  {object}  dto.AuthorizationURLResponse  "Provider URL"
// @Failure      400  {object}  dto.ErrorResponse             "Unknown return value"
// @Failure      401  {object}  dto.ErrorResponse             "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse             "No session bound to the token, refresh first"
// @Failure      404  {object}  dto.ErrorResponse             "Unknown provider or not linked to the account"
// @Failure      409  {object}  dto.ErrorResponse             "The account has a password"
// @Failure      500  {object}  dto.ErrorResponse             "Internal error"
// @Failure      502  {object}  dto.ErrorResponse             "Provider unreachable"
// @Router       /auth/oidc/{id}/stepup [post]
func (h *OIDCHandler) StepUp(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}
	// Copy into a constant: c.Query is only valid during the request.
	var ret port.OIDCReturn
	switch c.Query("return", string(port.OIDCReturnSecurity)) {
	case string(port.OIDCReturnSecurity):
		ret = port.OIDCReturnSecurity
	case string(port.OIDCReturnDanger):
		ret = port.OIDCReturnDanger
	default:
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "return must be security or danger",
		})
	}
	id := c.Params("id")
	if _, ok := h.oidc.Provider(id); !ok {
		return providerNotFound(c)
	}

	state, authURL, err := h.oidc.StartStepUp(c.Context(), auth.AccountID, auth.SessionID, id, ret)
	switch {
	case errors.Is(err, service.ErrPasswordAccount):
		return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
			Error:   "password_account",
			Message: "the account has a password, confirm with it",
		})
	case errors.Is(err, service.ErrStepUpRequired):
		return stepUpRequired(c)
	case errors.Is(err, port.ErrIdentityNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "identity_not_found",
			Message: "the account is not linked to this provider",
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return accountNotFound(c)
	case err != nil:
		return h.startError(c, id, auth.AccountID.String(), err)
	}
	setOIDCStateCookie(c, state, h.cookieCfg)
	return c.JSON(dto.AuthorizationURLResponse{AuthorizationURL: authURL})
}

// Link handles POST /api/v1/auth/oidc/:id/link
// @Summary      Start linking a provider to the account
// @Description  Confirms with the password (accounts that have one) or a recent step-up, then returns the provider URL. On return the identity is linked and the browser lands on /settings/security?linked=<id>. SSO-only accounts send an empty object. JWT only.
// @Tags         OIDC
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                    true  "Provider id"
// @Param        request  body      dto.OIDCConfirmRequest    true  "Password confirmation"
// @Success      200      {object}  dto.AuthorizationURLResponse  "Provider URL"
// @Failure      400      {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse         "Invalid password, or step-up required"
// @Failure      404      {object}  dto.ErrorResponse         "Unknown provider"
// @Failure      500      {object}  dto.ErrorResponse         "Internal error"
// @Failure      502      {object}  dto.ErrorResponse         "Provider unreachable"
// @Failure      503      {object}  dto.ErrorResponse         "Confirmation check unavailable"
// @Router       /auth/oidc/{id}/link [post]
func (h *OIDCHandler) Link(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}
	var req dto.OIDCConfirmRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	id := c.Params("id")
	if _, ok := h.oidc.Provider(id); !ok {
		return providerNotFound(c)
	}
	if !h.confirm(c, auth, req.Password) {
		return nil
	}

	state, authURL, err := h.oidc.Start(c.Context(), id, port.OIDCModeLink, auth.AccountID, auth.SessionID)
	switch {
	case errors.Is(err, service.ErrStepUpRequired):
		return stepUpRequired(c)
	case err != nil:
		return h.startError(c, id, auth.AccountID.String(), err)
	}
	setOIDCStateCookie(c, state, h.cookieCfg)
	return c.JSON(dto.AuthorizationURLResponse{AuthorizationURL: authURL})
}

// Unlink handles DELETE /api/v1/auth/oidc/:id/link
// @Summary      Unlink a provider from the account
// @Description  Confirms with the password (accounts that have one) or a recent step-up. An account without a password keeps at least one linked, configured provider (409 last_login_method). SSO-only accounts send an empty object. JWT only.
// @Tags         OIDC
// @Accept       json
// @Security     BearerAuth
// @Param        id       path  string                  true  "Provider id"
// @Param        request  body  dto.OIDCConfirmRequest  true  "Password confirmation"
// @Success      204      "Unlinked"
// @Failure      400      {object}  dto.ErrorResponse  "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse  "Invalid password, or step-up required"
// @Failure      404      {object}  dto.ErrorResponse  "Nothing linked for this provider"
// @Failure      409      {object}  dto.ErrorResponse  "Last login method"
// @Failure      500      {object}  dto.ErrorResponse  "Internal error"
// @Failure      503      {object}  dto.ErrorResponse  "Confirmation check unavailable"
// @Router       /auth/oidc/{id}/link [delete]
func (h *OIDCHandler) Unlink(c *fiber.Ctx) error {
	if h == nil {
		return providerNotFound(c)
	}
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{Error: "unauthorized"})
	}
	var req dto.OIDCConfirmRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}
	if !h.confirm(c, auth, req.Password) {
		return nil
	}

	err := h.oidc.Unlink(c.Context(), auth.AccountID, c.Params("id"), clientInfo(c))
	switch {
	case errors.Is(err, service.ErrLastLoginMethod):
		return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
			Error:   "last_login_method",
			Message: "set a password or link another provider first",
		})
	case errors.Is(err, port.ErrIdentityNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "identity_not_found",
			Message: "the account is not linked to this provider",
		})
	case err != nil:
		slog.Error("oidc unlink failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "unlink_failed",
			Message: "failed to unlink the provider",
		})
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// confirm proves a sensitive action (password, else step-up). It writes the
// response and returns false on a refusal.
func (h *OIDCHandler) confirm(c *fiber.Ctx, auth *domain.AuthContext, password string) bool {
	err := h.oidc.RequireConfirmation(c.Context(), auth.AccountID, auth.SessionID, password)
	if err == nil {
		return true
	}
	_ = writeConfirmationError(c, auth.AccountID, err)
	return false
}

// writeConfirmationError answers a failed RequireConfirmation. Confirmation
// failures are 403, never 401: clients refresh and retry on a 401. A check that
// cannot run (Redis down) is a 503, never a pass.
func writeConfirmationError(c *fiber.Ctx, accountID uuid.UUID, err error) error {
	switch {
	case errors.Is(err, service.ErrStepUpRequired):
		return stepUpRequired(c)
	case errors.Is(err, service.ErrInvalidCredentials):
		return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
			Error:   "invalid_credentials",
			Message: "invalid confirmation credentials",
		})
	case errors.Is(err, service.ErrAccountNotFound):
		return accountNotFound(c)
	}
	slog.Error("confirmation check failed", "error", err, "account_id", accountID)
	return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
		Error:   "service_unavailable",
		Message: "could not verify the confirmation, try again",
	})
}

func stepUpRequired(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
		Error:   "stepup_required",
		Message: "confirm with your identity provider first",
	})
}

func accountNotFound(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
		Error:   "account_not_found",
		Message: "account not found",
	})
}

func providerNotFound(c *fiber.Ctx) error {
	return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
		Error:   "provider_not_found",
		Message: "unknown provider",
	})
}

// startError answers a flow that could not start: the provider is unreachable or
// the store failed.
func (h *OIDCHandler) startError(c *fiber.Ctx, providerID, accountID string, err error) error {
	if errors.Is(err, port.ErrOIDCUnavailable) {
		slog.Warn("oidc provider unavailable", "provider", providerID, "error", err)
		return c.Status(fiber.StatusBadGateway).JSON(dto.ErrorResponse{
			Error:   "provider_unavailable",
			Message: "the identity provider is unreachable",
		})
	}
	slog.Error("oidc start failed", "provider", providerID, "account_id", accountID, "error", err)
	return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
		Error:   "oidc_failed",
		Message: "failed to start the flow",
	})
}

// normalizeBaseURL reduces a configured base URL to its plain origin. Config
// validation already refuses a "/" or "#" suffix; this is defensive only.
func normalizeBaseURL(base string) string {
	return strings.TrimRight(base, "/#")
}

// spaURL builds the URL of a SPA route. The web app uses a hash router, so the
// route and its query live in the fragment: <base>/#<path>?<query>.
func spaURL(base, path string) string {
	return base + "/#" + path
}

// redirect sends the browser to a fixed route of the SPA. Callers pass
// literals only: nothing from the request picks the destination.
func (h *OIDCHandler) redirect(c *fiber.Ctx, path string) error {
	return c.Redirect(spaURL(h.redirectBaseURL, path), fiber.StatusFound)
}

// redirectError redirects with the code of a service sentinel, anything else is
// oidc_failed. Link and step-up failures go back to the settings page, whatever
// the code; login failures and failures before the flow was known go to the
// login page.
func (h *OIDCHandler) redirectError(c *fiber.Ctx, err error) error {
	code := "oidc_failed"
	for _, known := range []error{
		service.ErrOIDCSignupDisabled, service.ErrOIDCEmailRequired, service.ErrOIDCRegistrationConflict,
		service.ErrOIDCAlreadyLinked, service.ErrOIDCProviderLinked, service.ErrOIDCStepUpFailed,
	} {
		if errors.Is(err, known) {
			code = known.Error()
			break
		}
	}
	var flowErr *service.OIDCFlowError
	if errors.As(err, &flowErr) && flowErr.Mode == port.OIDCModeCLI && flowErr.RedirectURI != "" {
		return redirectLoopback(c, flowErr.RedirectURI, url.Values{"error": {code}, "state": {flowErr.CLIState}})
	}
	if errors.As(err, &flowErr) && (flowErr.Mode == port.OIDCModeLink || flowErr.Mode == port.OIDCModeStepUp) {
		if flowErr.Mode == port.OIDCModeStepUp {
			return h.redirect(c, returnPath(flowErr.Return)+"?error="+code)
		}
		return h.redirect(c, "/settings/security?error="+code)
	}
	return h.redirect(c, "/auth/login?error="+code)
}

// redirectLoopback sends the browser to the CLI's loopback redirect_uri, which was
// validated at start and kept server side. It is the only redirect to a
// client-chosen URL, and only reaches the machine running the browser.
func redirectLoopback(c *fiber.Ctx, redirectURI string, q url.Values) error {
	c.Set("Cache-Control", "no-store")
	return c.Redirect(redirectURI+"?"+q.Encode(), fiber.StatusFound)
}

// returnPath maps a step-up return page to its fixed path.
func returnPath(ret port.OIDCReturn) string {
	if ret == port.OIDCReturnDanger {
		return "/settings/danger"
	}
	return "/settings/security"
}
