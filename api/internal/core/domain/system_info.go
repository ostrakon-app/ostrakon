package domain

// MigrationStatus is the schema migration state of the database.
// Applied is the version recorded in schema_migrations, Expected the highest
// migration embedded in the binary.
type MigrationStatus struct {
	Applied  uint
	Expected uint
	Dirty    bool
}

// SystemInfo describes the running deployment: build identity, environment and
// database state. TimescaleDBVersion is empty when the extension is absent or
// could not be read.
type SystemInfo struct {
	Version     string
	Commit      string
	BuildDate   string
	Environment string
	// Edition is "community" or "saas"; PlansEnabled tells whether plan limits
	// and quotas apply on this instance.
	Edition            string
	PlansEnabled       bool
	Migration          MigrationStatus
	TimescaleDBVersion string
}
