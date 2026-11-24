package testutil

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
)

// AuthorizedRequest adds a Bearer token to the Authorization header
func AuthorizedRequest(req *http.Request, token string) *http.Request {
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

// APIKeyRequest adds an API key to the X-API-Key header
func APIKeyRequest(req *http.Request, apiKey string) *http.Request {
	req.Header.Set("X-API-Key", apiKey)
	return req
}

// InjectAuthContext injects an AuthContext into the fiber context locals
// This is useful for testing handlers in isolation without going through middleware
func InjectAuthContext(c *fiber.Ctx, auth *domain.AuthContext) {
	c.Locals(middleware.AuthContextKey, auth)
}

// MockAuthMiddleware returns a fiber handler that injects a predefined AuthContext
func MockAuthMiddleware(auth *domain.AuthContext) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if auth != nil {
			c.Locals(middleware.AuthContextKey, auth)
		}
		return c.Next()
	}
}

// MockRequiredAuth returns a middleware that injects auth or returns 401
func MockRequiredAuth(auth *domain.AuthContext) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if auth == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "unauthorized",
			})
		}
		c.Locals(middleware.AuthContextKey, auth)
		return c.Next()
	}
}

// TestJWTAuthContext creates a JWT auth context for testing
func TestJWTAuthContext(accountID uuid.UUID) *domain.AuthContext {
	return factory.ValidJWTAuthContext(accountID)
}

// TestAPIKeyAuthContext creates an API key auth context for testing
func TestAPIKeyAuthContext(accountID uuid.UUID, scopes []string) *domain.AuthContext {
	return factory.ValidAPIKeyAuthContext(accountID, scopes)
}

// TestAdminAuthContext creates an admin JWT auth context for testing
func TestAdminAuthContext(accountID uuid.UUID) *domain.AuthContext {
	return factory.NewAuthContextBuilder().
		WithAccountID(accountID).
		WithPlan(domain.PlanAdmin).
		AsJWT().
		Build()
}
