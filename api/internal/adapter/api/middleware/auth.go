package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

const (
	AuthContextKey = "auth"

	// denylistCheckTimeout bounds the revocation check so a slow cache cannot
	// stall authentication; on timeout the account table is consulted instead.
	denylistCheckTimeout = 100 * time.Millisecond
)

// AuthMiddleware handles JWT and API Key authentication
type AuthMiddleware struct {
	jwtService  *service.JWTService
	apiKeyRepo  port.APIKeyRepository
	accountRepo port.AccountRepository
	cache       *redis.Cache
	denylist    port.AccountDenylist
	sessions    port.SessionDenylist
}

// NewAuthMiddleware creates a new auth middleware
func NewAuthMiddleware(
	jwtService *service.JWTService,
	apiKeyRepo port.APIKeyRepository,
	accountRepo port.AccountRepository,
) *AuthMiddleware {
	return &AuthMiddleware{
		jwtService:  jwtService,
		apiKeyRepo:  apiKeyRepo,
		accountRepo: accountRepo,
		cache:       nil,
	}
}

// WithCache adds cache support to the middleware
func (m *AuthMiddleware) WithCache(cache *redis.Cache) *AuthMiddleware {
	m.cache = cache
	return m
}

// WithAccountDenylist adds the denylist that revokes the JWTs of deleted
// accounts. Without it, a deleted account's token stays valid until it expires.
func (m *AuthMiddleware) WithAccountDenylist(denylist port.AccountDenylist) *AuthMiddleware {
	m.denylist = denylist
	return m
}

// WithSessionDenylist adds the denylist that revokes the access tokens of
// revoked sessions (password change, logout, session revoke). Without it, such
// a token stays valid until it expires.
func (m *AuthMiddleware) WithSessionDenylist(sessions port.SessionDenylist) *AuthMiddleware {
	m.sessions = sessions
	return m
}

// Required returns a middleware that requires authentication
func (m *AuthMiddleware) Required() fiber.Handler {
	return func(c *fiber.Ctx) error {
		authCtx, err := m.authenticate(c)
		if err != nil {
			return c.Status(authErrorStatus(err)).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: err.Error(),
			})
		}

		c.Locals(AuthContextKey, authCtx)
		return c.Next()
	}
}

// authErrorStatus maps an authentication error to its HTTP status. A failed
// credential is a 401; an unavailable revocation store is a 500.
func authErrorStatus(err error) int {
	if e, ok := err.(*fiber.Error); ok {
		return e.Code
	}
	return fiber.StatusUnauthorized
}

// Optional returns a middleware that optionally authenticates
func (m *AuthMiddleware) Optional() fiber.Handler {
	return func(c *fiber.Ctx) error {
		authCtx, _ := m.authenticate(c)
		if authCtx != nil {
			c.Locals(AuthContextKey, authCtx)
		}
		return c.Next()
	}
}

// RequireJWTOnly returns a middleware that requires JWT authentication specifically.
// API Keys are rejected even if valid. Use this for sensitive operations like
// API key management to prevent privilege escalation attacks.
func (m *AuthMiddleware) RequireJWTOnly() fiber.Handler {
	return func(c *fiber.Ctx) error {
		authCtx, err := m.authenticate(c)
		if err != nil {
			return c.Status(authErrorStatus(err)).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: err.Error(),
			})
		}

		// Reject API Key authentication for JWT-only endpoints
		if authCtx.AuthType != domain.AuthTypeJWT {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "this endpoint requires JWT authentication, API keys are not allowed",
			})
		}

		c.Locals(AuthContextKey, authCtx)
		return c.Next()
	}
}

func (m *AuthMiddleware) authenticate(c *fiber.Ctx) (*domain.AuthContext, error) {
	// Try JWT first (Authorization: Bearer <token>)
	authHeader := c.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return m.authenticateJWT(c, strings.TrimPrefix(authHeader, "Bearer "))
	}

	// Try API Key (X-API-Key: sk_...)
	apiKey := c.Get("X-API-Key")
	if apiKey != "" {
		return m.authenticateAPIKey(c, apiKey)
	}

	// Fallback to query param for EventSource API (cannot set headers)
	// SECURITY: Only accept ?token= on SSE stream endpoints to prevent
	// credential leakage through logs, browser history, and referrer headers.
	token := c.Query("token")
	if token != "" && strings.HasPrefix(c.Path(), "/api/v1/events/stream") {
		return m.authenticateJWT(c, token)
	}

	return nil, fiber.NewError(fiber.StatusUnauthorized, "no authentication provided")
}

