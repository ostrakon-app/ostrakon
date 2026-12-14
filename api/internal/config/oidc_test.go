package config_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

// oidcConfig builds a Config with the given provider ids and redirect base URL.
func oidcConfig(base string, ids ...string) *config.Config {
	cfg := validConfig()
	cfg.Auth.OIDC = config.OIDCConfig{Providers: ids, RedirectBaseURL: base}
	return cfg
}

// envMap is a getenv over the OSTRAKON_-less names LoadOIDCProviders asks for.
func envMap(m map[string]string) func(string) string {
	return func(name string) string { return m[name] }
}

func keycloakEnv() map[string]string {
	return map[string]string{
		"AUTH_OIDC_KEYCLOAK_ISSUER":        "https://sso.example.com/realms/ostrakon",
		"AUTH_OIDC_KEYCLOAK_CLIENT_ID":     "ostrakon",
		"AUTH_OIDC_KEYCLOAK_CLIENT_SECRET": "s3cr3t-value",
	}
}

func TestLoadOIDCProviders(t *testing.T) {
	t.Run("no provider enabled", func(t *testing.T) {
		providers, err := config.LoadOIDCProviders(validConfig(), false, envMap(nil))
		require.NoError(t, err)
		assert.Empty(t, providers)
	})

	t.Run("reads one provider with defaults", func(t *testing.T) {
		cfg := oidcConfig("https://ostrakon.example.com", "keycloak")
		providers, err := config.LoadOIDCProviders(cfg, false, envMap(keycloakEnv()))
		require.NoError(t, err)
		require.Len(t, providers, 1)
		p := providers[0]
		assert.Equal(t, "keycloak", p.ID)
		assert.Equal(t, "keycloak", p.Name, "name defaults to the id")
		assert.Equal(t, "https://sso.example.com/realms/ostrakon", p.Issuer)
		assert.Equal(t, "ostrakon", p.ClientID)
		assert.Equal(t, "s3cr3t-value", p.ClientSecret)
		assert.False(t, p.AllowSignup)
	})

	t.Run("keeps config order and optional values", func(t *testing.T) {
		env := keycloakEnv()
		env["AUTH_OIDC_KEYCLOAK_NAME"] = "Company SSO"
		env["AUTH_OIDC_KEYCLOAK_ALLOW_SIGNUP"] = "true"
		env["AUTH_OIDC_AUTHELIA_ISSUER"] = "https://auth.example.com"
		env["AUTH_OIDC_AUTHELIA_CLIENT_ID"] = "id"
		env["AUTH_OIDC_AUTHELIA_CLIENT_SECRET"] = "secret"
		cfg := oidcConfig("https://ostrakon.example.com", "authelia", "keycloak")

		providers, err := config.LoadOIDCProviders(cfg, false, envMap(env))
		require.NoError(t, err)
		require.Len(t, providers, 2)
		assert.Equal(t, "authelia", providers[0].ID)
		assert.Equal(t, "Company SSO", providers[1].Name)
		assert.True(t, providers[1].AllowSignup)
	})

	t.Run("allow signup values", func(t *testing.T) {
		for value, want := range map[string]bool{"true": true, "1": true, "false": false, "0": false, "": false} {
			env := keycloakEnv()
			env["AUTH_OIDC_KEYCLOAK_ALLOW_SIGNUP"] = value
			providers, err := config.LoadOIDCProviders(oidcConfig("https://o.example.com", "keycloak"), false, envMap(env))
			require.NoError(t, err, value)
			assert.Equal(t, want, providers[0].AllowSignup, value)
		}
		env := keycloakEnv()
		env["AUTH_OIDC_KEYCLOAK_ALLOW_SIGNUP"] = "yes"
		_, err := config.LoadOIDCProviders(oidcConfig("https://o.example.com", "keycloak"), false, envMap(env))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ALLOW_SIGNUP")
	})

	t.Run("rejections", func(t *testing.T) {
		without := func(key string) map[string]string {
			env := keycloakEnv()
			delete(env, key)
			return env
		}
		tests := []struct {
			name    string
			cfg     *config.Config
			env     map[string]string
			dev     bool
			wantErr string
		}{
			{"id with uppercase", oidcConfig("https://o.example.com", "Keycloak"), keycloakEnv(), false, "provider id"},
			{"id with dash", oidcConfig("https://o.example.com", "key-cloak"), keycloakEnv(), false, "provider id"},
			{"id with underscore", oidcConfig("https://o.example.com", "key_cloak"), keycloakEnv(), false, "provider id"},
			{"empty id", oidcConfig("https://o.example.com", "keycloak", ""), keycloakEnv(), false, "provider id"},
			{"id too long", oidcConfig("https://o.example.com", "abcdefghijklmnopqrstuvwxyz0123456"), keycloakEnv(), false, "provider id"},
			{"duplicate id", oidcConfig("https://o.example.com", "keycloak", "keycloak"), keycloakEnv(), false, "duplicate"},
			{"missing redirect base url", oidcConfig("", "keycloak"), keycloakEnv(), false, "redirect_base_url is required"},
			{"http redirect base url", oidcConfig("http://o.example.com", "keycloak"), keycloakEnv(), false, "redirect_base_url must use https"},
			{"redirect base url with path", oidcConfig("https://o.example.com/app", "keycloak"), keycloakEnv(), false, "redirect_base_url must not have a path"},
			{"redirect base url with query", oidcConfig("https://o.example.com?x=1", "keycloak"), keycloakEnv(), false, "redirect_base_url must not have a path"},
			{"redirect base url with empty fragment", oidcConfig("https://o.example.com#", "keycloak"), keycloakEnv(), false, "redirect_base_url must not have a path"},
			{"redirect base url with empty query", oidcConfig("https://o.example.com?", "keycloak"), keycloakEnv(), false, "redirect_base_url must not have a path"},
			{"redirect base url with trailing slash", oidcConfig("https://o.example.com/", "keycloak"), keycloakEnv(), false, "redirect_base_url must not have a path"},
			{"redirect base url without host", oidcConfig("https://", "keycloak"), keycloakEnv(), false, "redirect_base_url"},
			{"missing issuer", oidcConfig("https://o.example.com", "keycloak"), without("AUTH_OIDC_KEYCLOAK_ISSUER"), false, "AUTH_OIDC_KEYCLOAK_ISSUER is required"},
			{"http issuer", oidcConfig("https://o.example.com", "keycloak"), func() map[string]string {
				env := keycloakEnv()
				env["AUTH_OIDC_KEYCLOAK_ISSUER"] = "http://sso.example.com"
				return env
			}(), false, "ISSUER must use https"},
			{"missing client id", oidcConfig("https://o.example.com", "keycloak"), without("AUTH_OIDC_KEYCLOAK_CLIENT_ID"), false, "AUTH_OIDC_KEYCLOAK_CLIENT_ID is required"},
			{"missing client secret", oidcConfig("https://o.example.com", "keycloak"), without("AUTH_OIDC_KEYCLOAK_CLIENT_SECRET"), false, "AUTH_OIDC_KEYCLOAK_CLIENT_SECRET is required"},
			{"strict cookie", func() *config.Config {
				cfg := oidcConfig("https://o.example.com", "keycloak")
				cfg.Cookie.SameSite = "strict"
				return cfg
			}(), keycloakEnv(), false, "same_site"},
			{"strict cookie mixed case", func() *config.Config {
				cfg := oidcConfig("https://o.example.com", "keycloak")
				cfg.Cookie.SameSite = "Strict"
				return cfg
			}(), keycloakEnv(), false, "same_site"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := config.LoadOIDCProviders(tt.cfg, tt.dev, envMap(tt.env))
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.NotContains(t, err.Error(), "s3cr3t-value")
			})
		}
	})

	t.Run("dev mode allows http", func(t *testing.T) {
		env := keycloakEnv()
		env["AUTH_OIDC_KEYCLOAK_ISSUER"] = "http://localhost:8180/realms/ostrakon"
		providers, err := config.LoadOIDCProviders(oidcConfig("http://localhost:3000", "keycloak"), true, envMap(env))
		require.NoError(t, err)
		require.Len(t, providers, 1)
	})

	t.Run("strict cookie is fine without providers", func(t *testing.T) {
		cfg := validConfig()
		cfg.Cookie.SameSite = "strict"
		_, err := config.LoadOIDCProviders(cfg, false, envMap(nil))
		require.NoError(t, err)
	})

	t.Run("reports every problem", func(t *testing.T) {
		cfg := oidcConfig("", "keycloak", "Bad")
		_, err := config.LoadOIDCProviders(cfg, false, envMap(nil))
		require.Error(t, err)
		for _, want := range []string{"redirect_base_url is required", "provider id", "AUTH_OIDC_KEYCLOAK_ISSUER", "AUTH_OIDC_KEYCLOAK_CLIENT_SECRET"} {
			assert.Contains(t, err.Error(), want)
		}
	})
}

