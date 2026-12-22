package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/geoip"
	oidcAdapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/oidc"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	redisAdapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/worker"
	"github.com/ostrakon-app/ostrakon/api/internal/buildinfo"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/devseed"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the API server",
	Long:  `Start the Ostrakon API server with all configured services.`,
	RunE:  runServe,
}

func init() {
	rootCmd.AddCommand(serveCmd)
}

func runServe(cmd *cobra.Command, args []string) error {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// The providers are validated at boot so a misconfigured one stops the server.
	oidcProviders, err := config.LoadOIDCProviders(cfg, config.Getenv(devseed.EnvName) == devseed.EnvDev, config.Getenv)
	if err != nil {
		return fmt.Errorf("invalid OIDC configuration: %w", err)
	}

	// Configure log level
	var logLevel slog.Level
	switch strings.ToLower(cfg.Log.Level) {
	case "debug":
		logLevel = slog.LevelDebug
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		logLevel = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	})))

	build := buildinfo.Get()
	slog.Info("build info",
		"version", build.Version,
		"commit", build.Commit,
		"build_date", build.BuildDate,
	)

	slog.Info("configuration loaded",
		"server.host", cfg.Server.Host,
		"server.port", cfg.Server.Port,
		"edition", cfg.Edition,
		"plans.enabled", cfg.PlansEnabled(),
		"public_triggers.enabled", cfg.PublicTriggersEnabled(),
	)
	if !cfg.PlansEnabled() {
		slog.Warn("plans are disabled: no plan limits and no quotas are applied; set edition: saas or plans.enabled: true for a hosted instance",
			"edition", cfg.Edition)
	}

	// Initialize GeoIP resolver. Fail-open: a missing or unreadable database
	// disables enrichment without blocking ingestion or startup.
	geoResolver, err := geoip.NewResolver(cfg.GeoIP.Enabled, cfg.GeoIP.Database)
	if err != nil {
		slog.Warn("geoip enrichment disabled: failed to open database", "error", err)
	}
	var geoIPResolver middleware.GeoIPResolver
	if geoResolver != nil {
		defer geoResolver.Close()
		geoIPResolver = geoResolver
		slog.Info("geoip enrichment enabled", "database", cfg.GeoIP.Database)
	}

	ctx := context.Background()

	// Initialize database connection
	db, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer db.Close()
	slog.Info("database connected")
	db.WarnIfPoolExceedsServer(ctx, cfg.Database.MaxOpenConns)
	telemetry.RegisterDBPool(db.Pool)

	// Apply the pending migrations before anything reads the schema. A no-op on
	// an up-to-date schema, serialized across instances by golang-migrate's
	// advisory lock, and it refuses to start on a dirty schema. Off with
	// database.auto_migrate=false, where `ostrakon-api migrate up` is the
	// operator's job (the Docker image entrypoint runs it before serve).
	if cfg.Database.AutoMigrate {
		slog.Info("applying pending database migrations")
		if err := db.MigrateUp(); err != nil {
			return fmt.Errorf("database auto-migration failed: %w", err)
		}
	}

	// Warn (never fail) when the applied schema is behind the latest embedded
	// migration, so a stale dev/prod database is visible at startup.
	if applied, _, err := db.MigrateStatus(); err != nil {
		slog.Warn("failed to read current migration version", "error", err)
	} else if latest, err := postgres.LatestMigrationVersion(); err != nil {
		slog.Warn("failed to read latest embedded migration version", "error", err)
	} else if postgres.MigrationLags(applied, latest) {
		slog.Warn("database schema is behind the latest migration; run `make migrate-up-dev`",
			"current_version", applied,
			"expected_version", latest,
		)
	}

	// The events pagination reads events.id, which is only NOT NULL and indexed
	// once the whole BEC-202 migration chain ran. Refuse to serve before that
	// (deployment order: docs/features/events-id-cursor.md).
	if err := postgres.NewEventRepository(db).CheckEventIDsReady(ctx); err != nil {
		return fmt.Errorf("events schema check failed (run `ostrakon-api migrate up`, after `migrate backfill-event-ids` on an existing database): %w", err)
	}

	// Initialize Redis connection
	redisClient, err := redisAdapter.New(ctx, cfg.Redis)
	if err != nil {
		slog.Warn("failed to connect to redis, running in degraded mode", "error", err)
		// Continue without Redis - will use in-memory rate limiting
	} else {
		defer redisClient.Close()
		slog.Info("redis connected")
	}

	// Initialize repositories
	accountRepo := postgres.NewAccountRepository(db)
	refreshTokenRepo := postgres.NewRefreshTokenRepository(db)
	apiKeyRepo := postgres.NewAPIKeyRepository(db)
	triggerRepo := postgres.NewTriggerRepository(db)
	eventRepo := postgres.NewEventRepository(db)
	quotaRepo := postgres.NewPublicEventQuotaRepository(db)
	triggerAccessRepo := postgres.NewTriggerAccessRepository(db)
	triggerInvitationRepo := postgres.NewTriggerInvitationRepository(db)

	groupRepo := postgres.NewGroupRepository(db)
	paneRepo := postgres.NewPaneRepository(db)
	sessionRepo := postgres.NewSessionRepository(db)
	loginEventRepo := postgres.NewLoginEventRepository(db)

	// Initialize tenant repositories
	tenantRepo := postgres.NewTenantRepository(db)
	tenantMemberRepo := postgres.NewTenantMemberRepository(db)
	tenantInvitationRepo := postgres.NewTenantInvitationRepository(db)

	// Initialize ingest worker (start is deferred until SSE broadcaster is configured)
	ingestWorker := worker.NewIngestWorker(eventRepo, cfg.Buffer)

	// Initialize services
	jwtService := service.NewJWTService(cfg.Auth)
	authService := service.NewAuthService(accountRepo, refreshTokenRepo, jwtService, cfg.Auth)
	authService.WithUsageRepos(triggerRepo, eventRepo) // Enable usage tracking
	sessionService := service.NewSessionService(sessionRepo)
	loginEventService := service.NewLoginEventService(loginEventRepo)
	sessionService.WithLoginEventService(loginEventService) // Audit session revocations
	authService.WithSessionService(sessionService)          // Track active sessions
	authService.WithLoginEventService(loginEventService)    // Record login history
	identityRepo := postgres.NewAuthIdentityRepository(db)
	authService.WithIdentityRepository(identityRepo) // Linked identities on GET /auth/me
	apiKeyService := service.NewAPIKeyService(apiKeyRepo, triggerRepo)
	triggerService := service.NewTriggerService(triggerRepo, accountRepo)
	triggerService.WithTriggerAccessRepo(triggerAccessRepo)
	triggerService.WithQuotaRepo(quotaRepo)
	triggerService.WithGroupRepo(groupRepo)
	triggerService.WithTenantMemberRepo(tenantMemberRepo)
	triggerService.WithTenantRepo(tenantRepo)
	scopeResolver := service.NewScopeResolver(triggerRepo, triggerAccessRepo, tenantMemberRepo, groupRepo)
	triggerService.WithScopeResolver(scopeResolver)
	eventService := service.NewEventService(ingestWorker, triggerRepo, accountRepo, eventRepo, quotaRepo)
	eventService.WithTriggerAccessRepo(triggerAccessRepo)
	eventService.WithTenantRepo(tenantRepo)
	eventService.WithStatsTimeout(cfg.Stats.Timeout)
	permissionService := service.NewPermissionService(triggerRepo, triggerAccessRepo, triggerInvitationRepo)

	// Initialize tenant service
	tenantService := service.NewTenantService(tenantRepo, tenantMemberRepo, tenantInvitationRepo, accountRepo)
	tenantService.WithTriggerRepo(triggerRepo)

	// Plans disabled (community edition by default): every plan limit and quota
	// is lifted here, in the rate limiter and in the auth handler. The guard
	// refuses to start when accounts or tenants are on a paid plan (a hosted instance that
	// lost its edition setting), after the migrations so the table exists.
	if err := service.CheckPlansConfig(ctx, cfg.PlansEnabled(), accountRepo, tenantRepo); err != nil {
		return err
	}
	if !cfg.PlansEnabled() {
		authService.WithPlansDisabled()
		triggerService.WithPlansDisabled()
		eventService.WithPlansDisabled()
		tenantService.WithPlansDisabled()
	}

	groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo)
	groupService.WithTenantMemberRepo(tenantMemberRepo)
	groupService.WithTenantRepo(tenantRepo)
	groupService.WithStatsTimeout(cfg.Stats.Timeout)

	// Initialize authorization service
	authorizationService := service.NewAuthorizationService(triggerRepo, triggerAccessRepo)
	authorizationService.WithTenantMemberRepo(tenantMemberRepo)

	// Warn at startup when the switch is off and public triggers are left in the database.
	warnCtx, warnCancel := context.WithTimeout(ctx, 5*time.Second)
	warnPublicTriggersDisabled(warnCtx, slog.Default(), cfg.PublicTriggersEnabled(), triggerRepo)
	warnCancel()

	// Public triggers disabled: visibility=public is refused, and a trigger already
	// public in the database reads as a private one (the /public/* routes are off
	// in the router).
	if !cfg.PublicTriggersEnabled() {
		triggerService.WithPublicTriggersDisabled()
		authorizationService.WithPublicTriggersDisabled()
		scopeResolver.WithPublicTriggersDisabled()
	}

	// Wire authorization service to trigger service for enhanced permission checks
	triggerService.WithAuthorizationService(authorizationService)

	paneService := service.NewPaneService(paneRepo, authorizationService, groupRepo).WithTenantMemberRepo(tenantMemberRepo).WithDefaultPanes(eventRepo, triggerRepo)

	// Wire authorization service to event, permission, and API key services
	eventService.WithAuthorizationService(authorizationService)
	eventService.WithScopeResolver(scopeResolver)
	permissionService.WithAuthorizationService(authorizationService)
	apiKeyService.WithAuthorizationService(authorizationService)

	// Initialize cache if Redis is available
	var cache *redisAdapter.Cache
	if redisClient != nil {
		cache = redisAdapter.NewCache(redisClient.Client())
		// Wire cache to apiKeyService
		apiKeyService.WithCache(cache)
		// A deleted account must not keep authenticating from a cached API key
		// or with an unexpired JWT.
		authService.WithCredentialRevocation(cache, cache)
		// A revoked session (password change, logout, session revoke) must not
		// keep authenticating from an unexpired access token.
		sessionService.WithSessionDenylist(cache, jwtService.GetExpiry())
	}

	// Initialize middleware
	authMiddleware := middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo)
	if cache != nil {
		authMiddleware.WithCache(cache)
		authMiddleware.WithAccountDenylist(cache)
		authMiddleware.WithSessionDenylist(cache)
	}

	var rateLimiter *middleware.RateLimiter
	var publicRateLimiter *middleware.PublicRateLimiter
	if redisClient != nil {
		rateLimiter = middleware.NewRateLimiter(redisClient.Client())
		publicRateLimiter = middleware.NewPublicRateLimiter(redisClient.Client(), 30, 120) // 30 req/min general, 120 req/min stats
	} else {
		rateLimiter = middleware.NewRateLimiter(nil)
		rateLimiter.SetDegraded(true)
		publicRateLimiter = middleware.NewPublicRateLimiter(nil, 30, 120)
	}
	if !cfg.PlansEnabled() {
		rateLimiter.WithPlansDisabled() // the IP-based public limiter is not a plan limit and stays
	}

	// Initialize metrics
	metrics := telemetry.NewMetrics()

	// Initialize SSE components if enabled and Redis is available
	var sseManager *sse.Manager
	var ssePublisher *sse.Publisher
	var sseSubscriber *sse.Subscriber
	var sseHandler *handler.SSEHandler
	var streamControl *sse.ClusterStreams

	if cfg.SSE.Enabled {
		sseManager = sse.NewManager(cfg.SSE)

		if redisClient != nil {
			// Initialize SSE publisher and subscriber for multi-instance support
			ssePublisher = sse.NewPublisher(redisClient.Client(), cfg.SSE)
			ssePublisher.StartHealthCheck(10 * time.Second)
			sseSubscriber = sse.NewSubscriber(redisClient.Client(), sseManager)

			// Start subscriber to listen for events from other instances
			if err := sseSubscriber.Start(); err != nil {
				slog.Error("failed to start SSE subscriber", "error", err)
			} else {
				slog.Info("SSE subscriber started")
			}

			// Wire broadcaster to ingest worker
			ingestWorker.WithBroadcaster(ssePublisher)
			slog.Info("SSE enabled with Redis pub/sub for multi-instance support")
		} else {
			// Use local publisher when Redis is unavailable
			localPublisher := sse.NewLocalPublisher(sseManager)
			ingestWorker.WithBroadcaster(localPublisher)
			slog.Warn("SSE enabled but Redis unavailable - using local broadcast only (single instance)")
		}

		sseHandler = handler.NewSSEHandler(sseManager, triggerService, authorizationService)

		// Stream control is applied locally and broadcast to the other
		// instances: a deleted account's streams must not stay open anywhere,
		// and a trigger change must reach every instance's clients.
		// Unscoped streams keep a transferred trigger only while the account can
		// still read its stats, as they resolve it at connect.
		sseManager.WithTriggerAccessChecker(func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error) {
			return authorizationService.CanAccessTrigger(ctx, &service.AuthSubject{Type: "account", AccountID: accountID}, triggerID, domain.ActionStats)
		})
		// Streams re-evaluate whether they read a trigger through its public
		// visibility alone when its access is revoked or transferred (BEC-222).
		sseManager.WithPublicOnlyChecker(func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error) {
			trigger, err := triggerService.GetByID(ctx, triggerID)
			if err != nil {
				return false, err
			}
			return !authorizationService.HasPrivilegedAccess(ctx, &service.AuthSubject{Type: "account", AccountID: accountID}, trigger, domain.ActionStats), nil
		})
		streamControl = sse.NewClusterStreams(sseManager, ssePublisher)
		authService.WithStreamRegistry(streamControl)
		tenantService.WithStreamRegistry(streamControl)
		triggerService.WithStreamRegistry(streamControl)
		permissionService.WithStreamRegistry(streamControl)
	}

	// Start ingest worker after SSE broadcaster is configured to avoid race condition
	ingestWorker.Start()

	// Initialize retention worker
	retentionWorker := worker.NewRetentionWorker(eventRepo, refreshTokenRepo, cfg.Retention.CleanupInterval)
	retentionWorker.WithTenantInvitationRepo(tenantInvitationRepo)
	retentionWorker.WithTriggerInvitationRepo(triggerInvitationRepo)
	retentionWorker.WithSessionRepo(sessionRepo)
	retentionWorker.Start()

	// Business gauges and the events_hourly refresh lag, refreshed off the scrape path.
	metricsCollector := worker.NewMetricsCollectorWorker(postgres.NewMetricsRepository(db), cfg.Metrics.CollectInterval)
	metricsCollector.Start()

	// Account purge worker: finishes the deletions DELETE /auth/account accepted
	// (and resumes the ones a restart interrupted).
	accountPurgeWorker := worker.NewAccountPurgeWorker(accountRepo, 10*time.Second)
	accountPurgeWorker.Start()

	// Initialize handlers
	authHandler := handler.NewAuthHandler(authService)
	if !cfg.PlansEnabled() {
		authHandler.WithPlansDisabled()
	}
	if !cfg.Signup.Enabled {
		authHandler.WithSignupClosed()
	}
	authHandler.WithRateLimiter(rateLimiter)                                        // Enable usage RPM tracking
	authHandler.WithCookieConfig(cfg.Cookie, int(cfg.Auth.RefreshExpiry.Seconds())) // Enable HttpOnly cookie support

	// OIDC needs Redis for its flows and step-up marks: without it the service and
	// its routes do not exist (the provider list answers []).
	var oidcHandler *handler.OIDCHandler
	if len(oidcProviders) > 0 {
		providerNames := make(map[string]string, len(oidcProviders))
		for _, p := range oidcProviders {
			providerNames[p.ID] = p.Name
		}
		authHandler.WithProviderNames(providerNames)
		if redisClient == nil {
			slog.Warn("OIDC providers are configured but Redis is unavailable: OIDC login is disabled")
		} else {
			httpClient := &http.Client{Timeout: 10 * time.Second}
			providers := make([]port.OIDCProvider, 0, len(oidcProviders))
			for _, p := range oidcProviders {
				providers = append(providers, oidcAdapter.New(p, cfg.Auth.OIDC.RedirectBaseURL, httpClient))
			}
			oidcService := service.NewOIDCService(providers, redisAdapter.NewOIDCFlowStore(redisClient.Client()),
				accountRepo, identityRepo, refreshTokenRepo, authService, loginEventService)
			if !cfg.Signup.Enabled {
				oidcService.WithSignupClosed() // signup.enabled=false closes SSO signup too
			}
			authHandler.WithOIDC(oidcService)
			cookieMaxAge := int(cfg.Auth.RefreshExpiry.Seconds())
			oidcHandler = handler.NewOIDCHandler(oidcService, cfg.Auth.OIDC.RedirectBaseURL, cfg.Cookie, cookieMaxAge)
			slog.Info("OIDC enabled", "providers", len(providers))
		}
	}
	// The device login needs Redis for its codes and the public base URL for the confirm page.
	var deviceHandler *handler.DeviceHandler
	if redisClient != nil && cfg.Auth.OIDC.RedirectBaseURL != "" {
		deviceService := service.NewDeviceGrantService(redisAdapter.NewDeviceGrantStore(redisClient.Client()),
			accountRepo, refreshTokenRepo, authService, loginEventService)
		deviceHandler = handler.NewDeviceHandler(deviceService, cfg.Auth.OIDC.RedirectBaseURL, cfg.Cookie.Name, rateLimiter)
		slog.Info("device login enabled")
	}
	apiKeyHandler := handler.NewAPIKeyHandler(apiKeyService)
	triggerHandler := handler.NewTriggerHandler(triggerService, eventRepo)
	if streamControl != nil {
		triggerHandler.WithStreamSubscriptions(streamControl)
	}
	eventHandler := handler.NewEventHandler(eventService)
	scopedStatsHandler := handler.NewScopedStatsHandler(service.NewScopedStatsService(
		scopeResolver, eventRepo, triggerRepo))
	scopedMetaService := service.NewScopedMetadataService(scopeResolver, eventRepo)
	scopedMetaHandler := handler.NewScopedMetadataHandler(scopedMetaService)
	sharingHandler := handler.NewSharingHandler(permissionService)
	tenantHandler := handler.NewTenantHandler(tenantService)
	groupHandler := handler.NewGroupHandler(groupService, eventRepo)
	paneHandler := handler.NewPaneHandler(paneService)
	publicPaneHandler := handler.NewPublicPaneHandler(service.NewPublicPaneService(paneRepo, triggerRepo, scopedMetaService, authorizationService))
	sessionHandler := handler.NewSessionHandler(sessionService)
	sessionHandler.WithCookieConfig(cfg.Cookie)
	loginHistoryHandler := handler.NewLoginHistoryHandler(loginEventService)
	systemInfoHandler := handler.NewSystemInfoHandler(service.NewSystemInfoService(
		postgres.NewSystemInfoRepository(db), build, runtimeEnvironment()).WithEdition(cfg.Edition, cfg.PlansEnabled()))

	// Initialize router
	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware:      authMiddleware,
		RateLimiter:         rateLimiter,
		PublicRateLimiter:   publicRateLimiter,
		PublicTriggersOff:   !cfg.PublicTriggersEnabled(),
		FeaturesHandler:     handler.NewSystemFeaturesHandler(cfg.Edition, cfg.PublicTriggersEnabled(), cfg.Signup.Enabled),
		Metrics:             metrics,
		MetricsSecret:       cfg.Server.MetricsSecret,
		AuthHandler:         authHandler,
		APIKeyHandler:       apiKeyHandler,
		TriggerHandler:      triggerHandler,
		PublicPaneHandler:   publicPaneHandler,
		EventHandler:        eventHandler,
		ScopedStatsHandler:  scopedStatsHandler,
		ScopedMetaHandler:   scopedMetaHandler,
		SharingHandler:      sharingHandler,
		TenantHandler:       tenantHandler,
		SSEHandler:          sseHandler,
		GroupHandler:        groupHandler,
		PaneHandler:         paneHandler,
		SessionHandler:      sessionHandler,
		LoginHistoryHandler: loginHistoryHandler,
		OIDCHandler:         oidcHandler,
		DeviceHandler:       deviceHandler,
		SystemInfoHandler:   systemInfoHandler,
		GeoIPResolver:       geoIPResolver,
		CORSOrigins:         cfg.CORS.Origins,
		SwaggerHost:         cfg.Server.SwaggerHost,
		TrustedProxies:      cfg.Server.TrustedProxies,
		ProxyHeader:         cfg.Server.ProxyHeader,
		CookieConfig:        cfg.Cookie,
	})

	// Security warnings
	if cfg.Server.MetricsSecret == "" {
		slog.Warn("SECURITY: /metrics endpoint is unauthenticated. Set server.metrics_secret or OSTRAKON_SERVER_METRICS_SECRET")
	}
	if cfg.Database.SSLMode == "disable" {
		slog.Warn("SECURITY: database SSL is disabled. Set database.ssl_mode to 'require' in production")
	}

	if !cfg.Cookie.Secure {
		slog.Warn("SECURITY: cookie.secure is false. Set cookie.secure to true in production (HTTPS required)")
	}
	// Start server in goroutine
	serverAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("starting server", "address", serverAddr)
		if err := router.App().Listen(serverAddr); err != nil {
			slog.Error("server error", "error", err)
			serverErr <- err
		}
	}()

	// Wait for shutdown signal or server error
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	var sig os.Signal
	select {
	case sig = <-quit:
	case err := <-serverErr:
		slog.Error("server failed to start, exiting", "error", err)
		return fmt.Errorf("server listen failed: %w", err)
	}

	slog.Info("received shutdown signal", "signal", sig)

	// Graceful shutdown
	slog.Info("shutting down server...")

	// Create shutdown context with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()

	// Shutdown Fiber server
	if err := router.App().ShutdownWithContext(shutdownCtx); err != nil {
		slog.Error("error shutting down server", "error", err)
	}

	// Stop rate limiter goroutines (health checks + in-memory cleanup)
	router.Stop()

	// Stop SSE components
	if sseSubscriber != nil {
		if err := sseSubscriber.Stop(); err != nil {
			slog.Error("error stopping SSE subscriber", "error", err)
		}
	}
	if ssePublisher != nil {
		ssePublisher.Shutdown()
	}
	if sseManager != nil {
		if err := sseManager.Shutdown(shutdownCtx); err != nil {
			slog.Error("error shutting down SSE manager", "error", err)
		}
	}

	// Stop retention worker
	retentionWorker.Stop()

	// Stop metrics collector
	metricsCollector.Stop()

	// Stop account purge worker (pending purges resume on the next start)
	accountPurgeWorker.Stop()

	// Flush ingest buffer
	ingestWorker.Shutdown(10 * time.Second)

	slog.Info("server stopped gracefully")
	return nil
}

