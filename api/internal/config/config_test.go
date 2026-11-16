package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/config"
)

// validConfig returns a minimal Config that passes all non-pepper validation.
func validConfig() *config.Config {
	return &config.Config{
		Server: config.ServerConfig{Port: 3000},
		Database: config.DatabaseConfig{
			Host:         "localhost",
			User:         "becounted",
			Database:     "becounted",
			MaxOpenConns: 10,
			MaxIdleConns: 5,
		},
		Auth: config.AuthConfig{
			JWTSecret: "test-secret-key-for-testing-purposes-only",
			OSPPepper: "test-osp-pepper-at-least-32-characters",
			OSPLength: 16,
		},
		Buffer: config.BufferConfig{Size: 100, BatchSize: 1, Workers: 1},
		Cookie: config.CookieConfig{Name: "bc_refresh", Secure: false, SameSite: "lax", Path: "/api/v1/auth"},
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
	t.Setenv("BECOUNTED_AUTH_OSP_PEPPER", "pepper-from-env-at-least-32-characters")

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
