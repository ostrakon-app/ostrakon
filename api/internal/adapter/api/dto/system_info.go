package dto

import "github.com/ostrakon-app/ostrakon/api/internal/core/domain"

// MigrationStatusResponse is the schema migration state.
type MigrationStatusResponse struct {
	Applied  uint `json:"applied" example:"42"`
	Expected uint `json:"expected" example:"42"`
	Dirty    bool `json:"dirty" example:"false"`
}

// SystemInfoResponse describes the running deployment. The build identity
// details, the environment and the database state are only sent to instance
// admins (plan admin); other accounts get the version, edition and plans flag.
type SystemInfoResponse struct {
	Version string `json:"version" example:"v0.6.1"`
	// Commit, BuildDate and Environment are instance admin only.
	Commit      string `json:"commit,omitempty" example:"bcd0d51a3f9e2c7b8d4e5f6a7b8c9d0e1f2a3b4c"`
	BuildDate   string `json:"build_date,omitempty" example:"2026-11-18T10:30:00Z"`
	Environment string `json:"environment,omitempty" example:"prod"`
	// Edition is "community" (self-hosted, no plan limits) or "saas".
	Edition string `json:"edition" example:"community"`
	// PlansEnabled tells whether plan limits and quotas apply on this instance.
	PlansEnabled bool `json:"plans_enabled" example:"false"`
	// Migration and TimescaleDBVersion are instance admin only.
	Migration          *MigrationStatusResponse `json:"migration,omitempty"`
	TimescaleDBVersion string                   `json:"timescaledb_version,omitempty" example:"2.24.0"`
}

// NewSystemInfoResponse creates a system info response. Without admin it keeps
// only the version, the edition and the plans flag.
func NewSystemInfoResponse(info *domain.SystemInfo, admin bool) *SystemInfoResponse {
	resp := &SystemInfoResponse{
		Version:      info.Version,
		Edition:      info.Edition,
		PlansEnabled: info.PlansEnabled,
	}
	if !admin {
		return resp
	}
	resp.Commit = info.Commit
	resp.BuildDate = info.BuildDate
	resp.Environment = info.Environment
	resp.Migration = &MigrationStatusResponse{
		Applied:  info.Migration.Applied,
		Expected: info.Migration.Expected,
		Dirty:    info.Migration.Dirty,
	}
	resp.TimescaleDBVersion = info.TimescaleDBVersion
	return resp
}

// SystemFeaturesResponse lists the switches of the instance the front needs
// before any login.
type SystemFeaturesResponse struct {
	// Edition is "community" or "saas".
	Edition string `json:"edition" example:"community"`
	// PublicTriggers tells whether triggers can be public and /public/* is served.
	PublicTriggers bool `json:"public_triggers" example:"false"`
	// Signup tells whether POST /auth/register creates accounts.
	Signup bool `json:"signup" example:"true"`
}