func (m *AuthMiddleware) authenticateJWT(c *fiber.Ctx, token string) (*domain.AuthContext, error) {
	claims, err := m.jwtService.Validate(token)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid token")
	}

	// A deleted account's JWTs stay cryptographically valid until they expire:
	// the denylist is what revokes them.
	denied, err := m.isAccountDenied(c, claims.AccountID)
	if err != nil {
		return nil, err
	}
	if denied {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "account deleted")
	}

	// The token's session may have been revoked since it was issued.
	if m.isSessionDenied(c, claims.SID) {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid token")
	}

	return &domain.AuthContext{
		AccountID: claims.AccountID,
		Plan:      claims.Plan,
		AuthType:  domain.AuthTypeJWT,
		Scopes:    nil, // JWT has full access
		SessionID: claims.SID,
	}, nil
}

func (m *AuthMiddleware) authenticateAPIKey(c *fiber.Ctx, key string) (*domain.AuthContext, error) {
	// Hash the key to find it
	hash := service.HashSHA256(key)

	// Try cache first
	if m.cache != nil {
		cached, err := m.cache.GetAPIKey(c.Context(), hash)
		if err == nil && cached != nil {
			// A cached key can outlive the deletion that purged the cache by a
			// race: never trust a hit without the revocation check.
			denied, err := m.isAccountDenied(c, cached.AccountID)
			if err != nil {
				return nil, err
			}
			if denied {
				return nil, fiber.NewError(fiber.StatusUnauthorized, "account deleted")
			}

			return &domain.AuthContext{
				AccountID: cached.AccountID,
				Plan:      cached.Plan,
				AuthType:  domain.AuthTypeAPIKey,
				Scopes:    cached.Scopes,
			}, nil
		}
	}

	// Cache miss or no cache - lookup in DB
	apiKey, err := m.apiKeyRepo.GetByHash(c.Context(), hash)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError, "authentication error")
	}
	if apiKey == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid API key")
	}

	// Get account for plan info
	account, err := m.accountRepo.GetByID(c.Context(), apiKey.AccountID)
	if err != nil || account == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "account not found")
	}
	if account.IsPendingDeletion() {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "account deleted")
	}

	// The account row was just read, so only the denylist can still revoke it:
	// a deletion that raced this lookup purged the cache and denied the account
	// after the read. Never re-cache a denied account.
	denied, err := m.deniedByDenylist(c, apiKey.AccountID)
	if err != nil {
		// The row exists, so a cache failure cannot re-validate a deleted
		// account on this path.
		slog.Warn("account denylist check failed", "error", err, "account_id", apiKey.AccountID)
	} else if denied {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "account deleted")
	}

	// Cache the result
	if m.cache != nil {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					slog.Error("panic in API key cache goroutine", "error", r, "key_id", apiKey.ID)
				}
			}()
			if err := m.cache.SetAPIKey(context.Background(), hash, &redis.CachedAPIKey{
				ID:        apiKey.ID,
				AccountID: apiKey.AccountID,
				Plan:      account.Plan,
				Scopes:    apiKey.Scopes,
			}); err != nil {
				slog.Warn("failed to cache API key", "error", err, "key_id", apiKey.ID)
			}
		}()
	}

	// Update last used (fire and forget)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic in UpdateLastUsed goroutine", "error", r, "key_id", apiKey.ID)
			}
		}()
		if err := m.apiKeyRepo.UpdateLastUsed(context.Background(), apiKey.ID); err != nil {
			slog.Warn("failed to update API key last_used", "error", err, "key_id", apiKey.ID)
		}
	}()

	return &domain.AuthContext{
		AccountID: apiKey.AccountID,
		Plan:      account.Plan,
		AuthType:  domain.AuthTypeAPIKey,
		Scopes:    apiKey.Scopes,
	}, nil
}

