package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

const (
	validJWT    = "fake-test-jwt-secret-0000000000000000"
	validPepper = "fake-test-pepper-0000000000000000000"
)

// runCheck runs `config check` in an empty directory (no config.yaml) with
// exactly the given environment, and returns the error with the command output.
func runCheck(t *testing.T, env map[string]string) (string, error) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, k := range []string{
		"OSTRAKON_AUTH_JWT_SECRET", "OSTRAKON_AUTH_OSP_PEPPER", "OSTRAKON_DATABASE_HOST",
		"OSTRAKON_SERVER_PORT", "OSTRAKON_EDITION",
	} {
		t.Setenv(k, "")
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs([]string{"config", "check"})
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})
	err := rootCmd.Execute()
	return out.String(), err
}

func TestConfigCheck(t *testing.T) {
	t.Run("valid config with an unreachable database passes", func(t *testing.T) {
		// 192.0.2.1 is TEST-NET-1: nothing answers. A connection attempt would
		// fail the check or hang it.
		out, err := runCheck(t, map[string]string{
			"OSTRAKON_AUTH_JWT_SECRET": validJWT,
			"OSTRAKON_AUTH_OSP_PEPPER": validPepper,
			"OSTRAKON_DATABASE_HOST":   "192.0.2.1",
		})
		require.NoError(t, err)
		assert.Contains(t, out, "Configuration is valid")
	})

	t.Run("placeholder JWT secret fails with the reason, not the value", func(t *testing.T) {
		out, err := runCheck(t, map[string]string{
			"OSTRAKON_AUTH_JWT_SECRET": "change-me",
			"OSTRAKON_AUTH_OSP_PEPPER": validPepper,
		})
		require.Error(t, err)
		assert.Contains(t, out, "auth.jwt_secret is a placeholder")
		assert.NotContains(t, out, "change-me")
		assert.NotContains(t, out, "Usage:")
	})

	t.Run("invalid variable fails", func(t *testing.T) {
		out, err := runCheck(t, map[string]string{
			"OSTRAKON_AUTH_JWT_SECRET": validJWT,
			"OSTRAKON_AUTH_OSP_PEPPER": validPepper,
			"OSTRAKON_SERVER_PORT":     "70000",
		})
		require.Error(t, err)
		assert.Contains(t, out, "server.port must be between 1 and 65535")
	})
}

func TestRedactDBError(t *testing.T) {
	cfg := config.DatabaseConfig{
		Host: "db", Port: 5432, User: "u", Password: "s3cr3t-pw", Database: "d", SSLMode: "disable",
	}
	err := errors.New("failed to connect to " + cfg.DSN() + ": password s3cr3t-pw rejected")
	got := redactDBError(err, cfg)
	assert.NotContains(t, got, "s3cr3t-pw")
	assert.NotContains(t, got, "postgres://")
	assert.Contains(t, got, "rejected")
}