// runtimeEnvironment names the deployment environment reported by
// /api/v1/system/info. OSTRAKON_ENV=dev is set by the dev compose stack;
// anything unset is a production deployment.
func runtimeEnvironment() string {
	if env := config.Getenv(devseed.EnvName); env != "" {
		return env
	}
	return "prod"
}

// publicTriggerCounter is the slice of the trigger repository the startup warning needs.
type publicTriggerCounter interface {
	CountPublic(ctx context.Context) (int, error)
	GetPublicBySlug(ctx context.Context, slug string) (*domain.Trigger, error)
}

// warnPublicTriggersDisabled logs a warning when public triggers are off while
// the database still holds triggers with visibility=public (a community instance
// upgraded from a version where they were always on). They read as private until
// the switch is turned back on. The Global Clicker seeded by migration 019 is not
// counted: the admin never made it. A read error is logged and never stops startup.
func warnPublicTriggersDisabled(ctx context.Context, log *slog.Logger, enabled bool, repo publicTriggerCounter) {
	if enabled {
		return
	}
	count, err := repo.CountPublic(ctx)
	if err != nil {
		log.Warn("could not count public triggers to check the public_triggers.enabled switch", "error", err)
		return
	}
	// System triggers come first on a slug.
	seeded, err := repo.GetPublicBySlug(ctx, "global-clicker")
	if err != nil {
		log.Warn("could not read the seeded trigger to check the public_triggers.enabled switch", "error", err)
		return
	}
	if seeded != nil && seeded.OwnerType == domain.OwnerTypeSystem {
		count--
	}
	if count > 0 {
		log.Warn("public triggers are disabled but triggers with visibility=public exist: they read as private and /public/* answers 404; set OSTRAKON_PUBLIC_TRIGGERS_ENABLED=true to serve them again",
			"count", count, "variable", "OSTRAKON_PUBLIC_TRIGGERS_ENABLED")
	}
}
