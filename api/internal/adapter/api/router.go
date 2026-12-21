package api

import (
	"crypto/subtle"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"github.com/gofiber/swagger"

	"github.com/ostrakon-app/ostrakon/api/docs"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

// Router configures all API routes
type Router struct {
	app                 *fiber.App
	authMiddleware      *middleware.AuthMiddleware
	rateLimiter         *middleware.RateLimiter
	publicRateLimiter   *middleware.PublicRateLimiter
	metrics             *telemetry.Metrics
	metricsSecret       string
	authHandler         *handler.AuthHandler
	apiKeyHandler       *handler.APIKeyHandler
	triggerHandler      *handler.TriggerHandler
	eventHandler        *handler.EventHandler
	scopedStatsHandler  *handler.ScopedStatsHandler
	scopedMetaHandler   *handler.ScopedMetadataHandler
	sharingHandler      *handler.SharingHandler
	tenantHandler       *handler.TenantHandler
	sseHandler          *handler.SSEHandler
	groupHandler        *handler.GroupHandler
	paneHandler         *handler.PaneHandler
	publicPaneHandler   *handler.PublicPaneHandler
	geoIPResolver       middleware.GeoIPResolver
	clientIP            fiber.Handler
	sessionHandler      *handler.SessionHandler
	loginHistoryHandler *handler.LoginHistoryHandler
	oidcHandler         *handler.OIDCHandler
	deviceHandler       *handler.DeviceHandler
	systemInfoHandler   *handler.SystemInfoHandler
	featuresHandler     *handler.SystemFeaturesHandler
	publicTriggersOff   bool
	corsOrigins         string
	cookieConfig        config.CookieConfig
	failsafeStopCh      chan struct{}
}

// RouterConfig holds router dependencies
type RouterConfig struct {
	AuthMiddleware      *middleware.AuthMiddleware
	RateLimiter         *middleware.RateLimiter
	PublicRateLimiter   *middleware.PublicRateLimiter
	Metrics             *telemetry.Metrics
	MetricsSecret       string // Bearer token for /metrics. Empty = no auth.
	AuthHandler         *handler.AuthHandler
	APIKeyHandler       *handler.APIKeyHandler
	TriggerHandler      *handler.TriggerHandler
	EventHandler        *handler.EventHandler
	ScopedStatsHandler  *handler.ScopedStatsHandler
	ScopedMetaHandler   *handler.ScopedMetadataHandler
	SharingHandler      *handler.SharingHandler
	TenantHandler       *handler.TenantHandler
	SSEHandler          *handler.SSEHandler
	GroupHandler        *handler.GroupHandler
	PaneHandler         *handler.PaneHandler
	PublicPaneHandler   *handler.PublicPaneHandler // Optional: nil leaves the public pane routes unregistered
	SessionHandler      *handler.SessionHandler
	LoginHistoryHandler *handler.LoginHistoryHandler
	OIDCHandler         *handler.OIDCHandler   // Optional: nil without a provider or without Redis
	DeviceHandler       *handler.DeviceHandler // Optional: nil without Redis or without a public base URL
	SystemInfoHandler   *handler.SystemInfoHandler
	FeaturesHandler     *handler.SystemFeaturesHandler // Optional: GET /system/features
	PublicTriggersOff   bool                           // public_triggers.enabled=false: every /public/* route answers 404
	GeoIPResolver       middleware.GeoIPResolver       // Optional: enriches ingest events with geo metadata
	CORSOrigins         string                         // Comma-separated list of allowed origins
	SwaggerHost         string                         // Host for Swagger UI (e.g., "api.example.com")
	TrustedProxies      []string                       // CIDR ranges or IPs trusted for proxy headers (X-Forwarded-For)
	ProxyHeader         string                         // Header carrying the client IP, honoured only from TrustedProxies (empty = RemoteAddr only)
	CookieConfig        config.CookieConfig
}

// NewRouter creates a new router with all routes configured
func NewRouter(cfg RouterConfig) *Router {
	// Configure Swagger host dynamically
	if cfg.SwaggerHost != "" {
		docs.SwaggerInfo.Host = cfg.SwaggerHost
	}

	trustedProxies := cfg.TrustedProxies
	if len(trustedProxies) == 0 {
		trustedProxies = []string{"127.0.0.1", "::1"}
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: customErrorHandler,
		// SECURITY: Limit request body size to prevent OOM attacks
		BodyLimit: 10 * 1024 * 1024, // 10MB max
		// ProxyHeader is deliberately NOT set: fiber would return the leftmost (forgeable)
		// X-Forwarded-For entry from c.IP(). Client IP comes from middleware.ClientIP.
		// SECURITY: Only trust proxy headers from known proxies
		// Configure via server.trusted_proxies in config.yaml or OSTRAKON_SERVER_TRUSTED_PROXIES env var
		EnableTrustedProxyCheck: true,
		TrustedProxies:          trustedProxies,
	})

	r := &Router{
		app:                 app,
		authMiddleware:      cfg.AuthMiddleware,
		rateLimiter:         cfg.RateLimiter,
		publicRateLimiter:   cfg.PublicRateLimiter,
		metrics:             cfg.Metrics,
		metricsSecret:       cfg.MetricsSecret,
		authHandler:         cfg.AuthHandler,
		apiKeyHandler:       cfg.APIKeyHandler,
		triggerHandler:      cfg.TriggerHandler,
		eventHandler:        cfg.EventHandler,
		scopedStatsHandler:  cfg.ScopedStatsHandler,
		scopedMetaHandler:   cfg.ScopedMetaHandler,
		sharingHandler:      cfg.SharingHandler,
		tenantHandler:       cfg.TenantHandler,
		sseHandler:          cfg.SSEHandler,
		groupHandler:        cfg.GroupHandler,
		paneHandler:         cfg.PaneHandler,
		publicPaneHandler:   cfg.PublicPaneHandler,
		geoIPResolver:       cfg.GeoIPResolver,
		clientIP:            middleware.ClientIP(cfg.ProxyHeader, trustedProxies),
		sessionHandler:      cfg.SessionHandler,
		loginHistoryHandler: cfg.LoginHistoryHandler,
		oidcHandler:         cfg.OIDCHandler,
		deviceHandler:       cfg.DeviceHandler,
		systemInfoHandler:   cfg.SystemInfoHandler,
		featuresHandler:     cfg.FeaturesHandler,
		publicTriggersOff:   cfg.PublicTriggersOff,
		corsOrigins:         cfg.CORSOrigins,
		cookieConfig:        cfg.CookieConfig,
		failsafeStopCh:      make(chan struct{}),
	}

	r.setupMiddleware()
	r.setupRoutes()

	return r
}

