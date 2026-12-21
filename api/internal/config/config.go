package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Edition values. One binary serves both: only the config tells them apart.
const (
	// EditionCommunity is the self-hosted edition: no plan limits, no quotas.
	EditionCommunity = "community"
	// EditionSaaS is the hosted edition: plan limits and quotas apply.
	EditionSaaS = "saas"
)

type Config struct {
	// Edition is "community" (default) or "saas". It only sets the default of
	// plans.enabled and public_triggers.enabled, and what GET /system/info reports.
	Edition        string               `koanf:"edition"`
	Plans          PlansConfig          `koanf:"plans"`
	Signup         SignupConfig         `koanf:"signup"`
	PublicTriggers PublicTriggersConfig `koanf:"public_triggers"`
	Server         ServerConfig         `koanf:"server"`
	Database       DatabaseConfig       `koanf:"database"`
	Redis          RedisConfig          `koanf:"redis"`
	Auth           AuthConfig           `koanf:"auth"`
	Buffer         BufferConfig         `koanf:"buffer"`
	GeoIP          GeoIPConfig          `koanf:"geoip"`
	SSE            SSEConfig            `koanf:"sse"`
	CORS           CORSConfig           `koanf:"cors"`
	Cookie         CookieConfig         `koanf:"cookie"`
	Log            LogConfig            `koanf:"log"`
	Metrics        MetricsConfig        `koanf:"metrics"`
	Retention      RetentionConfig      `koanf:"retention"`
	Stats          StatsConfig          `koanf:"stats"`
}

type PlansConfig struct {
	// Enabled switches the plan limits and quotas on. Unset (nil) follows the
	// edition: off for community, on for saas. An explicit value always wins.
	// It is a pointer so unset and an explicit false stay distinguishable.
	Enabled *bool `koanf:"enabled"`
}

// PlansEnabled reports whether plan limits and quotas apply: plans.enabled
// when set, otherwise true for the saas edition and false for community.
func (c *Config) PlansEnabled() bool {
	if c.Plans.Enabled != nil {
		return *c.Plans.Enabled
	}
	return c.Edition == EditionSaaS
}

type PublicTriggersConfig struct {
	// Enabled lets triggers be public and serves the /public/* routes. Unset
	// (nil) follows the edition: off for community, on for saas. An explicit
	// value always wins. It is a pointer so unset and an explicit false stay
	// distinguishable.
	Enabled *bool `koanf:"enabled"`
}

// PublicTriggersEnabled reports whether public triggers are served:
// public_triggers.enabled when set, otherwise true for the saas edition and
// false for community.
func (c *Config) PublicTriggersEnabled() bool {
	if c.PublicTriggers.Enabled != nil {
		return *c.PublicTriggers.Enabled
	}
	return c.Edition == EditionSaaS
}

type SignupConfig struct {
	// Enabled lets POST /auth/register create accounts (default true). Set it to
	// false once the first account (the admin) exists to close registrations.
	Enabled bool `koanf:"enabled"`
}

type ServerConfig struct {
	Host            string        `koanf:"host"`
	Port            int           `koanf:"port"`
	ReadTimeout     time.Duration `koanf:"read_timeout"`
	WriteTimeout    time.Duration `koanf:"write_timeout"`
	ShutdownTimeout time.Duration `koanf:"shutdown_timeout"`
	SwaggerHost     string        `koanf:"swagger_host"`
	MetricsSecret   string        `koanf:"metrics_secret"`  // Bearer token for /metrics endpoint. Empty = no auth (warning logged).
	TrustedProxies  []string      `koanf:"trusted_proxies"` // CIDR ranges or IPs trusted for X-Forwarded-For. Env: OSTRAKON_SERVER_TRUSTED_PROXIES (comma-separated)
	ProxyHeader     string        `koanf:"proxy_header"`    // Header carrying the client IP, honoured only from trusted proxies. Empty = disabled. Env: OSTRAKON_SERVER_PROXY_HEADER
}

