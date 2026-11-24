//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BEC-231: the hour and weekday axes of GET /events/breakdown read the hourly
// aggregate events_hourly. Its figures equal the raw ones (including the hours not
// materialised yet, ragged window edges and non-UTC zones), the other requests stay raw,
// and no deleted event keeps being counted.

// materialise fills events_hourly the way a policy run does, up to the last whole hour
// before the real-time part.
func materialise(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`CALL refresh_continuous_aggregate('events_hourly', $1::timestamptz - interval '31 days', date_trunc('hour', $1::timestamptz - interval '1 hour'))`, now)
	require.NoError(t, err)
}

// materialisedRows counts the rows actually stored by the aggregate (the view alone
// would also answer from raw events through its real-time part).
func materialisedRows(t *testing.T, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var schema, name string
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT materialization_hypertable_schema, materialization_hypertable_name
		FROM timescaledb_information.continuous_aggregates WHERE view_name = 'events_hourly'`).Scan(&schema, &name))
	return countRows(t, pool, fmt.Sprintf(`SELECT count(*) FROM %s.%s WHERE %s`, schema, name, where), args...)
}

func insertEvents(t *testing.T, repo *postgres.EventRepository, evs []*domain.Event) {
	t.Helper()
	require.NoError(t, repo.BulkInsert(context.Background(), evs))
}

func newEvent(id uuid.UUID, at time.Time, meta string, expires time.Time) *domain.Event {
	return &domain.Event{Time: at, TriggerID: id, Metadata: json.RawMessage(meta), ExpiresAt: expires}
}

func TestEventRepository_GetScopedBreakdown_AggregateEqualsRaw(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec231")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	ids := []uuid.UUID{mk("a"), mk("b"), mk("c")}
	outside := mk("outside")

	// A pool whose statements are recorded: the route is asserted, not assumed.
	cfg, err := pgxpool.ParseConfig(db.DSN)
	require.NoError(t, err)
	rec := &lastStatement{}
	cfg.ConnConfig.Tracer = rec
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	repo := postgres.NewEventRepository(&postgres.DB{Pool: pool})
	raw := postgres.NewEventRepository(db.DB).RawBreakdown()
	writer := postgres.NewEventRepository(db.DB)
	lastSQL := func() string {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return rec.sql
	}

	rng := rand.New(rand.NewSource(231))
	now := time.Now().UTC()
	if v := os.Getenv("BEC_TEST_NOW"); v != "" {
		now, _ = time.Parse(time.RFC3339, v)
	}
	expires := now.Add(60 * 24 * time.Hour)
	countries := []string{"FR", "FR", "FR", "US", "US", "DE", "JP"}
	gen := func(id uuid.UUID, from, to time.Duration) *domain.Event {
		at := now.Add(-from + time.Duration(rng.Int63n(int64(from-to))))
		meta := map[string]interface{}{"_geo_country": countries[rng.Intn(len(countries))]}
		switch rng.Intn(10) {
		case 0:
			delete(meta, "_geo_country")
		case 1:
			meta["_geo_country"] = ""
		case 2:
			meta["_geo_country"] = map[string]interface{}{"x": 1}
		case 3:
			meta["_geo_country"] = float64(rng.Intn(3))
		}
		b, _ := json.Marshal(meta)
		return &domain.Event{Time: at, TriggerID: id, Metadata: b, ExpiresAt: expires}
	}

	// Past hours, then materialised; then events in the real-time part (the current
	// hour and the previous one), plus a trigger outside the scope.
	var past, recent []*domain.Event
	for i := 0; i < 1500; i++ {
		past = append(past, gen(ids[rng.Intn(3)], 120*time.Hour, 90*time.Minute))
	}
	insertEvents(t, writer, past)
	materialise(t, db.Pool, now)
	require.Positive(t, materialisedRows(t, db.Pool, `trigger_id = $1`, ids[0]), "the aggregate must hold rows, or the test reads raw events only")
	// Everything from the first hour materialise() left out: the real-time part. An
	// event stamped before it would be a late write into a materialised hour, which
	// ingest never does (events are stamped when received).
	sinceWatermark := now.Sub(now.Add(-time.Hour).Truncate(time.Hour))
	for i := 0; i < 120; i++ {
		recent = append(recent, gen(ids[rng.Intn(3)], sinceWatermark, time.Second))
	}
	for i := 0; i < 50; i++ {
		recent = append(recent, gen(outside, 100*time.Hour, time.Second))
	}
	insertEvents(t, writer, recent)

	from := now.Add(-100*time.Hour - 17*time.Minute).Format(time.RFC3339Nano)
	to := now.Add(time.Minute).Format(time.RFC3339Nano)
	axes := []struct{ dim, cross string }{
		{port.BreakdownHour, ""},
		{port.BreakdownWeekday, ""},
		{port.BreakdownWeekday, port.BreakdownHour},
		{port.BreakdownHour, port.BreakdownWeekday},
	}
	for _, tz := range []struct {
		name string
		agg  bool
	}{
		{"UTC", true}, {"Europe/Paris", true}, {"America/Los_Angeles", true}, {"Asia/Tokyo", true},
		{"Asia/Kolkata", false}, {"Asia/Kathmandu", false},
	} {
		for _, ax := range axes {
			t.Run(fmt.Sprintf("%s/%s x %s", tz.name, ax.dim, ax.cross), func(t *testing.T) {
				q := port.ScopedBreakdownQuery{TriggerIDs: ids, From: from, To: to, Timezone: tz.name, Dimension: ax.dim, Cross: ax.cross, Limit: 50}
				got, err := repo.GetScopedBreakdown(ctx, q)
				require.NoError(t, err)
				usedAggregate := strings.Contains(lastSQL(), "events_hourly")
				want, err := raw.GetScopedBreakdown(ctx, q)
				require.NoError(t, err)
				assert.Equal(t, want, got)
				assert.NotZero(t, len(want.Buckets)+len(want.Pairs))

				if tz.agg {
					assert.True(t, usedAggregate, "covered request must read events_hourly")
				} else {
					assert.False(t, usedAggregate, "half-hour zone on a time axis must read raw events")
				}
			})
		}
	}

	t.Run("uncovered requests stay raw", func(t *testing.T) {
		for _, q := range []port.ScopedBreakdownQuery{
			{Dimension: "page"},
			{Dimension: "_geo_country"},
			{Dimension: "_geo_country", Cross: port.BreakdownHour},
			{Dimension: port.BreakdownHour, Cross: "page"},
			{Dimension: port.BreakdownHour, Filter: map[string]interface{}{"_geo_country": "FR"}},
		} {
			q.TriggerIDs, q.From, q.To, q.Timezone, q.Limit = ids, from, to, "UTC", 20
			_, err := repo.GetScopedBreakdown(ctx, q)
			require.NoError(t, err)
			assert.NotContains(t, lastSQL(), "events_hourly")
		}
	})

	t.Run("a window without a whole hour stays raw", func(t *testing.T) {
		q := port.ScopedBreakdownQuery{TriggerIDs: ids, From: now.Truncate(time.Hour).Add(5 * time.Minute).Format(time.RFC3339Nano), To: to,
			Timezone: "UTC", Dimension: port.BreakdownHour, Limit: 20}
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.NotContains(t, lastSQL(), "events_hourly")
		want, err := raw.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("an event stamped in the last hour counts before any refresh", func(t *testing.T) {
		q := port.ScopedBreakdownQuery{TriggerIDs: ids[:1], From: now.Add(-24 * time.Hour).Format(time.RFC3339Nano), To: now.Add(time.Hour).Format(time.RFC3339Nano), Timezone: "UTC", Dimension: port.BreakdownHour, Limit: 20}
		before, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		insertEvents(t, writer, []*domain.Event{newEvent(ids[0], now.Add(-time.Second), `{}`, expires)})
		after, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.Equal(t, before.Total+1, after.Total)
		assert.Contains(t, lastSQL(), "events_hourly")
	})
}

// A delete only invalidates the hours it touched: until they are re-materialised the
// aggregate keeps counting deleted events. Every purge path refreshes right after.
func TestBreakdownAggregate_DeletedEventsAreNotCounted(t *testing.T) {
	ctx := context.Background()
	hourTotal := func(t *testing.T, repo *postgres.EventRepository, id uuid.UUID) int64 {
		t.Helper()
		got, err := repo.GetScopedBreakdown(ctx, port.ScopedBreakdownQuery{
			TriggerIDs: []uuid.UUID{id}, From: "now-720h", To: "now", Timezone: "UTC", Dimension: port.BreakdownHour, Limit: 20})
		require.NoError(t, err)
		return got.Total
	}
	// seed inserts n events three days ago, one per minute from offset.
	seed := func(t *testing.T, repo *postgres.EventRepository, id uuid.UUID, n int, offset time.Duration, expires time.Time) {
		t.Helper()
		var evs []*domain.Event
		for i := 0; i < n; i++ {
			evs = append(evs, newEvent(id, time.Now().Add(-72*time.Hour).Add(offset+time.Duration(i)*time.Minute), `{"_geo_country":"FR"}`, expires))
		}
		insertEvents(t, repo, evs)
	}
	aggregated := func(t *testing.T, db *testhelpers.TestDB, id uuid.UUID) int64 {
		t.Helper()
		var n int64
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT coalesce(sum(n), 0) FROM events_hourly WHERE trigger_id = $1`, id).Scan(&n))
		return n
	}

	t.Run("a plain delete leaves the aggregate stale until it is refreshed", func(t *testing.T) {
		db := testhelpers.NewTestDB(t)
		owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "stale")
		tr := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "stale", domain.VisibilityPrivate)
		repo := postgres.NewEventRepository(db.DB)
		seed(t, repo, tr.ID, 40, 0, time.Now().Add(time.Hour))
		materialise(t, db.Pool, time.Now().UTC())
		require.EqualValues(t, 40, hourTotal(t, repo, tr.ID))

		_, err := db.Pool.Exec(ctx, `DELETE FROM events WHERE trigger_id = $1`, tr.ID)
		require.NoError(t, err)
		assert.EqualValues(t, 40, hourTotal(t, repo, tr.ID), "premise: the aggregate is stale after a plain delete")
		materialise(t, db.Pool, time.Now().UTC())
		assert.EqualValues(t, 0, hourTotal(t, repo, tr.ID))
	})

	t.Run("expiry purge", func(t *testing.T) {
		db := testhelpers.NewTestDB(t)
		owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "expiry")
		tr := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "expiry", domain.VisibilityPrivate)
		repo := postgres.NewEventRepository(db.DB)
		seed(t, repo, tr.ID, 40, 0, time.Now().Add(-time.Hour))             // expired
		seed(t, repo, tr.ID, 15, 30*time.Second, time.Now().Add(time.Hour)) // live, same hours
		materialise(t, db.Pool, time.Now().UTC())
		require.EqualValues(t, 55, hourTotal(t, repo, tr.ID))

		deleted, err := repo.DeleteExpired(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 40, deleted)
		assert.EqualValues(t, 15, hourTotal(t, repo, tr.ID))
		assert.EqualValues(t, 15, aggregated(t, db, tr.ID))
	})

	t.Run("account purge", func(t *testing.T) {
		db := testhelpers.NewTestDB(t)
		account, tr := seedAccountEvents(t, db, 5)
		repo := postgres.NewEventRepository(db.DB)
		seed(t, repo, tr.ID, 40, 0, time.Now().Add(time.Hour))
		materialise(t, db.Pool, time.Now().UTC())
		require.Positive(t, materialisedRows(t, db.Pool, `trigger_id = $1`, tr.ID))

		accounts := postgres.NewAccountRepository(db.DB)
		require.NoError(t, accounts.RequestDeletion(ctx, account.ID))
		purged, err := accounts.PurgeAccount(ctx, account.ID)
		require.NoError(t, err)
		require.True(t, purged)
		assert.Zero(t, materialisedRows(t, db.Pool, `trigger_id = $1`, tr.ID), "no count survives the purge")
		assert.Zero(t, aggregated(t, db, tr.ID))
	})

	t.Run("tenant deletion", func(t *testing.T) {
		db := testhelpers.NewTestDB(t)
		owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "tenantagg")
		tenantRepo := postgres.NewTenantRepository(db.DB)
		tenant := domain.NewTenant(owner.ID, "agg", "agg-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, postgres.NewTenantMemberRepository(db.DB).Create(ctx, domain.NewTenantMember(tenant.ID, owner.ID, domain.TenantRoleOwner, nil)))
		tr := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "agg-t", domain.VisibilityPrivate)
		repo := postgres.NewEventRepository(db.DB)
		seed(t, repo, tr.ID, 40, 0, time.Now().Add(time.Hour))
		materialise(t, db.Pool, time.Now().UTC())
		require.Positive(t, materialisedRows(t, db.Pool, `trigger_id = $1`, tr.ID))

		_, err := tenantRepo.DeleteWithTriggers(ctx, tenant.ID, false)
		require.NoError(t, err)
		assert.Zero(t, materialisedRows(t, db.Pool, `trigger_id = $1`, tr.ID), "no count survives the deletion")
		assert.Zero(t, aggregated(t, db, tr.ID))
	})
}

func TestMigration039_EventsHourly(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	exists := func() bool {
		return countRows(t, db.Pool, `SELECT count(*) FROM timescaledb_information.continuous_aggregates WHERE view_name = 'events_hourly'`) == 1
	}
	policies := func() int {
		return countRows(t, db.Pool, `
			SELECT count(*) FROM timescaledb_information.jobs
			WHERE proc_name IN ('policy_refresh_continuous_aggregate', 'policy_retention')
			  AND hypertable_name = 'events_hourly'`)
	}
	require.True(t, exists())
	assert.Equal(t, 2, policies(), "one refresh policy and one retention policy")
	assert.Zero(t, materialisedRows(t, db.Pool, `true`), "created WITH NO DATA")

	// Later migrations sit on top of 039: step down until version 38.
	for {
		version, dirty, err := db.DB.MigrateStatus()
		require.NoError(t, err)
		require.False(t, dirty)
		if version <= 38 {
			break
		}
		require.NoError(t, db.DB.MigrateDown())
	}
	require.False(t, exists())
	assert.Zero(t, policies())
	require.NoError(t, db.DB.MigrateUp())
	require.True(t, exists())
	assert.Equal(t, 2, policies())
}
