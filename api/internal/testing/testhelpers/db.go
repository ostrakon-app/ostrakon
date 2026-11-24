//go:build integration

// Package testhelpers provides infrastructure for integration tests.
//
// Integration tests are gated behind the "integration" build tag so the
// default `go test ./...` stays fast and Docker-free. The helpers start
// throwaway containers with testcontainers-go, apply the SQL migrations
// embedded in api/migrations, and hand back a live repository layer.
//
// Run them with:
//
//	go test -tags=integration ./internal/adapter/storage/postgres/...
//
// Tests skip themselves when no Docker daemon is reachable, except in CI where
// a missing runtime fails the test so the job can never report green without
// having run.
package testhelpers

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
)

// TimescaleDBImage is the container image used by StartTestDB. It is the exact
// image prod runs (multi-arch index digest, so every host architecture gets
// the same bits). Prod is managed by infra (INFRA-25); keep docker/docker-compose.yml
// in sync with this constant, and upgrade TimescaleDB through infra first.
// The migrations enable the timescaledb extension and create hypertables and
// continuous aggregates, so a plain postgres image is not enough.
const TimescaleDBImage = "timescale/timescaledb:2.24.0-pg16@sha256:5db0a2eb9cde672e5ea90336f72d220c016cc5046c61d88d284e7f0aa47ef7db"

// TestDB is a disposable database with every migration applied.
type TestDB struct {
	// DB is the repository layer, ready to build repositories from.
	DB *postgres.DB
	// Pool is the underlying connection pool.
	Pool *pgxpool.Pool
	// DSN is the connection string of the test database.
	DSN string
}

// NewTestDB starts a TimescaleDB container, applies all migrations and
// registers the cleanup on t. The test is skipped when Docker is unavailable,
// except in CI where it fails instead.
//
// Every call starts a fresh container (~15s). Packages with several
// integration tests should call StartTestDB once from TestMain and share the
// result instead.
func NewTestDB(t *testing.T) *TestDB {
	return NewTestDBAt(t, 0)
}

// NewTestDBAt is NewTestDB but stops the migrations at the given version
// (0 = apply all), so a test can drive the remaining migrations itself.
func NewTestDBAt(t *testing.T, version uint) *TestDB {
	t.Helper()

	requireProviderHealthy(t)

	db, cleanup, err := startTestDB(context.Background(), version)
	require.NoError(t, err, "failed to start test database")

	t.Cleanup(cleanup)

	return db
}

// StartTestDB starts a TimescaleDB container and applies all migrations. It
// returns the database and a cleanup function that terminates the container.
//
// Unlike NewTestDB it does not depend on *testing.T, so it can be called from
// TestMain.
func StartTestDB(ctx context.Context) (*TestDB, func(), error) {
	return startTestDB(ctx, 0)
}

func startTestDB(ctx context.Context, version uint) (*TestDB, func(), error) {
	container, err := tcpostgres.Run(ctx, TimescaleDBImage,
		tcpostgres.WithDatabase("becounted_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		// The image restarts itself once during init, so wait for the second
		// "ready to accept connections" log before connecting.
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("testhelpers.StartTestDB: start container: %w", err)
	}

	terminate := func() {
		_ = container.Terminate(context.Background())
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("testhelpers.StartTestDB: build connection string: %w", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("testhelpers.StartTestDB: create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		terminate()
		return nil, nil, fmt.Errorf("testhelpers.StartTestDB: ping database: %w", err)
	}

	db := &postgres.DB{Pool: pool}
	var migrateErr error
	if version > 0 {
		migrateErr = db.MigrateTo(version)
	} else {
		migrateErr = db.MigrateUp()
	}
	if err := migrateErr; err != nil {
		pool.Close()
		terminate()
		return nil, nil, fmt.Errorf("testhelpers.StartTestDB: apply migrations: %w", err)
	}

	cleanup := func() {
		pool.Close()
		terminate()
	}

	return &TestDB{DB: db, Pool: pool, DSN: dsn}, cleanup, nil
}

// requireProviderHealthy verifies that a container runtime is reachable before
// starting a test container. Locally a missing daemon skips the test; when
// CI=true the test fails instead, so a green CI run always means the
// integration tests actually executed.
func requireProviderHealthy(t *testing.T) {
	t.Helper()

	if reason := providerHealthError(); reason != "" {
		if os.Getenv("CI") == "true" {
			t.Fatalf("container runtime unavailable, CI requires it: %s", reason)
		}
		t.Skipf("container runtime unavailable, skipping: %s", reason)
	}
}

// providerHealthError returns a non-empty reason when the Docker provider is
// unavailable or unhealthy. It mirrors testcontainers.SkipIfProviderIsNotHealthy
// but reports the reason instead of skipping the test.
func providerHealthError() (reason string) {
	defer func() {
		if r := recover(); r != nil {
			reason = fmt.Sprintf("recovered from panic: %v", r)
		}
	}()

	provider, err := testcontainers.ProviderDocker.GetProvider()
	if err != nil {
		return err.Error()
	}
	if err := provider.Health(context.Background()); err != nil {
		return err.Error()
	}
	return ""
}