// defaultApplicationName identifies the API connections in pg_stat_activity.
const defaultApplicationName = "ostrakon-api"

type DatabaseConfig struct {
	Host            string        `koanf:"host"`
	Port            int           `koanf:"port"`
	User            string        `koanf:"user"`
	Password        string        `koanf:"password"`
	Database        string        `koanf:"database"`
	SSLMode         string        `koanf:"ssl_mode"`
	MaxOpenConns    int           `koanf:"max_open_conns"`
	MaxIdleConns    int           `koanf:"max_idle_conns"`
	ConnMaxLifetime time.Duration `koanf:"conn_max_lifetime"`
	// AutoMigrate applies the pending migrations when `serve` starts. It is a
	// no-op when the schema is up to date, safe with several instances (the
	// migrator takes a Postgres advisory lock) and refuses a dirty schema.
	AutoMigrate bool `koanf:"auto_migrate"`
	// ApplicationName is sent to Postgres as application_name. Empty = PGAPPNAME, then "ostrakon-api".
	ApplicationName string `koanf:"application_name"`
}

func (d DatabaseConfig) DSN() string {
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		d.User, d.Password, d.Host, d.Port, d.Database, d.SSLMode,
	)
	if strings.Contains(dsn, "application_name=") {
		return dsn
	}
	name := d.ApplicationName
	if name == "" {
		name = os.Getenv("PGAPPNAME")
	}
	if name == "" {
		name = defaultApplicationName
	}
	return dsn + "&application_name=" + url.QueryEscape(name)
}

type RedisConfig struct {
	Host     string `koanf:"host"`
	Port     int    `koanf:"port"`
	Password string `koanf:"password"`
	DB       int    `koanf:"db"`
}

func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

type AuthConfig struct {
	JWTSecret     string        `koanf:"jwt_secret"`
	JWTExpiry     time.Duration `koanf:"jwt_expiry"`
	RefreshExpiry time.Duration `koanf:"refresh_expiry"`
	// RefreshReuseGrace is how long after rotation a replay of the old refresh
	// token is treated as a concurrent refresh (new access token, no new
	// refresh token) instead of theft. 0 disables the grace.
	RefreshReuseGrace time.Duration `koanf:"refresh_reuse_grace"`
	ArgonMemory       uint32        `koanf:"argon_memory"`
	ArgonIterations   uint32        `koanf:"argon_iterations"`
	ArgonParallelism  uint8         `koanf:"argon_parallelism"`
	ArgonSaltLength   uint32        `koanf:"argon_salt_length"`
	ArgonKeyLength    uint32        `koanf:"argon_key_length"`
	OIDC              OIDCConfig    `koanf:"oidc"`
}

type BufferConfig struct {
	Size          int           `koanf:"size"`
	BatchSize     int           `koanf:"batch_size"`
	FlushInterval time.Duration `koanf:"flush_interval"`
	Workers       int           `koanf:"workers"`
}

type GeoIPConfig struct {
	Enabled  bool   `koanf:"enabled"`
	Database string `koanf:"database"`
}

type SSEConfig struct {
	Enabled           bool          `koanf:"enabled"`
	MaxClients        int           `koanf:"max_clients"`
	MaxClientsPerUser int           `koanf:"max_clients_per_user"`
	HeartbeatInterval time.Duration `koanf:"heartbeat_interval"`
	ClientBufferSize  int           `koanf:"client_buffer_size"`
	BatchSize         int           `koanf:"batch_size"`
	BatchDelay        time.Duration `koanf:"batch_delay"`
	// EventStreamMaxRate caps, per connection, the events per second of an
	// opt-in per-event stream (?mode=events). Above it events are dropped and
	// counted, and a connection that stays over the cap is closed.
	EventStreamMaxRate int `koanf:"event_stream_max_rate"`
}

