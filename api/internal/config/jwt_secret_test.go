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

// Obviously fake, 32+ bytes.
const (
	jwtFromYAML   = "fake-yaml-jwt-secret-0000000000000000"
	jwtFromEnv    = "fake-env-jwt-secret-11111111111111111"
	jwtFromLegacy = "fake-legacy-jwt-secret-222222222222222"
)

// loadJWT loads a config from a yaml body with exactly the given env set, and
// returns the result with the logs Load produced.
func loadJWT(t *testing.T, yamlSecret string, env map[string]string) (*config.Config, string, error) {
	t.Helper()
	for _, k := range []string{"OSTRAKON_AUTH_JWT_SECRET", "BECOUNTED_AUTH_JWT_SECRET"} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	t.Setenv("OSTRAKON_AUTH_OSP_PEPPER", "pepper-from-env-at-least-32-characters")

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	body := ""
	if yamlSecret != "" {
		body = "auth:\n  jwt_secret: \"" + yamlSecret + "\"\n"
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	cfg, err := config.Load(path)
	return cfg, buf.String(), err
}

func TestLoadJWTSecretFromOstrakonEnvAlone(t *testing.T) {
	cfg, logs, err := loadJWT(t, "", map[string]string{"OSTRAKON_AUTH_JWT_SECRET": jwtFromEnv})

	require.NoError(t, err)
	assert.Equal(t, jwtFromEnv, cfg.Auth.JWTSecret)
	assert.NotContains(t, logs, "deprecated")
	assert.NotContains(t, logs, jwtFromEnv)
}

func TestLoadJWTSecretFromLegacyEnvAlone(t *testing.T) {
	cfg, logs, err := loadJWT(t, "", map[string]string{"BECOUNTED_AUTH_JWT_SECRET": jwtFromLegacy})

	require.NoError(t, err)
	assert.Equal(t, jwtFromLegacy, cfg.Auth.JWTSecret)
	assert.Contains(t, logs, "var=BECOUNTED_AUTH_JWT_SECRET")
	assert.Contains(t, logs, "replacement=OSTRAKON_AUTH_JWT_SECRET")
	assert.NotContains(t, logs, jwtFromLegacy, "values must never be logged")
}

func TestLoadJWTSecretOstrakonWinsOverLegacy(t *testing.T) {
	cfg, logs, err := loadJWT(t, "", map[string]string{
		"OSTRAKON_AUTH_JWT_SECRET":  jwtFromEnv,
		"BECOUNTED_AUTH_JWT_SECRET": jwtFromLegacy,
	})

	require.NoError(t, err)
	assert.Equal(t, jwtFromEnv, cfg.Auth.JWTSecret)
	assert.Contains(t, logs, "takes precedence")
	assert.NotContains(t, logs, jwtFromEnv)
	assert.NotContains(t, logs, jwtFromLegacy)
}

func TestLoadJWTSecretFromYAMLOnly(t *testing.T) {
	cfg, _, err := loadJWT(t, jwtFromYAML, nil)

	require.NoError(t, err)
	assert.Equal(t, jwtFromYAML, cfg.Auth.JWTSecret)
}

func TestLoadJWTSecretEnvOverridesYAML(t *testing.T) {
	cfg, _, err := loadJWT(t, jwtFromYAML, map[string]string{"OSTRAKON_AUTH_JWT_SECRET": jwtFromEnv})

	require.NoError(t, err)
	assert.Equal(t, jwtFromEnv, cfg.Auth.JWTSecret)
}

func TestLoadMetricsSecretFromEnv(t *testing.T) {
	cfg, _, err := loadJWT(t, jwtFromYAML, map[string]string{"OSTRAKON_SERVER_METRICS_SECRET": "fake-metrics-secret"})

	require.NoError(t, err)
	assert.Equal(t, "fake-metrics-secret", cfg.Server.MetricsSecret)
}

func TestLoadRefusesUnusableJWTSecret(t *testing.T) {
	cases := map[string]string{
		"empty":                   "",
		"short":                   "fake-short-secret",
		"31 bytes":                "0123456789012345678901234567890",
		"unexpanded ostrakon ref": "${OSTRAKON_AUTH_JWT_SECRET}",
		"unexpanded legacy ref":   "${BECOUNTED_AUTH_JWT_SECRET}",
		"unexpanded generic ref":  "${JWT_SECRET}",
		"long unexpanded ref":     "${SOME_VERY_LONG_VARIABLE_NAME_THAT_PASSES_32}",
		"change-me":               "change-me",
		"changeme upper":          "ChangeMe",
		"secret":                  "secret",
		"shipped example value":   "your-super-secret-jwt-key-at-least-32-chars",
		"former dev stack value":  "dev-secret-key-at-least-32-characters-long",
		"former dev stack upper":  "DEV-Secret-Key-At-Least-32-Characters-Long ",
	}
	for name, secret := range cases {
		t.Run(name, func(t *testing.T) {
			_, logs, err := loadJWT(t, "", map[string]string{"OSTRAKON_AUTH_JWT_SECRET": secret})

			require.Error(t, err)
			assert.Contains(t, err.Error(), "auth.jwt_secret")
			if len(secret) > 6 { // shorter values are substrings of the field name itself
				assert.NotContains(t, err.Error(), secret, "secret must not be printed")
				assert.NotContains(t, logs, secret)
			}
		})
	}
}

func TestConfigValidateAcceptsExactly32ByteJWTSecret(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.JWTSecret = "01234567890123456789012345678901"

	require.NoError(t, cfg.Validate())
}

// The former dev stack secret is refused whichever way it arrives.
func TestLoadRefusesFormerDevStackJWTSecretFromEveryPath(t *testing.T) {
	const former = "dev-secret-key-at-least-32-characters-long"
	cases := map[string]struct {
		yaml string
		env  map[string]string
	}{
		"yaml":       {yaml: former},
		"env":        {env: map[string]string{"OSTRAKON_AUTH_JWT_SECRET": former}},
		"legacy env": {env: map[string]string{"BECOUNTED_AUTH_JWT_SECRET": former}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, logs, err := loadJWT(t, c.yaml, c.env)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "auth.jwt_secret")
			assert.NotContains(t, err.Error(), former)
			assert.NotContains(t, logs, former)
		})
	}
}
