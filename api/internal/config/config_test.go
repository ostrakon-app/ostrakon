package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

// validConfig returns a minimal Config that passes all non-pepper validation.
func validConfig() *config.Config {
	return &config.Config{
		Edition: config.EditionCommunity,
		Server:  config.ServerConfig{Port: 3000},
		Database: config.DatabaseConfig{
			Host:         "localhost",
			User:         "ostrakon",
			Database:     "ostrakon",
			MaxOpenConns: 10,
			MaxIdleConns: 5,
		},
		Auth: config.AuthConfig{
			JWTSecret: "test-secret-key-for-testing-purposes-only",
			OSPPepper: "test-osp-pepper-at-least-32-characters",
			OSPLength: 16,
		},
		Buffer:    config.BufferConfig{Size: 100, BatchSize: 1, Workers: 1},
		Cookie:    config.CookieConfig{Name: "os_refresh", Secure: false, SameSite: "lax", Path: "/api/v1/auth"},
		Metrics:   config.MetricsConfig{CollectInterval: 5 * time.Minute},
		Retention: config.RetentionConfig{CleanupInterval: time.Hour},
		Stats:     config.StatsConfig{Timeout: 10 * time.Second},
	}
}

func TestConfigValidateRequiresOSPPepper(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.OSPPepper = ""

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.osp_pepper is required")
}

func TestConfigValidateRequiresOSPPepperLength(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.OSPPepper = "short"

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.osp_pepper must be at least 32 characters")
}

func TestLoadReadsOSPPepperFromEnv(t *testing.T) {
	t.Setenv("OSTRAKON_AUTH_OSP_PEPPER", "pepper-from-env-at-least-32-characters")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	err := os.WriteFile(path, []byte("auth:\n  jwt_secret: \"test-secret-key-for-testing-purposes-only\"\n"), 0o600)
	require.NoError(t, err)

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.Equal(t, "pepper-from-env-at-least-32-characters", cfg.Auth.OSPPepper)
}

func TestConfigValidateRejectsNegativeRefreshReuseGrace(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.RefreshReuseGrace = -time.Second

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.refresh_reuse_grace must not be negative")
}

func TestConfigValidateRejectsTooShortMetricsInterval(t *testing.T) {
	cfg := validConfig()
	cfg.Metrics.CollectInterval = time.Second

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "metrics.collect_interval must be at least 10 seconds")
}

func TestConfigMetricsCollectIntervalDefaultsToFiveMinutes(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.Equal(t, 5*time.Minute, cfg.Metrics.CollectInterval)
}

func TestConfigValidateRejectsTooShortRetentionInterval(t *testing.T) {
	cfg := validConfig()
	cfg.Retention.CleanupInterval = time.Second

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "retention.cleanup_interval must be at least 1 minute")
}

func TestConfigRetentionCleanupIntervalDefaultsToOneHour(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.Equal(t, time.Hour, cfg.Retention.CleanupInterval)
}

func TestConfigValidateRejectsTooShortStatsTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.Stats.Timeout = time.Millisecond

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "stats.timeout must be at least 1 second")
}

func TestConfigStatsTimeoutDefaultsToTenSeconds(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.Equal(t, 10*time.Second, cfg.Stats.Timeout)
}

func loadWithProxyEnv(t *testing.T, set bool, value string) *config.Config {
	t.Helper()
	t.Setenv("OSTRAKON_AUTH_OSP_PEPPER", "pepper-from-env-at-least-32-characters")
	if set {
		t.Setenv("OSTRAKON_SERVER_PROXY_HEADER", value)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("auth:\n  jwt_secret: \"test-secret-key-for-testing-purposes-only\"\n"), 0o600))
	cfg, err := config.Load(path)
	require.NoError(t, err)
	return cfg
}

func TestLoadProxyHeader(t *testing.T) {
	assert.Equal(t, "X-Forwarded-For", loadWithProxyEnv(t, false, "").Server.ProxyHeader)
	assert.Equal(t, "X-Real-IP", loadWithProxyEnv(t, true, "X-Real-IP").Server.ProxyHeader)
	// Set-but-empty disables header parsing.
	assert.Empty(t, loadWithProxyEnv(t, true, "").Server.ProxyHeader)
}

func TestConfigCookieSecureDefaultsToTrue(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.True(t, cfg.Cookie.Secure)
}

func TestLoadCookieSecureEnvOverride(t *testing.T) {
	t.Setenv("OSTRAKON_COOKIE_SECURE", "false")

	assert.False(t, loadWithProxyEnv(t, false, "").Cookie.Secure)
}

func TestConfigSSEEventStreamMaxRateDefaultsTo100(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.Equal(t, 100, cfg.SSE.EventStreamMaxRate)
}

func TestConfigValidateRejectsNonPositiveEventStreamMaxRate(t *testing.T) {
	cfg := validConfig()
	cfg.SSE = config.SSEConfig{
		Enabled: true, MaxClients: 1, MaxClientsPerUser: 1, ClientBufferSize: 1,
		BatchSize: 1, HeartbeatInterval: time.Second, EventStreamMaxRate: 0,
	}

	err := cfg.Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "sse.event_stream_max_rate must be at least 1")
}

func TestLoadReadsEventStreamMaxRateFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := "auth:\n  jwt_secret: \"test-secret-key-for-testing-purposes-only\"\n  osp_pepper: \"test-osp-pepper-at-least-32-characters\"\nsse:\n  event_stream_max_rate: 25\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.Equal(t, 25, cfg.SSE.EventStreamMaxRate)
}

func TestDSNDefaultsApplicationName(t *testing.T) {
	t.Setenv("PGAPPNAME", "")
	d := config.DatabaseConfig{Host: "h", Port: 5432, User: "u", Database: "d", SSLMode: "disable"}
	assert.Contains(t, d.DSN(), "application_name=ostrakon-api")
}

func TestDSNApplicationNameFromConfig(t *testing.T) {
	t.Setenv("PGAPPNAME", "fromenv")
	d := config.DatabaseConfig{Host: "h", Port: 5432, User: "u", Database: "d", SSLMode: "disable", ApplicationName: "custom"}
	assert.Contains(t, d.DSN(), "application_name=custom")
	assert.NotContains(t, d.DSN(), "fromenv")
}

func TestDSNApplicationNameFromPGAPPNAME(t *testing.T) {
	t.Setenv("PGAPPNAME", "fromenv")
	d := config.DatabaseConfig{Host: "h", Port: 5432, User: "u", Database: "d", SSLMode: "disable"}
	assert.Contains(t, d.DSN(), "application_name=fromenv")
	assert.NotContains(t, d.DSN(), "ostrakon-api")
}

func TestDSNApplicationNameNotDuplicated(t *testing.T) {
	t.Setenv("PGAPPNAME", "")
	d := config.DatabaseConfig{Host: "h", Port: 5432, User: "u", Database: "d?application_name=mine", SSLMode: "disable"}
	assert.Equal(t, 1, strings.Count(d.DSN(), "application_name="))
	assert.Contains(t, d.DSN(), "application_name=mine")
}

func TestConfigDefaultPoolMaxIsTen(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")
	assert.Equal(t, 10, cfg.Database.MaxOpenConns)
	assert.LessOrEqual(t, cfg.Database.MaxIdleConns, cfg.Database.MaxOpenConns)
}

func TestConfigCookieNameDefaultsToOsRefresh(t *testing.T) {
	cfg := loadWithProxyEnv(t, false, "")

	assert.Equal(t, "os_refresh", cfg.Cookie.Name)
}
