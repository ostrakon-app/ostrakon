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
// Tests skip themselves when no Docker daemon is reachable, so the tag can be
// passed in CI without a container runtime.
package testhelpers

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/hoka/becounted/internal/adapter/storage/postgres"
)

// TimescaleDBImage is the container image used by StartTestDB. The migrations
// enable the timescaledb extension and create hypertables, so a plain postgres
// image is not enough.
const TimescaleDBImage = "timescale/timescaledb:latest-pg16"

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
// registers the cleanup on t. The test is skipped when Docker is unavailable.
//
// Every call starts a fresh container (~15s). Packages with several
// integration tests should call StartTestDB once from TestMain and share the
// result instead.
func NewTestDB(t *testing.T) *TestDB {
	t.Helper()

	testcontainers.SkipIfProviderIsNotHealthy(t)

	db, cleanup, err := StartTestDB(context.Background())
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
	if err := db.MigrateUp(); err != nil {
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
