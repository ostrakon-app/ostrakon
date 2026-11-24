//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BEC-257: read-only aggregates behind the Prometheus business gauges.
func TestMetricsRepository_BusinessCounts(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	apiKeyRepo := postgres.NewAPIKeyRepository(db.DB)
	refreshRepo := postgres.NewRefreshTokenRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	repo := postgres.NewMetricsRepository(db.DB)

	empty, err := repo.BusinessCounts(ctx)
	require.NoError(t, err)
	assert.Zero(t, empty.AccountsByPlan[domain.PlanFree], "the reserved system account is not counted")
	assert.Zero(t, empty.EventsLast24h)
	assert.Contains(t, empty.AccountsByPlan, domain.PlanEnterprise, "every plan is present, even at 0")
	assert.Contains(t, empty.TriggersByVisibility, domain.VisibilityPublic)

	a1 := newIntegrationAccount(t, accountRepo, "m1")
	a2 := newIntegrationAccount(t, accountRepo, "m2")
	premium := newIntegrationAccount(t, accountRepo, "m3")
	deleting := newIntegrationAccount(t, accountRepo, "m4")
	_, err = db.Pool.Exec(ctx, `UPDATE accounts SET plan = 'premium' WHERE id = $1`, premium.ID)
	require.NoError(t, err)
	require.NoError(t, accountRepo.RequestDeletion(ctx, deleting.ID))

	t1 := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, a1.ID, a1.ID, a1.ID, "p1", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, a1.ID, a1.ID, a1.ID, "p2", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, a2.ID, a2.ID, a2.ID, "pub", domain.VisibilityPublic)
	newIntegrationGroup(t, groupRepo, a1.ID, "g1")
	tenant := domain.NewTenant(a1.ID, "t", "t-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	_, err = db.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, account_id) VALUES ($1, $2)`, tenant.ID, a2.ID)
	require.NoError(t, err)
	// Invitations: pending ones are neither used nor expired (one tenant, one trigger).
	for _, q := range []string{
		`INSERT INTO tenant_invitations (tenant_id, token, created_by, expires_at) VALUES ($1, 'ti-live', $2, now() + interval '1 day')`,
		`INSERT INTO tenant_invitations (tenant_id, token, created_by, expires_at) VALUES ($1, 'ti-expired', $2, now() - interval '1 day')`,
		`INSERT INTO tenant_invitations (tenant_id, token, created_by, expires_at, used_at) VALUES ($1, 'ti-used', $2, now() + interval '1 day', now())`,
	} {
		_, err = db.Pool.Exec(ctx, q, tenant.ID, a1.ID)
		require.NoError(t, err)
	}
	_, err = db.Pool.Exec(ctx, `INSERT INTO trigger_invitations (trigger_id, token, permissions, created_by, expires_at) VALUES ($1, 'tr-live', '{}', $2, now() + interval '1 day')`, t1.ID, a1.ID)
	require.NoError(t, err)
	require.NoError(t, apiKeyRepo.Create(ctx, domain.NewAPIKey(a1.ID, "k", []string{"trigger:read:*"}, "sk_"+uuid.NewString()[:8], "hash-"+uuid.NewString())))

	// Refresh tokens: one live, one expired, one rotated away whose child is live.
	live := domain.NewRefreshToken(a1.ID, "live-"+uuid.NewString(), time.Now().Add(time.Hour))
	require.NoError(t, refreshRepo.Create(ctx, live))
	expired := domain.NewRefreshToken(a1.ID, "expired-"+uuid.NewString(), time.Now().Add(-time.Hour))
	require.NoError(t, refreshRepo.Create(ctx, expired))
	parent := domain.NewRefreshToken(a2.ID, "parent-"+uuid.NewString(), time.Now().Add(time.Hour))
	require.NoError(t, refreshRepo.Create(ctx, parent))
	child := domain.NewRotatedRefreshToken(parent, "child-"+uuid.NewString(), time.Now().Add(time.Hour))
	rotated, err := refreshRepo.Rotate(ctx, parent.ID, child)
	require.NoError(t, err)
	require.True(t, rotated)

	recent := []*domain.Event{
		domain.NewEvent(t1.ID, json.RawMessage(`{}`), domain.PlanFree, &a1.ID, domain.AuthTypeJWT),
		domain.NewEvent(t1.ID, json.RawMessage(`{}`), domain.PlanFree, &a1.ID, domain.AuthTypeJWT),
	}
	old := domain.NewEvent(t1.ID, json.RawMessage(`{}`), domain.PlanFree, &a1.ID, domain.AuthTypeJWT)
	old.Time = time.Now().Add(-72 * time.Hour)
	require.NoError(t, eventRepo.BulkInsert(ctx, append(recent, old)))

	got, err := repo.BusinessCounts(ctx)
	require.NoError(t, err)

	assert.EqualValues(t, 2, got.AccountsByPlan[domain.PlanFree], "pending deletion is excluded from the plan count")
	assert.EqualValues(t, 1, got.AccountsByPlan[domain.PlanPremium])
	assert.EqualValues(t, 1, got.AccountsPendingDeletion)
	// Migrations seed global triggers on the system account: compare to the empty baseline.
	assert.EqualValues(t, empty.TriggersByVisibility[domain.VisibilityPrivate]+2, got.TriggersByVisibility[domain.VisibilityPrivate])
	assert.EqualValues(t, empty.TriggersByVisibility[domain.VisibilityPublic]+1, got.TriggersByVisibility[domain.VisibilityPublic])
	assert.EqualValues(t, empty.Triggers+3, got.Triggers)
	assert.EqualValues(t, countRows(t, db.Pool, `SELECT count(*) FROM tenant_members`), got.TenantMembers)
	assert.GreaterOrEqual(t, got.TenantMembers, empty.TenantMembers+1)
	assert.EqualValues(t, 2, got.InvitationsPending, "one live tenant invitation and one live trigger invitation")
	assert.EqualValues(t, 1, got.Groups)
	assert.EqualValues(t, 1, got.Tenants)
	assert.EqualValues(t, 1, got.APIKeys)
	assert.EqualValues(t, 2, got.ActiveSessions, "live + the live child of a rotated token; expired and rotated ones do not count")
	assert.EqualValues(t, 2, got.EventsLast24h, "read from events_hourly, real-time part included")
}

