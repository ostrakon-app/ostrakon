package testutil

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// TestApp wraps a Fiber app with all test dependencies
type TestApp struct {
	App *fiber.App

	// Mock repositories - exposed for test setup
	AccountRepo           *mock.MockAccountRepository
	RefreshTokenRepo      *mock.MockRefreshTokenRepository
	TriggerRepo           *mock.MockTriggerRepository
	EventRepo             *mock.MockEventRepository
	APIKeyRepo            *mock.MockAPIKeyRepository
	PublicEventQuotaRepo  *mock.MockPublicEventQuotaRepository
	TriggerAccessRepo     *mock.MockTriggerAccessRepository
	TriggerInvitationRepo *mock.MockTriggerInvitationRepository
	TenantRepo            *mock.MockTenantRepository
	TenantMemberRepo      *mock.MockTenantMemberRepository
	TenantInvitationRepo  *mock.MockTenantInvitationRepository

	// Current test auth context (set before each request)
	authContext *domain.AuthContext
}

// NewTestApp creates a new test application with all mock repositories
func NewTestApp() *TestApp {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			message := "internal server error"

			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
				message = e.Message
			}

			return c.Status(code).JSON(dto.ErrorResponse{
				Error:   message,
				Message: message,
			})
		},
	})

	ta := &TestApp{
		App:                   app,
		AccountRepo:           mock.NewMockAccountRepository(),
		RefreshTokenRepo:      mock.NewMockRefreshTokenRepository(),
		TriggerRepo:           mock.NewMockTriggerRepository(),
		EventRepo:             mock.NewMockEventRepository(),
		APIKeyRepo:            mock.NewMockAPIKeyRepository(),
		PublicEventQuotaRepo:  mock.NewMockPublicEventQuotaRepository(),
		TriggerAccessRepo:     mock.NewMockTriggerAccessRepository(),
		TriggerInvitationRepo: mock.NewMockTriggerInvitationRepository(),
		TenantRepo:            mock.NewMockTenantRepository(),
		TenantMemberRepo:      mock.NewMockTenantMemberRepository(),
		TenantInvitationRepo:  mock.NewMockTenantInvitationRepository(),
	}

	return ta
}

// SetAuthContext sets the auth context for subsequent requests
func (ta *TestApp) SetAuthContext(auth *domain.AuthContext) {
	ta.authContext = auth
}

// ClearAuthContext clears the auth context
func (ta *TestApp) ClearAuthContext() {
	ta.authContext = nil
}

// SetJWTAuth sets a JWT auth context for the specified account
func (ta *TestApp) SetJWTAuth(accountID uuid.UUID) {
	ta.authContext = &domain.AuthContext{
		AccountID: accountID,
		Plan:      domain.PlanFree,
		AuthType:  domain.AuthTypeJWT,
	}
}

// SetAPIKeyAuth sets an API key auth context with specified scopes
func (ta *TestApp) SetAPIKeyAuth(accountID uuid.UUID, scopes []string) {
	ta.authContext = &domain.AuthContext{
		AccountID: accountID,
		Plan:      domain.PlanFree,
		AuthType:  domain.AuthTypeAPIKey,
		Scopes:    scopes,
	}
}

// MockAuthRequired returns a middleware that uses the test app's auth context
func (ta *TestApp) MockAuthRequired() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if ta.authContext == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
				Error:   "unauthorized",
				Message: "no authentication provided",
			})
		}
		c.Locals(middleware.AuthContextKey, ta.authContext)
		return c.Next()
	}
}

// MockAuthOptional returns a middleware that optionally uses the test app's auth context
func (ta *TestApp) MockAuthOptional() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if ta.authContext != nil {
			c.Locals(middleware.AuthContextKey, ta.authContext)
		}
		return c.Next()
	}
}

// Reset clears all mock state for test isolation
func (ta *TestApp) Reset() {
	ta.AccountRepo.Reset()
	ta.RefreshTokenRepo.Reset()
	ta.TriggerRepo.Reset()
	ta.EventRepo.Reset()
	ta.APIKeyRepo.Reset()
	ta.PublicEventQuotaRepo.Reset()
	ta.TriggerAccessRepo.Reset()
	ta.TriggerInvitationRepo.Reset()
	ta.TenantRepo.Reset()
	ta.TenantMemberRepo.Reset()
	ta.TenantInvitationRepo.Reset()
	ta.authContext = nil
}

// PerformRequest executes an HTTP request against the test app
func (ta *TestApp) PerformRequest(req *http.Request) (*http.Response, error) {
	return ta.App.Test(req, -1)
}

// PerformRequestNoError executes an HTTP request and panics on error (for cleaner tests)
func (ta *TestApp) PerformRequestNoError(req *http.Request) *http.Response {
	resp, err := ta.PerformRequest(req)
	if err != nil {
		panic(err)
	}
	return resp
}

// RegisterRoute is a helper to register a single route for testing a handler
func (ta *TestApp) RegisterRoute(method, path string, handlers ...fiber.Handler) {
	switch method {
	case http.MethodGet:
		ta.App.Get(path, handlers...)
	case http.MethodPost:
		ta.App.Post(path, handlers...)
	case http.MethodPatch:
		ta.App.Patch(path, handlers...)
	case http.MethodPut:
		ta.App.Put(path, handlers...)
	case http.MethodDelete:
		ta.App.Delete(path, handlers...)
	}
}

// RegisterProtectedRoute registers a route with mock auth middleware
func (ta *TestApp) RegisterProtectedRoute(method, path string, handler fiber.Handler) {
	ta.RegisterRoute(method, path, ta.MockAuthRequired(), handler)
}

// RegisterPublicRoute registers a route without auth middleware
func (ta *TestApp) RegisterPublicRoute(method, path string, handler fiber.Handler) {
	ta.RegisterRoute(method, path, handler)
}