type MetricsConfig struct {
	// CollectInterval is how often the business gauges (accounts, triggers,
	// sessions, events_hourly lag...) are refreshed. Scrapes never query the
	// database: they serve the last collected values.
	CollectInterval time.Duration `koanf:"collect_interval"`
}

type StatsConfig struct {
	// Timeout bounds the query of one single-trigger or group stats call
	// (GET /triggers/:id/stats, GET /groups/:id/stats, the public trigger stats).
	// Past it the call answers 503 stats_timeout and its pool connection is freed.
	// Env: OSTRAKON_STATS_TIMEOUT
	Timeout time.Duration `koanf:"timeout"`
}

type RetentionConfig struct {
	// CleanupInterval is how often the retention worker purges expired data
	// (events, tokens, sessions, invitations). Concurrent replicas are safe:
	// the deletes are idempotent.
	CleanupInterval time.Duration `koanf:"cleanup_interval"`
}

type CORSConfig struct {
	Origins string `koanf:"origins"`
}

type CookieConfig struct {
	Name     string `koanf:"name"`      // Cookie name. Default: "os_refresh". Prod with HTTPS: "__Host-os_refresh"
	Domain   string `koanf:"domain"`    // Cookie domain. Empty = same-origin only
	Secure   bool   `koanf:"secure"`    // true in prod (HTTPS), false in dev (HTTP)
	SameSite string `koanf:"same_site"` // "lax" (default), "strict", or "none"
	Path     string `koanf:"path"`      // Cookie path. Default: "/api/v1/auth"
}

type LogConfig struct {
	Level string `koanf:"level"` // debug, info, warn, error
}

func defaultConfig() *Config {
	return &Config{
		Edition: EditionCommunity,
		Signup:  SignupConfig{Enabled: true},
		Server: ServerConfig{
			Host:            "0.0.0.0",
			Port:            3000,
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    10 * time.Second,
			ShutdownTimeout: 30 * time.Second,
			SwaggerHost:     "localhost:3000",
			TrustedProxies:  []string{"127.0.0.1", "::1"},
			ProxyHeader:     "X-Forwarded-For",
		},
		Database: DatabaseConfig{
			Host:            "localhost",
			Port:            5432,
			User:            "ostrakon",
			Password:        "",
			Database:        "ostrakon",
			SSLMode:         "disable", // SECURITY: Override to "require" in production via env
			MaxOpenConns:    10,        // Stay well under Postgres max_connections; raise explicitly
			MaxIdleConns:    10,
			ConnMaxLifetime: 5 * time.Minute,
			AutoMigrate:     true,
		},
		Redis: RedisConfig{
			Host:     "localhost",
			Port:     6379,
			Password: "",
			DB:       0,
		},
		Auth: AuthConfig{
			JWTSecret:         "",
			JWTExpiry:         15 * time.Minute,
			RefreshExpiry:     7 * 24 * time.Hour,
			RefreshReuseGrace: 10 * time.Second,
			ArgonMemory:       64 * 1024,
			ArgonIterations:   3,
			ArgonParallelism:  2,
			ArgonSaltLength:   16,
			ArgonKeyLength:    32,
		},
		Buffer: BufferConfig{
			Size:          10000,
			BatchSize:     500,
			FlushInterval: 1 * time.Second,
			Workers:       4,
		},
		GeoIP: GeoIPConfig{
			Enabled:  false,
			Database: "",
		},
		SSE: SSEConfig{
			Enabled:           true,
			MaxClients:        50000,
			MaxClientsPerUser: 10,
			HeartbeatInterval: 30 * time.Second,
			ClientBufferSize:  1000,
			BatchSize:         100,
			BatchDelay:        10 * time.Millisecond,

			EventStreamMaxRate: 100,
		},
		CORS: CORSConfig{
			Origins: "http://localhost:3000,http://127.0.0.1:3000",
		},
		Cookie: CookieConfig{
			Name:     "os_refresh",
			Secure:   true,
			SameSite: "lax",
			Path:     "/api/v1/auth",
		},
		Log: LogConfig{
			Level: "info",
		},
		Metrics: MetricsConfig{
			CollectInterval: 5 * time.Minute,
		},
		Retention: RetentionConfig{
			CleanupInterval: time.Hour,
		},
		Stats: StatsConfig{
			Timeout: 10 * time.Second,
		},
	}
}