// deniedByDenylist reports whether the account's credentials were revoked. A
// nil denylist (no cache configured) never denies.
func (m *AuthMiddleware) deniedByDenylist(c *fiber.Ctx, accountID uuid.UUID) (bool, error) {
	if m.denylist == nil {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(c.Context(), denylistCheckTimeout)
	defer cancel()

	return m.denylist.IsAccountDenied(ctx, accountID)
}

// isSessionDenied reports whether the session the token was issued for was
// revoked. A token without sid (issued before access tokens carried it) is never
// denied: it expires within the access token lifetime.
//
// It fails open: when the check errors the token is accepted and the error
// logged. Redis is not a hard dependency of authenticated requests (the rate
// limiter runs degraded without it, the account denylist falls back to the
// account table, refresh reads Postgres), and the exposure is bounded by the
// access token lifetime, so an outage must not turn into a full API outage.
// One EXISTS per request, no database lookup.
func (m *AuthMiddleware) isSessionDenied(c *fiber.Ctx, sessionID uuid.UUID) bool {
	if m.sessions == nil || sessionID == uuid.Nil {
		return false
	}

	ctx, cancel := context.WithTimeout(c.Context(), denylistCheckTimeout)
	defer cancel()

	denied, err := m.sessions.IsSessionDenied(ctx, sessionID)
	if err != nil {
		slog.Error("session denylist check failed, accepting the token",
			"error", err, "session_id", sessionID)
		return false
	}
	return denied
}

// isAccountDenied is deniedByDenylist with a fallback to the account table when
// the denylist is unreachable. A missing row, or one pending deletion, means the
// account was deleted, so a cache outage never re-validates a deleted account's
// credentials.
func (m *AuthMiddleware) isAccountDenied(c *fiber.Ctx, accountID uuid.UUID) (bool, error) {
	if m.denylist != nil {
		denied, err := m.deniedByDenylist(c, accountID)
		if err == nil {
			return denied, nil
		}
		slog.Warn("account denylist check failed, falling back to the account table",
			"error", err, "account_id", accountID)
	}

	account, err := m.accountRepo.GetByID(c.Context(), accountID)
	if err != nil {
		return false, fiber.NewError(fiber.StatusInternalServerError, "authentication unavailable")
	}

	return account == nil || account.IsPendingDeletion(), nil
}

// GetAuthContext retrieves the auth context from the request
func GetAuthContext(c *fiber.Ctx) *domain.AuthContext {
	auth, ok := c.Locals(AuthContextKey).(*domain.AuthContext)
	if !ok {
		return nil
	}
	return auth
}

// RequireScope returns a middleware that checks for a specific scope
func RequireScope(scope string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "authentication required",
			})
		}

		if !auth.HasScope(scope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", scope),
			})
		}

		return c.Next()
	}
}

// RequireTriggerCreate guards POST /triggers: trigger:create:* is enough, and
// trigger:manage:* passes through the action hierarchy (manage implies create).
func RequireTriggerCreate() fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "authentication required",
			})
		}

		if !auth.HasScope(domain.ScopeTriggerCreateAll()) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s or %s)", domain.ScopeTriggerCreateAll(), domain.ScopeTriggerManage()),
			})
		}

		return c.Next()
	}
}

// RequireScopeForTrigger checks scope with dynamic trigger ID from params
func RequireScopeForTrigger(action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "authentication required",
			})
		}

		triggerID := c.Params("id")
		if triggerID == "" {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "trigger_id required",
				Message: "trigger id is required",
			})
		}

		// Validate UUID format
		if _, err := uuid.Parse(triggerID); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid trigger_id format",
				Message: "trigger id must be a valid UUID",
			})
		}

		scope := domain.BuildScope("trigger", action, triggerID)
		if !auth.HasScope(scope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", scope),
			})
		}

		return c.Next()
	}
}

// RequireScopeForEvents checks scope with dynamic event target from query
func RequireScopeForTriggersEvent(action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "authentication required",
			})
		}

		triggerID := c.Query("id")
		if triggerID == "" {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "trigger_id required",
				Message: "trigger id is required",
			})
		}

		// Validate UUID format
		if _, err := uuid.Parse(triggerID); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid trigger_id format",
				Message: "trigger id must be a valid UUID",
			})
		}

		scope := domain.BuildScope("trigger", action, triggerID)
		if !auth.HasScope(scope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", scope),
			})
		}

		return c.Next()
	}
}

// RequireScopeForTenant checks scope with dynamic tenant ID from params
func RequireScopeForTenant(action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "authentication required",
			})
		}

		tenantID := c.Params("id")
		if tenantID == "" {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "tenant_id required",
				Message: "tenant id is required",
			})
		}

		// Validate UUID format
		if _, err := uuid.Parse(tenantID); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid tenant_id format",
				Message: "tenant id must be a valid UUID",
			})
		}

		scope := domain.BuildScope("tenant", action, tenantID)
		if !auth.HasScope(scope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", scope),
			})
		}

		return c.Next()
	}
}
