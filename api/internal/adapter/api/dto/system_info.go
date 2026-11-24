package dto

import "github.com/ostrakon-app/ostrakon/api/internal/core/domain"

// MigrationStatusResponse is the schema migration state.
type MigrationStatusResponse struct {
	Applied  uint `json:"applied" example:"42"`
	Expected uint `json:"expected" example:"42"`
	Dirty    bool `json:"dirty" example:"false"`
}

// SystemInfoResponse describes the running deployment.
type SystemInfoResponse struct {
	Version     string `json:"version" example:"v0.6.1"`
	Commit      string `json:"commit" example:"bcd0d51a3f9e2c7b8d4e5f6a7b8c9d0e1f2a3b4c"`
	BuildDate   string `json:"build_date" example:"2026-11-18T10:30:00Z"`
	Environment string `json:"environment" example:"prod"`
	// Edition is "community" (self-hosted, no plan limits) or "saas".
	Edition string `json:"edition" example:"community"`
	// PlansEnabled tells whether plan limits and quotas apply on this instance.
	PlansEnabled       bool                    `json:"plans_enabled" example:"false"`
	Migration          MigrationStatusResponse `json:"migration"`
	TimescaleDBVersion string                  `json:"timescaledb_version" example:"2.24.0"`
}

// NewSystemInfoResponse creates a system info response.
func NewSystemInfoResponse(info *domain.SystemInfo) *SystemInfoResponse {
	return &SystemInfoResponse{
		Version:      info.Version,
		Commit:       info.Commit,
		BuildDate:    info.BuildDate,
		Environment:  info.Environment,
		Edition:      info.Edition,
		PlansEnabled: info.PlansEnabled,
		Migration: MigrationStatusResponse{
			Applied:  info.Migration.Applied,
			Expected: info.Migration.Expected,
			Dirty:    info.Migration.Dirty,
		},
		TimescaleDBVersion: info.TimescaleDBVersion,
	}
}