func Load(configPaths ...string) (*Config, error) {
	cfg, err := loadUnvalidated(configPaths...)
	if err != nil {
		return nil, err
	}

	// 5. Validate
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return cfg, nil
}

// loadUnvalidated is Load without the validation step.
func loadUnvalidated(configPaths ...string) (*Config, error) {
	k := koanf.New(".")

	// 1. Load defaults
	cfg := defaultConfig()

	// 2. Load from YAML file(s)
	paths := configPaths
	if len(paths) == 0 {
		paths = []string{"config.yaml", "config.yml"}
	}

	for _, path := range paths {
		if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
			// File is optional, continue if not found
			continue
		}
	}

	// 3. Environment: each key is read from OSTRAKON_<PATH>,
	// where the env name comes from the real koanf path (see Keys), not from a
	// "_" to "." replace. Values stay strings, koanf decodes them like yaml scalars.
	warnEnv()
	for path, v := range envOverrides() {
		if err := k.Set(path, v); err != nil {
			return nil, fmt.Errorf("failed to load env vars: %w", err)
		}
	}

	// 4. Unmarshal into config struct
	if err := k.Unmarshal("", cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return cfg, nil
}

// placeholderSecrets are well-known stand-in values refused as the JWT secret.
// Compared case-insensitively on the trimmed value; any unexpanded ${...}
// reference is refused too (config.yaml is not shell-expanded).
var placeholderSecrets = map[string]struct{}{
	"change-me":   {},
	"changeme":    {},
	"change_me":   {},
	"secret":      {},
	"jwt_secret":  {},
	"jwt-secret":  {},
	"your-secret": {},
	"your_secret": {},
	"password":    {},
	"placeholder": {},
	"please-change-this-to-a-secure-secret-key-of-at-least-32-characters": {},
	"your-super-secret-jwt-key-at-least-32-characters":                    {},
	"your-super-secret-jwt-key-at-least-32-chars":                         {},
	"your-secret-key-at-least-32-chars":                                   {},
	"dev-secret-key-at-least-32-characters-long":                          {},
}

func isPlaceholderSecret(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if _, ok := placeholderSecrets[v]; ok {
		return true
	}
	return strings.Contains(v, "${")
}