func (r *Router) setupMiddleware() {
	// 1. Recover from panics
	r.app.Use(recover.New())

	// 1b. Resolve the client IP (trusted-proxy aware); must precede every consumer
	r.app.Use(r.clientIP)

	// 2. Request ID
	r.app.Use(requestid.New())

	// 2b. Strip sensitive query params from logged URLs
	r.app.Use(func(c *fiber.Ctx) error {
		if c.Query("token") != "" {
			c.Context().QueryArgs().Del("token")
		}
		return c.Next()
	})

	// 3. Logger
	r.app.Use(requestLogger(os.Stdout))

	// 4. Security headers
	r.app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("X-XSS-Protection", "1; mode=block")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// SECURITY: Additional headers for defense-in-depth
		// SECURITY: Strict CSP for API-only backend — no scripts, no styles, no frames
		c.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		c.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		// Note: HSTS should be set at reverse proxy level in production
		// Uncomment if serving directly over HTTPS:
		// c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		return c.Next()
	})

	// 5. CORS - Restrict to configured origins
	// SECURITY: Default to localhost only if not explicitly configured
	// This prevents CSRF attacks when misconfigured
	corsOrigins := r.corsOrigins
	if corsOrigins == "" {
		corsOrigins = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:3000"
	}
	r.app.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowMethods:     "GET,POST,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization,X-API-Key,X-Ostrakon-Client-Id",
		AllowCredentials: true, // Required for HttpOnly cookies
		ExposeHeaders:    "Content-Type, X-Truncated",
		MaxAge:           86400, // Cache preflight for 24 hours
	}))

	// 5. Prometheus metrics
	if r.metrics != nil {
		r.app.Use(r.metrics.Middleware())
	}
}

