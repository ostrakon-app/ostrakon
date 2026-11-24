package config_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

const envTestPepper = "pepper-from-env-at-least-32-characters"

// loadFromEnv loads a config with the given env set and returns it with the
// log output produced by Load.
func loadFromEnv(t *testing.T, env map[string]string) (*config.Config, string) {
	t.Helper()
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