func (c *Config) Validate() error {
	var errs []error

	// Edition validation. The offending value is not echoed.
	if c.Edition != EditionCommunity && c.Edition != EditionSaaS {
		errs = append(errs, fmt.Errorf("edition must be one of: %s, %s", EditionCommunity, EditionSaaS))
	}

	// Server validation
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		errs = append(errs, errors.New("server.port must be between 1 and 65535"))
	}

	// Database validation
	if c.Database.Host == "" {
		errs = append(errs, errors.New("database.host is required"))
	}
	if c.Database.User == "" {
		errs = append(errs, errors.New("database.user is required"))
	}
	if c.Database.Database == "" {
		errs = append(errs, errors.New("database.database is required"))
	}

	// Auth validation
	// The secret value is never part of these messages.
	switch {
	case c.Auth.JWTSecret == "":
		errs = append(errs, errors.New("auth.jwt_secret is required (set OSTRAKON_AUTH_JWT_SECRET or auth.jwt_secret)"))
	case isPlaceholderSecret(c.Auth.JWTSecret):
		errs = append(errs, errors.New("auth.jwt_secret is a placeholder, set a real secret"))
	case len(c.Auth.JWTSecret) < 32:
		errs = append(errs, errors.New("auth.jwt_secret must be at least 32 bytes"))
	}
	if c.Auth.RefreshReuseGrace < 0 {
		errs = append(errs, errors.New("auth.refresh_reuse_grace must not be negative (0 disables the grace)"))
	}

	// Buffer validation
	if c.Buffer.Size < 100 {
		errs = append(errs, errors.New("buffer.size must be at least 100"))
	}
	if c.Buffer.BatchSize < 1 {
		errs = append(errs, errors.New("buffer.batch_size must be at least 1"))
	}
	if c.Buffer.Workers < 1 {
		errs = append(errs, errors.New("buffer.workers must be at least 1"))
	}

	// Database pool validation
	if c.Database.MaxOpenConns < 1 {
		errs = append(errs, errors.New("database.max_open_conns must be at least 1"))
	}
	if c.Database.MaxIdleConns < 0 {
		errs = append(errs, errors.New("database.max_idle_conns cannot be negative"))
	}
	if c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		errs = append(errs, errors.New("database.max_idle_conns cannot exceed max_open_conns"))
	}

	// SSE validation (when enabled)
	if c.SSE.Enabled {
		if c.SSE.MaxClients < 1 {
			errs = append(errs, errors.New("sse.max_clients must be at least 1"))
		}
		if c.SSE.MaxClientsPerUser < 1 {
			errs = append(errs, errors.New("sse.max_clients_per_user must be at least 1"))
		}
		if c.SSE.ClientBufferSize < 1 {
			errs = append(errs, errors.New("sse.client_buffer_size must be at least 1"))
		}
		if c.SSE.BatchSize < 1 {
			errs = append(errs, errors.New("sse.batch_size must be at least 1"))
		}
		if c.SSE.EventStreamMaxRate < 1 {
			errs = append(errs, errors.New("sse.event_stream_max_rate must be at least 1"))
		}
		if c.SSE.HeartbeatInterval < time.Second {
			errs = append(errs, errors.New("sse.heartbeat_interval must be at least 1 second"))
		}
	}

	if c.Metrics.CollectInterval < 10*time.Second {
		errs = append(errs, errors.New("metrics.collect_interval must be at least 10 seconds"))
	}

	if c.Retention.CleanupInterval < time.Minute {
		errs = append(errs, errors.New("retention.cleanup_interval must be at least 1 minute"))
	}

	if c.Stats.Timeout < time.Second {
		errs = append(errs, errors.New("stats.timeout must be at least 1 second"))
	}

	// Cookie validation
	if c.Cookie.Name == "" {
		errs = append(errs, errors.New("cookie.name is required"))
	}
	if c.Cookie.Path == "" {
		errs = append(errs, errors.New("cookie.path is required"))
	}
	validSameSite := map[string]bool{"lax": true, "strict": true, "none": true}
	if !validSameSite[c.Cookie.SameSite] {
		errs = append(errs, errors.New("cookie.same_site must be one of: lax, strict, none"))
	}
	// SameSite=none requires Secure=true (enforced by all modern browsers)
	if c.Cookie.SameSite == "none" && !c.Cookie.Secure {
		errs = append(errs, errors.New("cookie.secure must be true when same_site is none"))
	}
	// __Host- prefix requires Secure=true, Path=/, and no Domain (RFC 6265bis)
	if strings.HasPrefix(c.Cookie.Name, "__Host-") {
		if !c.Cookie.Secure {
			errs = append(errs, errors.New("cookie.secure must be true when using __Host- prefix"))
		}
		if c.Cookie.Path != "/" {
			errs = append(errs, errors.New("cookie.path must be / when using __Host- prefix (RFC 6265bis)"))
		}
		if c.Cookie.Domain != "" {
			errs = append(errs, errors.New("cookie.domain must be empty when using __Host- prefix (RFC 6265bis)"))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}