func TestOIDCProviderRedactsSecret(t *testing.T) {
	p := config.OIDCProvider{ID: "keycloak", Issuer: "https://sso.example.com", ClientID: "ostrakon", ClientSecret: "s3cr3t-value"}

	for _, out := range []string{
		fmt.Sprintf("%v", p),
		fmt.Sprintf("%+v", p),
		fmt.Sprintf("%#v", p),
		fmt.Sprintf("%s", p),
		fmt.Sprintf("%v", &p),
		p.String(),
	} {
		assert.NotContains(t, out, "s3cr3t-value")
		assert.Contains(t, out, "client_secret=[redacted]")
	}

	raw, err := json.Marshal(p)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "s3cr3t-value")
}

func TestLoadOIDCEnvIsNotUnknown(t *testing.T) {
	cfg, logs := loadFromEnv(t, map[string]string{
		"OSTRAKON_AUTH_OIDC_PROVIDERS":              "keycloak",
		"OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URL":      "https://o.example.com",
		"OSTRAKON_AUTH_OIDC_KEYCLOAK_ISSUER":        "https://sso.example.com",
		"OSTRAKON_AUTH_OIDC_KEYCLOAK_CLIENT_SECRET": "s3cr3t-value",
	})

	assert.Equal(t, []string{"keycloak"}, cfg.Auth.OIDC.Providers)
	assert.Equal(t, "https://o.example.com", cfg.Auth.OIDC.RedirectBaseURL)
	assert.NotContains(t, logs, "unknown environment variable")
	assert.NotContains(t, logs, "s3cr3t-value")
}