func TestMetricsRepository_EventsHourlyRefreshLag(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewMetricsRepository(db.DB)

	// job_stats reports a job that never ran with last_successful_finish = -infinity.
	t.Run("no run yet is not a measure", func(t *testing.T) {
		lag, ok, err := repo.EventsHourlyRefreshLag(ctx)
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Zero(t, lag)
	})

	t.Run("a successful policy run gives a small lag", func(t *testing.T) {
		var jobID int
		require.NoError(t, db.Pool.QueryRow(ctx, `
			SELECT job_id FROM timescaledb_information.jobs
			WHERE proc_name = 'policy_refresh_continuous_aggregate' AND hypertable_name = 'events_hourly'`).Scan(&jobID))
		// CALL run_job (and refresh_continuous_aggregate) leave job_stats untouched: only
		// a run by the background scheduler is recorded, so ask it to start the job now.
		_, err := db.Pool.Exec(ctx, `SELECT alter_job($1, next_start => now())`, jobID)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			return countRows(t, db.Pool,
				`SELECT count(*) FROM timescaledb_information.job_stats WHERE job_id = $1 AND total_successes > 0`, jobID) == 1
		}, 90*time.Second, 500*time.Millisecond, "the scheduler never ran the refresh policy")

		lag, ok, err := repo.EventsHourlyRefreshLag(ctx)
		require.NoError(t, err)
		require.True(t, ok)
		assert.GreaterOrEqual(t, lag, time.Duration(0))
		assert.Less(t, lag, time.Minute)
	})

	t.Run("lag grows with the time since the run", func(t *testing.T) {
		time.Sleep(1100 * time.Millisecond)
		lag, ok, err := repo.EventsHourlyRefreshLag(ctx)
		require.NoError(t, err)
		require.True(t, ok)
		assert.GreaterOrEqual(t, lag, time.Second)
	})

	t.Run("no policy job is not a measure", func(t *testing.T) {
		_, err := db.Pool.Exec(ctx, `SELECT remove_continuous_aggregate_policy('events_hourly')`)
		require.NoError(t, err)

		_, ok, err := repo.EventsHourlyRefreshLag(ctx)
		require.NoError(t, err)
		assert.False(t, ok)
	})
}

func TestMetricsRepository_EventsHourlyRefreshLagWithoutTimescale(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	// TimescaleDB refuses DROP EXTENSION in a session that already loaded it: use a
	// fresh connection, outside the pool.
	conn, err := pgx.Connect(ctx, db.DSN)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `DROP EXTENSION timescaledb CASCADE`)
	require.NoError(t, err)
	require.NoError(t, conn.Close(ctx))

	// The pool's connections still hold the old library, so use a pool of fresh ones.
	pool, err := pgxpool.New(ctx, db.DSN)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	repo := postgres.NewMetricsRepository(&postgres.DB{Pool: pool})

	lag, ok, err := repo.EventsHourlyRefreshLag(ctx)
	require.NoError(t, err, "an absent extension is a missing measure, not a failure")
	assert.False(t, ok)
	assert.Zero(t, lag)
}