func (r *Router) setupRoutes() {
	// Health check (no auth required)
	r.app.Get("/health", r.healthCheck)

	// Prometheus metrics (auth optional via MetricsSecret)
	if r.metrics != nil {
		if r.metricsSecret != "" {
			r.app.Get("/metrics", metricsAuthMiddleware(r.metricsSecret), r.metrics.Handler())
		} else {
			r.app.Get("/metrics", r.metrics.Handler())
		}
	}

	// Swagger documentation
	r.app.Get("/swagger/*", swagger.HandlerDefault)

	// API v1 routes
	v1 := r.app.Group("/api/v1")

	// Auth routes (no auth required for register/login/refresh)
	// Rate limited via publicLimiterMiddleware (fail-safe when no limiter configured)
	auth := v1.Group("/auth")
	auth.Use(r.publicLimiterMiddleware())
	auth.Post("/register", r.registerLimiterMiddleware(), r.authHandler.Register)
	auth.Post("/login", r.authHandler.Login)
	auth.Post("/refresh", r.authHandler.Refresh)

	// OIDC. The provider list always answers ([] when OIDC is off); the flow
	// routes are always registered, a nil handler answers 404 like an unknown provider.
	auth.Get("/oidc/providers", r.oidcHandler.Providers)
	auth.Get("/oidc/:id/start", r.oidcHandler.Start)
	auth.Get("/oidc/:id/callback", r.oidcHandler.Callback)
	auth.Get("/oidc/:id/cli/start", r.oidcHandler.CLIStart)
	auth.Post("/cli/token", r.oidcHandler.CLIToken)
	auth.Post("/oidc/cli/confirm/lookup", r.oidcHandler.CLIConfirmLookup)
	auth.Post("/oidc/cli/confirm", r.oidcHandler.CLIConfirm)

	// Device login of the CLI (RFC 8628). A nil handler answers 404 device_flow_disabled.
	auth.Post("/device/code", r.deviceHandler.Code)
	auth.Post("/device/token", r.deviceHandler.Token)

	// Auth routes (auth required)
	authProtected := auth.Group("", r.authMiddleware.Required())
	authProtected.Get("/me", r.authHandler.Me)
	authProtected.Post("/logout", r.authHandler.Logout)

	// Password change (JWT only - API Keys cannot change account password to prevent account lockout)
	authJWTOnly := auth.Group("", r.authMiddleware.RequireJWTOnly())
	authJWTOnly.Post("/password", r.authHandler.ChangePassword)

	// Display name (JWT only - account settings, like password change and deletion)
	authJWTOnly.Patch("/me", r.authHandler.UpdateMe)

	// OIDC link, unlink and step-up (JWT only, per-account limiter)
	authJWTOnly.Post("/oidc/:id/stepup", r.rateLimiter.Middleware(), r.oidcHandler.StepUp)
	authJWTOnly.Post("/oidc/:id/link", r.rateLimiter.Middleware(), r.oidcHandler.Link)
	authJWTOnly.Delete("/oidc/:id/link", r.rateLimiter.Middleware(), r.oidcHandler.Unlink)

	// Device login confirmation (JWT only, per-account limiter, approve and deny also need the session cookie)
	authJWTOnly.Post("/device/lookup", r.rateLimiter.Middleware(), r.deviceHandler.Lookup)
	authJWTOnly.Post("/device/approve", r.rateLimiter.Middleware(), r.deviceHandler.Approve)
	authJWTOnly.Post("/device/deny", r.rateLimiter.Middleware(), r.deviceHandler.Deny)

	// Logout of every session (JWT only - a leaked API key must not be able to end all sessions)
	authJWTOnly.Post("/logout-all", r.authHandler.LogoutAll)

	// Account deletion (JWT only - irreversible, confirmed by password or username in the body)
	authJWTOnly.Delete("/account", r.authHandler.DeleteAccount)

	// Active sessions and login history (JWT only - API Keys have no sessions)
	if r.sessionHandler != nil {
		authJWTOnly.Get("/sessions", r.sessionHandler.List)
		authJWTOnly.Delete("/sessions/:id", r.sessionHandler.Revoke)
	}
	if r.loginHistoryHandler != nil {
		authJWTOnly.Get("/login-history", r.loginHistoryHandler.List)
	}

	// Account routes (auth required) - usage statistics
	account := v1.Group("/account", r.authMiddleware.Required(), r.rateLimiter.Middleware())
	account.Get("/usage", r.authHandler.Usage)

	// System info (any authenticated account) - build identity and database state
	if r.systemInfoHandler != nil {
		v1.Get("/system/info", r.authMiddleware.Required(), r.rateLimiter.Middleware(), r.systemInfoHandler.Get)
	}

	// Instance feature switches (no auth): the front reads them before login
	if r.featuresHandler != nil {
		v1.Get("/system/features", r.publicLimiterMiddleware(), r.featuresHandler.Get)
	}

	// API Keys routes (JWT auth required - API Keys cannot manage API Keys to prevent privilege escalation)
	keys := v1.Group("/keys", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware())
	keys.Get("/", r.apiKeyHandler.List)
	keys.Post("/", r.apiKeyHandler.Create)
	keys.Delete("/:id", r.apiKeyHandler.Delete)

	// Triggers routes (JWT or API Key auth)
	triggers := v1.Group("/triggers", r.authMiddleware.Required())
	triggers.Get("/", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeTriggerReadAll()), r.triggerHandler.List)
	triggers.Post("/", r.rateLimiter.Middleware(), middleware.RequireTriggerCreate(), r.triggerHandler.Create)
	triggers.Get("/:id", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("read"), r.triggerHandler.Get)
	triggers.Patch("/:id", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.triggerHandler.Update)
	triggers.Delete("/:id", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.triggerHandler.Delete)

	// Events routes (JWT or API Key auth with specific scopes) - use specialized rate limiters
	// GeoIP enrichment is fail-open and only attached to ingest routes.
	geo := middleware.GeoIP(r.geoIPResolver)
	triggers.Post("/:id/events", r.rateLimiter.IngestMiddleware(), geo, middleware.RequireScopeForTrigger("hit"), r.eventHandler.Create)
	triggers.Post("/:id/events/batch", r.rateLimiter.IngestMiddleware(), geo, middleware.RequireScopeForTrigger("hit"), r.eventHandler.CreateBatch)
	triggers.Get("/:id/stats", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.GetStats)
	triggers.Get("/:id/events", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.GetEvents)
	triggers.Get("/:id/events/export", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.ExportEvents)
	triggers.Get("/:id/metadata", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.GetMetadataSchema)
	triggers.Get("/:id/metadata/facets", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.GetMetadataFacets)
	triggers.Get("/:id/geo", r.rateLimiter.StatsMiddleware(), middleware.RequireScopeForTrigger("stats"), r.eventHandler.GetGeo)

	// Events of a scope of triggers (owner, all, group or explicit ids). Authenticated
	// only: the stats scope is checked per trigger by the ScopeResolver, not by a
	// route-level RequireScope. Registered outside the SSE block so it never depends
	// on the stream being enabled.
	v1.Get("/events", r.authMiddleware.Required(), r.rateLimiter.StatsMiddleware(), r.eventHandler.ListEvents)

	// Stats of a scope of triggers, by trigger: same scope rules as GET /events.
	v1.Get("/stats", r.authMiddleware.Required(), r.rateLimiter.StatsMiddleware(), r.scopedStatsHandler.GetScopedStats)

	// Metadata schema, facets and breakdown of a scope of triggers: same scope rules as GET /events.
	v1.Get("/events/schema", r.authMiddleware.Required(), r.rateLimiter.StatsMiddleware(), r.scopedMetaHandler.GetScopedSchema)
	v1.Get("/events/facets", r.authMiddleware.Required(), r.rateLimiter.StatsMiddleware(), r.scopedMetaHandler.GetScopedFacets)
	v1.Get("/events/breakdown", r.authMiddleware.Required(), r.rateLimiter.StatsMiddleware(), r.scopedMetaHandler.GetScopedBreakdown)

	// SSE routes (JWT or API Key auth with scopes)
	if r.sseHandler != nil {
		events := v1.Group("/events", r.authMiddleware.Required())
		events.Get("/stream", middleware.RequireScope(domain.ScopeTriggerStatsAll()), r.sseHandler.StreamAll)
		events.Get("/stream/:id", middleware.RequireScopeForTrigger("stats"), r.sseHandler.StreamTrigger)
	}

	// Sharing routes (JWT auth required - owner only)
	if r.sharingHandler != nil {
		// Access management
		triggers.Post("/:id/access", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.GrantAccess)
		triggers.Get("/:id/access", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.ListAccess)
		triggers.Delete("/:id/access/:accessId", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.RevokeAccess)

		// Invitation management
		triggers.Post("/:id/invitations", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.CreateInvitation)
		triggers.Get("/:id/invitations", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.ListInvitations)
		triggers.Delete("/:id/invitations/:invitationId", r.rateLimiter.Middleware(), middleware.RequireScopeForTrigger("manage"), r.sharingHandler.DeleteInvitation)

		// Accept invitation (any authenticated user)
		invitations := v1.Group("/invitations", r.authMiddleware.Required(), r.rateLimiter.Middleware())
		invitations.Post("/:token/accept", r.sharingHandler.AcceptInvitation)
	}

	// Trigger transfer route (JWT auth required - API keys cannot transfer ownership)
	if r.tenantHandler != nil {
		triggers.Post("/:id/transfer", r.rateLimiter.Middleware(), r.authMiddleware.RequireJWTOnly(), r.tenantHandler.TransferTrigger)
	}

	// Groups routes
	if r.groupHandler != nil {
		groups := v1.Group("/groups", r.authMiddleware.Required())
		groups.Get("/", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupReadAll()), r.groupHandler.List)
		groups.Post("/", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupManage()), r.groupHandler.Create)
		groups.Get("/:id", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupReadAll()), r.groupHandler.Get)
		groups.Patch("/:id", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupManage()), r.groupHandler.Update)
		groups.Delete("/:id", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupManage()), r.groupHandler.Delete)
		groups.Get("/:id/triggers", r.rateLimiter.Middleware(), middleware.RequireScope(domain.ScopeGroupReadAll()), r.groupHandler.GetTriggers)
		groups.Get("/:id/stats", r.rateLimiter.StatsMiddleware(), middleware.RequireScope(domain.ScopeGroupStatsAll()), r.groupHandler.GetStats)
		groups.Get("/:id/geo", r.rateLimiter.StatsMiddleware(), middleware.RequireScope(domain.ScopeGroupStatsAll()), r.groupHandler.GetGeo)
	}

	// Panes routes (JWT only - API keys cannot manage Explore panes)
	if r.paneHandler != nil {
		v1.Get("/triggers/:id/panes", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware(), r.paneHandler.ListByTrigger)
		v1.Get("/groups/:id/panes", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware(), r.paneHandler.ListByGroup)

		v1.Put("/triggers/:id/panes/order", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware(), r.paneHandler.ReorderByTrigger)
		v1.Put("/groups/:id/panes/order", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware(), r.paneHandler.ReorderByGroup)

		panes := v1.Group("/panes", r.authMiddleware.RequireJWTOnly(), r.rateLimiter.Middleware())
		panes.Get("/", r.paneHandler.ListByAccount)
		panes.Post("/", r.paneHandler.Create)
		panes.Patch("/:id", r.paneHandler.Update)
		panes.Delete("/:id", r.paneHandler.Delete)
	}

	// Tenant routes (JWT or API Key auth with scopes)
	if r.tenantHandler != nil {
		tenants := v1.Group("/tenants", r.authMiddleware.Required(), r.rateLimiter.Middleware())

		// Tenant CRUD
		tenants.Get("/", middleware.RequireScope(domain.ScopeTenantReadAll()), r.tenantHandler.List)
		tenants.Post("/", middleware.RequireScope(domain.ScopeTenantAdminAll()), r.tenantHandler.Create)
		tenants.Get("/:id", middleware.RequireScopeForTenant("read"), r.tenantHandler.Get)
		tenants.Patch("/:id", middleware.RequireScopeForTenant("write"), r.tenantHandler.Update)
		tenants.Delete("/:id", middleware.RequireScopeForTenant("delete"), r.tenantHandler.Delete)

		// Member management
		tenants.Get("/:id/members", middleware.RequireScopeForTenant("read"), r.tenantHandler.ListMembers)
		tenants.Patch("/:id/members/:mid", middleware.RequireScopeForTenant("admin"), r.tenantHandler.UpdateMemberRole)
		tenants.Delete("/:id/members/:mid", middleware.RequireScopeForTenant("admin"), r.tenantHandler.RemoveMember)
		tenants.Post("/:id/leave", middleware.RequireScopeForTenant("read"), r.tenantHandler.Leave)

		// Invitation management
		tenants.Get("/:id/invitations", middleware.RequireScopeForTenant("admin"), r.tenantHandler.ListInvitations)
		tenants.Post("/:id/invitations", middleware.RequireScopeForTenant("admin"), r.tenantHandler.CreateInvitation)
		tenants.Delete("/:id/invitations/:iid", middleware.RequireScopeForTenant("admin"), r.tenantHandler.RevokeInvitation)

		// Invitation preview: declared on v1 but under the /tenants prefix, so the group's
		// auth middleware applies (JWT or API key, no scope). Not public on purpose: the
		// preview shows the tenant name and the inviter display name.
		v1.Get("/tenants/invitations/:token", r.tenantHandler.GetInvitationByToken)

		// Accept invitation (auth required, no scope needed - user is accepting for themselves)
		tenantInvitations := v1.Group("/tenants/invitations", r.authMiddleware.Required(), r.rateLimiter.Middleware())
		tenantInvitations.Post("/:token/accept", r.tenantHandler.AcceptInvitation)
	}

	// Public routes (no auth required, IP-based rate limiting)
	// public_triggers.enabled=false: the group answers 404 before any handler or limiter.
	public := v1.Group("/public", r.publicTriggersGuard())
	plm := r.publicLimiterMiddleware()           // general rate limit
	plmStats := r.publicLimiterStatsMiddleware() // stats rate limit

	// Public triggers listing and access
	public.Get("/triggers", plm, r.triggerHandler.ListPublic)
	public.Get("/triggers/:id", plm, r.triggerHandler.GetPublic)
	public.Get("/stats", plmStats, r.scopedStatsHandler.GetPublicScopedStats)
	public.Get("/triggers/:id/stats", plmStats, r.eventHandler.GetStatsPublic)
	public.Get("/triggers/:id/events", plmStats, r.eventHandler.GetEventsPublic)
	public.Get("/triggers/:id/metadata", plmStats, r.eventHandler.GetMetadataSchemaPublic)
	public.Get("/triggers/:id/geo", plmStats, r.eventHandler.GetGeoPublic)
	if r.publicPaneHandler != nil {
		public.Get("/triggers/:id/panes", plm, r.publicPaneHandler.ListByTrigger)
		public.Get("/panes/:id/data", plmStats, r.publicPaneHandler.GetData)
	}
	public.Post("/triggers/:id/events", plm, geo, r.eventHandler.CreatePublic)
	public.Post("/triggers/:id/events/batch", plm, geo, r.eventHandler.CreatePublicBatch)

	// Slug-based public trigger access
	public.Get("/trigger/:slug", plm, r.triggerHandler.GetPublicBySlug)
	public.Post("/trigger/:slug", plm, geo, r.eventHandler.CreatePublicBySlug)
	public.Post("/trigger/:slug/batch", plm, geo, r.eventHandler.CreatePublicBatchBySlug)

	// Public SSE routes
	if r.sseHandler != nil {
		public.Get("/events/stream/:id", plm, r.sseHandler.StreamPublic)
		public.Get("/events/stream/trigger/:slug", plm, r.sseHandler.StreamPublicBySlug)
	}
}