func TestLoadOIDCEnvTypoIsUnknown(t *testing.T) {
	_, logs := loadFromEnv(t, map[string]string{
		"OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URI":                         "https://o.example.com",
		"OSTRAKON_AUTH_OIDC_GOOGLE_CLIENT_SECERT":                      "s3cr3t-value",
		"OSTRAKON_AUTH_OIDC_keycloak_ISSUER":                           "https://sso.example.com",
		"OSTRAKON_AUTH_OIDC_GOOGLE_CLIENT_ID":                          "id",
		"OSTRAKON_AUTH_OIDC_THIRTYTHREECHARACTERSLONGIDENTIFIER9_NAME": "x",
	})

	assert.Contains(t, logs, "OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URI")
	assert.Contains(t, logs, "OSTRAKON_AUTH_OIDC_GOOGLE_CLIENT_SECERT")
	assert.Contains(t, logs, "OSTRAKON_AUTH_OIDC_keycloak_ISSUER")
	assert.Contains(t, logs, "OSTRAKON_AUTH_OIDC_THIRTYTHREECHARACTERSLONGIDENTIFIER9_NAME")
	assert.NotContains(t, logs, "OSTRAKON_AUTH_OIDC_GOOGLE_CLIENT_ID")
	assert.NotContains(t, logs, "s3cr3t-value")
}
