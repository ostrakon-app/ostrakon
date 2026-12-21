package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

func boolPtr(b bool) *bool { return &b }

func TestPlansEnabledFollowsEditionUnlessExplicit(t *testing.T) {
	tests := []struct {
		name    string
		edition string
		plans   *bool
		want    bool
	}{
		{"community unset", config.EditionCommunity, nil, false},
		{"saas unset", config.EditionSaaS, nil, true},
		{"community explicit true", config.EditionCommunity, boolPtr(true), true},
		{"saas explicit false", config.EditionSaaS, boolPtr(false), false},
		{"community explicit false", config.EditionCommunity, boolPtr(false), false},
		{"saas explicit true", config.EditionSaaS, boolPtr(true), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Edition = tt.edition
			cfg.Plans.Enabled = tt.plans
			assert.Equal(t, tt.want, cfg.PlansEnabled())
		})
	}
}

func TestValidateRefusesUnknownEditionWithoutEchoingIt(t *testing.T) {
	for _, edition := range []string{"", "enterprise", "SaaS", "s3cret-value"} {
		cfg := validConfig()
		cfg.Edition = edition
		err := cfg.Validate()
		require.Error(t, err, "edition %q", edition)
		assert.Contains(t, err.Error(), "edition must be one of: community, saas")
		if edition != "" {
			assert.NotContains(t, err.Error(), edition)
		}
	}
}

// loadEdition loads a config from a yaml body with the edition env cleared, then
// the given env set.
func loadEdition(t *testing.T, body string, env map[string]string) (*config.Config, error) {
	t.Helper()
	for _, k := range []string{
		"OSTRAKON_EDITION", "OSTRAKON_PLANS_ENABLED", "OSTRAKON_PUBLIC_TRIGGERS_ENABLED", "OSTRAKON_DATABASE_AUTO_MIGRATE",
	} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	t.Setenv("OSTRAKON_AUTH_JWT_SECRET", "fake-edition-jwt-secret-0000000000000")
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return config.Load(path)
}

func TestLoadEditionDefaultsToCommunityWithoutPlans(t *testing.T) {
	cfg, err := loadEdition(t, "", nil)
	require.NoError(t, err)
	assert.Equal(t, config.EditionCommunity, cfg.Edition)
	assert.Nil(t, cfg.Plans.Enabled)
	assert.False(t, cfg.PlansEnabled())
	assert.True(t, cfg.Database.AutoMigrate)
}

func TestLoadEditionAndPlansFromYAMLAndEnv(t *testing.T) {
	cfg, err := loadEdition(t, "edition: saas\n", nil)
	require.NoError(t, err)
	assert.True(t, cfg.PlansEnabled())

	cfg, err = loadEdition(t, "edition: saas\nplans:\n  enabled: false\n", nil)
	require.NoError(t, err)
	assert.False(t, cfg.PlansEnabled())

	cfg, err = loadEdition(t, "", map[string]string{"OSTRAKON_EDITION": "saas"})
	require.NoError(t, err)
	assert.True(t, cfg.PlansEnabled())

	// An explicit env false beats the edition default.
	cfg, err = loadEdition(t, "", map[string]string{"OSTRAKON_EDITION": "saas", "OSTRAKON_PLANS_ENABLED": "false"})
	require.NoError(t, err)
	assert.False(t, cfg.PlansEnabled())

	cfg, err = loadEdition(t, "", map[string]string{"OSTRAKON_DATABASE_AUTO_MIGRATE": "false"})
	require.NoError(t, err)
	assert.False(t, cfg.Database.AutoMigrate)
}

func TestLoadRefusesUnknownEdition(t *testing.T) {
	_, err := loadEdition(t, "edition: enterprise\n", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edition must be one of")
	assert.NotContains(t, err.Error(), "enterprise")
}

func TestSignupEnabledByDefaultAndSwitchable(t *testing.T) {
	cfg, err := loadEdition(t, "", nil)
	require.NoError(t, err)
	assert.True(t, cfg.Signup.Enabled)

	cfg, err = loadEdition(t, "signup:\n  enabled: false\n", nil)
	require.NoError(t, err)
	assert.False(t, cfg.Signup.Enabled)

	cfg, err = loadEdition(t, "", map[string]string{"OSTRAKON_SIGNUP_ENABLED": "false"})
	require.NoError(t, err)
	assert.False(t, cfg.Signup.Enabled)
}

func TestPublicTriggersEnabledFollowsEditionUnlessExplicit(t *testing.T) {
	tests := []struct {
		name    string
		edition string
		public  *bool
		want    bool
	}{
		{"community unset", config.EditionCommunity, nil, false},
		{"saas unset", config.EditionSaaS, nil, true},
		{"community explicit true", config.EditionCommunity, boolPtr(true), true},
		{"saas explicit false", config.EditionSaaS, boolPtr(false), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Edition = tt.edition
			cfg.PublicTriggers.Enabled = tt.public
			assert.Equal(t, tt.want, cfg.PublicTriggersEnabled())
		})
	}
}

func TestLoadPublicTriggersFromYAMLAndEnv(t *testing.T) {
	cfg, err := loadEdition(t, "", nil)
	require.NoError(t, err)
	assert.Nil(t, cfg.PublicTriggers.Enabled)
	assert.False(t, cfg.PublicTriggersEnabled())

	cfg, err = loadEdition(t, "edition: saas\n", nil)
	require.NoError(t, err)
	assert.True(t, cfg.PublicTriggersEnabled())

	cfg, err = loadEdition(t, "public_triggers:\n  enabled: true\n", nil)
	require.NoError(t, err)
	assert.True(t, cfg.PublicTriggersEnabled())

	// The env beats the yaml and the edition default, and is independent of plans.
	cfg, err = loadEdition(t, "edition: saas\npublic_triggers:\n  enabled: true\n",
		map[string]string{"OSTRAKON_PUBLIC_TRIGGERS_ENABLED": "false"})
	require.NoError(t, err)
	assert.False(t, cfg.PublicTriggersEnabled())
	assert.True(t, cfg.PlansEnabled())

	cfg, err = loadEdition(t, "", map[string]string{"OSTRAKON_PUBLIC_TRIGGERS_ENABLED": "true"})
	require.NoError(t, err)
	assert.True(t, cfg.PublicTriggersEnabled())
	assert.False(t, cfg.PlansEnabled())
}