// healthCheck returns service health status
// @Summary      Health check
// @Description  Returns the service health status
// @Tags         System
// @Produce      json
// @Success      200  {object}  object{status=string,service=string}  "Service is up"
// @Router       /health [get]
func (r *Router) healthCheck(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":  "ok",
		"service": "ostrakon",
	})
}

// App returns the fiber app instance
func (r *Router) App() *fiber.App {
	return r.app
}

// Stop terminates background goroutines owned by the router (failsafe limiter
// cleanup) and the underlying rate limiter structs. Call during graceful shutdown.
func (r *Router) Stop() {
	close(r.failsafeStopCh)
	if r.rateLimiter != nil {
		r.rateLimiter.Stop()
	}
	if r.publicRateLimiter != nil {
		r.publicRateLimiter.Stop()
	}
}

// publicTriggersGuard answers 404 on every /public/* route when the instance
// has public triggers disabled (public_triggers.enabled=false).
func (r *Router) publicTriggersGuard() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if r.publicTriggersOff {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "public triggers are disabled on this instance",
			})
		}
		return c.Next()
	}
}

func customErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	message := "internal server error"

	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
		message = e.Message
	}

	return c.Status(code).JSON(fiber.Map{
		"error": message,
		"code":  code,
	})
}

// metricsAuthMiddleware returns a middleware that validates Bearer token for /metrics.
func metricsAuthMiddleware(secret string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := c.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "metrics endpoint requires authentication",
			})
		}
		token := auth[len("Bearer "):]
		if subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "invalid metrics token",
			})
		}
		return c.Next()
	}
}

