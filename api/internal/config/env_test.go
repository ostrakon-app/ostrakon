package config_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

const envTestPepper = "pepper-from-env-at-least-32-characters"

// loadFromEnv loads a config with the given env set and returns it with the
// log output produced by Load.
func loadFromEnv(t *testing.T, env map[string]string) (*config.Config, string) {
	t.Helper()
	// Validate needs the pepper; a test that sets it itself overrides this.
	t.Setenv("OSTRAKON_AUTH_OSP_PEPPER", envTestPepper)
	for k, v := range env {
		t.Setenv(k, v)
	}
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("auth:\n  jwt_secret: \"test-secret-key-for-testing-purposes-only\"\n"), 0o600))
	cfg, err := config.Load(path)
	require.NoError(t, err)
	return cfg, buf.String()
}

func TestLoadReadsLegacyBecountedEnvAsFallback(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"BECOUNTED_SERVER_PORT":            "4321",
		"BECOUNTED_AUTH_OSP_PEPPER":        envTestPepper,
		"BECOUNTED_COOKIE_SECURE":          "false",
		"BECOUNTED_SERVER_PROXY_HEADER":    "X-Real-IP",
		"BECOUNTED_SERVER_TRUSTED_PROXIES": "10.0.0.0/8,172.16.0.0/12",
	})

	assert.Equal(t, 4321, cfg.Server.Port)
	assert.Equal(t, envTestPepper, cfg.Auth.OSPPepper)
	assert.False(t, cfg.Cookie.Secure)
	assert.Equal(t, "X-Real-IP", cfg.Server.ProxyHeader)
	assert.Equal(t, []string{"10.0.0.0/8", "172.16.0.0/12"}, cfg.Server.TrustedProxies)

	assert.Contains(t, logs, "deprecated environment variable")
	assert.Contains(t, logs, "var=BECOUNTED_SERVER_PORT")
	assert.Contains(t, logs, "replacement=OSTRAKON_SERVER_PORT")
	assert.NotContains(t, logs, envTestPepper, "values must never be logged")
}

func TestLoadOstrakonEnvWinsOverBecounted(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"BECOUNTED_SERVER_PORT":         "4321",
		"OSTRAKON_SERVER_PORT":          "5432",
		"BECOUNTED_AUTH_OSP_PEPPER":     "legacy-pepper-at-least-32-characters-x",
		"OSTRAKON_AUTH_OSP_PEPPER":      envTestPepper,
		"BECOUNTED_SERVER_PROXY_HEADER": "X-Legacy",
		"OSTRAKON_SERVER_PROXY_HEADER":  "X-Real-IP",
	})

	assert.Equal(t, 5432, cfg.Server.Port)
	assert.Equal(t, envTestPepper, cfg.Auth.OSPPepper)
	assert.Equal(t, "X-Real-IP", cfg.Server.ProxyHeader)
	assert.Contains(t, logs, "takes precedence")
}

func TestLoadOstrakonEnvAloneDoesNotWarn(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"OSTRAKON_SERVER_PORT":     "5432",
		"OSTRAKON_AUTH_OSP_PEPPER": envTestPepper,
	})

	assert.Equal(t, 5432, cfg.Server.Port)
	assert.NotContains(t, logs, "deprecated")
}

func TestLookupEnv(t *testing.T) {
	t.Setenv("BECOUNTED_LOOKUP_A", "legacy")
	t.Setenv("BECOUNTED_LOOKUP_B", "legacy")
	t.Setenv("OSTRAKON_LOOKUP_B", "")

	v, ok := config.LookupEnv("LOOKUP_A")
	assert.True(t, ok)
	assert.Equal(t, "legacy", v)

	// A set-but-empty OSTRAKON_ variable still wins.
	v, ok = config.LookupEnv("LOOKUP_B")
	assert.True(t, ok)
	assert.Empty(t, v)

	_, ok = config.LookupEnv("LOOKUP_MISSING")
	assert.False(t, ok)
}

func TestLoadReadsUnderscoreKeysFromEnv(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"OSTRAKON_SERVER_READ_TIMEOUT":        "7s",
		"OSTRAKON_DATABASE_SSL_MODE":          "require",
		"OSTRAKON_DATABASE_MAX_OPEN_CONNS":    "20",
		"OSTRAKON_AUTH_JWT_EXPIRY":            "30m",
		"OSTRAKON_AUTH_ARGON_MEMORY":          "32768",
		"OSTRAKON_SSE_MAX_CLIENTS_PER_USER":   "3",
		"OSTRAKON_BUFFER_BATCH_SIZE":          "250",
		"OSTRAKON_COOKIE_SAME_SITE":           "strict",
		"OSTRAKON_METRICS_COLLECT_INTERVAL":   "1m",
		"OSTRAKON_RETENTION_CLEANUP_INTERVAL": "2h",
	})

	assert.Equal(t, 7*time.Second, cfg.Server.ReadTimeout)
	assert.Equal(t, "require", cfg.Database.SSLMode)
	assert.Equal(t, 20, cfg.Database.MaxOpenConns)
	assert.Equal(t, 30*time.Minute, cfg.Auth.JWTExpiry)
	assert.Equal(t, uint32(32768), cfg.Auth.ArgonMemory)
	assert.Equal(t, 3, cfg.SSE.MaxClientsPerUser)
	assert.Equal(t, 250, cfg.Buffer.BatchSize)
	assert.Equal(t, "strict", cfg.Cookie.SameSite)
	assert.Equal(t, time.Minute, cfg.Metrics.CollectInterval)
	assert.Equal(t, 2*time.Hour, cfg.Retention.CleanupInterval)
	assert.NotContains(t, logs, "unknown environment variable")
}