// publicLimiterMiddleware returns the public rate limiter middleware.
// If no public rate limiter is configured, returns a conservative in-memory fail-safe.
func (r *Router) publicLimiterMiddleware() fiber.Handler {
	if r.publicRateLimiter != nil {
		return r.publicRateLimiter.Middleware()
	}
	return r.failsafePublicLimiter()
}

// registerLimiterMiddleware returns the registration rate limiter middleware.
// If no public rate limiter is configured, returns a conservative in-memory fail-safe.
func (r *Router) registerLimiterMiddleware() fiber.Handler {
	if r.publicRateLimiter != nil {
		return r.publicRateLimiter.RegisterMiddleware()
	}
	return r.failsafePublicLimiter()
}

// publicLimiterStatsMiddleware returns the public stats rate limiter middleware.
func (r *Router) publicLimiterStatsMiddleware() fiber.Handler {
	if r.publicRateLimiter != nil {
		return r.publicRateLimiter.StatsMiddleware()
	}
	return r.failsafePublicLimiter()
}

// failsafePublicLimiter provides a conservative in-memory rate limiter when
// no public rate limiter is configured. 60 req/min per IP.
func (r *Router) failsafePublicLimiter() fiber.Handler {
	type entry struct {
		count     int
		expiresAt time.Time
	}
	var (
		mu      sync.Mutex
		buckets = make(map[string]*entry)
	)
	// Cleanup stale entries periodically, stoppable via failsafeStopCh
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		for {
			select {
			case <-r.failsafeStopCh:
				ticker.Stop()
				return
			case <-ticker.C:
				mu.Lock()
				now := time.Now()
				for k, v := range buckets {
					if now.After(v.expiresAt) {
						delete(buckets, k)
					}
				}
				mu.Unlock()
			}
		}
	}()

	const limit = 60 // 60 req/min per IP

	return func(c *fiber.Ctx) error {
		ip := middleware.GetClientIP(c)
		key := ip + ":" + strconv.FormatInt(time.Now().Unix()/60, 10)

		mu.Lock()
		e, ok := buckets[key]
		if !ok || time.Now().After(e.expiresAt) {
			buckets[key] = &entry{count: 1, expiresAt: time.Now().Add(2 * time.Minute)}
			mu.Unlock()
			return c.Next()
		}
		e.count++
		current := e.count
		mu.Unlock()

		if current > limit {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: "public access rate limit exceeded (fail-safe mode)",
			})
		}
		return c.Next()
	}
}

// invitationTokenRe matches the invitation token carried in the path
// (/invitations/<token>[/accept]): it grants access, so it never reaches a log.
var invitationTokenRe = regexp.MustCompile(`/invitations/[^/?]+`)

// requestLogger writes one access line per request: time, status, latency, method, path, error.
// Headers (X-API-Key, Authorization, Cookie), the query string (SSE ?token=) and the body are
// never part of the format, and the invitation token is masked in the path (BEC-290).
func requestLogger(out io.Writer) fiber.Handler {
	return logger.New(logger.Config{
		Format: "${time} | ${status} | ${latency} | ${method} | ${redactedPath} | ${error}\n",
		Output: out,
		CustomTags: map[string]logger.LogFunc{
			"redactedPath": func(output logger.Buffer, c *fiber.Ctx, _ *logger.Data, _ string) (int, error) {
				return output.WriteString(invitationTokenRe.ReplaceAllString(c.Path(), "/invitations/REDACTED"))
			},
		},
	})
}