func TestLoadUnderscoreKeyOstrakonWinsOverBecounted(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"BECOUNTED_DATABASE_SSL_MODE":   "disable",
		"OSTRAKON_DATABASE_SSL_MODE":    "require",
		"BECOUNTED_SERVER_READ_TIMEOUT": "9s",
	})

	assert.Equal(t, "require", cfg.Database.SSLMode)
	assert.Equal(t, 9*time.Second, cfg.Server.ReadTimeout, "legacy still applies when OSTRAKON_ is not set")
	assert.Contains(t, logs, "var=BECOUNTED_DATABASE_SSL_MODE")
	assert.Contains(t, logs, "takes precedence")
	assert.Contains(t, logs, "var=BECOUNTED_SERVER_READ_TIMEOUT")
	assert.Contains(t, logs, "replacement=OSTRAKON_SERVER_READ_TIMEOUT")
}

func TestLoadEnvOverridesYAMLForUnderscoreKey(t *testing.T) {
	t.Setenv("OSTRAKON_DATABASE_SSL_MODE", "verify-full")
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "auth:\n  jwt_secret: \"test-secret-key-for-testing-purposes-only\"\n  osp_pepper: \"" + envTestPepper + "\"\ndatabase:\n  ssl_mode: disable\n  max_open_conns: 15\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	cfg, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, "verify-full", cfg.Database.SSLMode)
	assert.Equal(t, 15, cfg.Database.MaxOpenConns, "keys not in the env keep the yaml value")
}

func TestLoadServerTrustedProxiesFromEnv(t *testing.T) {
	cfg, _ := loadFromEnv(t, map[string]string{"OSTRAKON_SERVER_TRUSTED_PROXIES": "10.0.0.0/8,172.16.0.0/12"})
	assert.Equal(t, []string{"10.0.0.0/8", "172.16.0.0/12"}, cfg.Server.TrustedProxies)
}

func TestLoadEmptyEnvValueCountsAsUnset(t *testing.T) {
	cfg, _ := loadFromEnv(t, map[string]string{
		"OSTRAKON_SERVER_TRUSTED_PROXIES": "",
		"OSTRAKON_COOKIE_SECURE":          "",
		"OSTRAKON_SERVER_READ_TIMEOUT":    "",
		"OSTRAKON_SERVER_PROXY_HEADER":    "",
	})
	assert.Equal(t, []string{"127.0.0.1", "::1"}, cfg.Server.TrustedProxies)
	assert.True(t, cfg.Cookie.Secure)
	assert.Equal(t, 5*time.Second, cfg.Server.ReadTimeout)
	assert.Empty(t, cfg.Server.ProxyHeader, "an empty proxy header disables it")
}

func TestLoadWarnsOnUnknownEnvWithoutValue(t *testing.T) {
	_, logs := loadFromEnv(t, map[string]string{
		"OSTRAKON_SERVER_REDAD_TIMEOUT": "super-secret-typo-value",
		"BECOUNTED_NOPE":                "legacy-typo-value",
		"OSTRAKON_SERVER_PORT":          "5432",
		"OSTRAKON_ENV":                  "dev",
		"OSTRAKON_DOCS_DIR":             "/docs",
		"BECOUNTED_DOCS_DIR":            "/docs",
	})

	assert.Contains(t, logs, "unknown environment variable")
	assert.Contains(t, logs, "var=OSTRAKON_SERVER_REDAD_TIMEOUT")
	assert.Contains(t, logs, "var=BECOUNTED_NOPE")
	assert.NotContains(t, logs, "super-secret-typo-value")
	assert.NotContains(t, logs, "legacy-typo-value")
	assert.NotContains(t, logs, "var=OSTRAKON_SERVER_PORT")
	assert.NotContains(t, logs, "var=OSTRAKON_ENV")
	assert.NotContains(t, logs, "var=OSTRAKON_DOCS_DIR")
	assert.NotContains(t, logs, "var=BECOUNTED_DOCS_DIR")
	assert.NotContains(t, logs, "replacement=OSTRAKON_NOPE", "an unknown legacy name gets no rename advice")
}
