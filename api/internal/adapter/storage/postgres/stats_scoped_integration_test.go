//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// Multi-trigger stats (BEC-203): the buckets of one grouped query equal, trigger
// by trigger, those of GetStats (GET /triggers/:id/stats), then the whole
// GET /stats path on real repositories: a constant number of queries.

func TestEventRepository_GetStatsByTrigger_EqualsPerTriggerStats(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec203eq")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	dense, sparse, boundary, empty, outside := mk("dense"), mk("sparse"), mk("boundary"), mk("empty"), mk("outside")

	to := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	from := to.Add(-72 * time.Hour)
	var evs []*domain.Event
	// dense: every 7 minutes over the window, two labels
	for at, i := from.Add(3*time.Minute), 0; at.Before(to); at, i = at.Add(7*time.Minute), i+1 {
		evs = append(evs, tieEvent(dense, at, fmt.Sprintf("l%d", i%2)))
	}
	// sparse: a handful of events, several in the same bucket
	for _, d := range []time.Duration{time.Minute, 2 * time.Minute, 50 * time.Hour, 50*time.Hour + 20*time.Second, 71 * time.Hour} {
		evs = append(evs, tieEvent(sparse, from.Add(d), "x"))
	}
	// boundary: exactly on from and on to (both inclusive), one second outside
	evs = append(evs,
		tieEvent(boundary, from, "b"), tieEvent(boundary, to, "b"),
		tieEvent(boundary, from.Add(-time.Second), "b"), tieEvent(boundary, to.Add(time.Second), "b"))
	// outside: only before the window
	evs = append(evs, tieEvent(outside, from.Add(-5*time.Hour), "o"))
	require.NoError(t, repo.BulkInsert(ctx, evs))

	ids := []uuid.UUID{dense, sparse, boundary, empty, outside}
	fromS, toS := from.Format(time.RFC3339), to.Format(time.RFC3339)

	for _, interval := range []string{"1m", "5m", "15m", "1h", "6h", "1d", "7d", "30d"} {
		for _, filter := range []map[string]interface{}{nil, {"label": "l0"}} {
			t.Run(fmt.Sprintf("interval %s filter %v", interval, filter), func(t *testing.T) {
				grouped, err := repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{
					TriggerIDs: ids, From: fromS, To: toS, Interval: interval, Filter: filter,
				})
				require.NoError(t, err)
				for _, id := range ids {
					single, err := repo.GetStats(ctx, port.StatsQuery{TriggerID: id, From: fromS, To: toS, Interval: interval, Filter: filter})
					require.NoError(t, err)
					assert.Equal(t, single.Buckets, bucketsOrEmpty(grouped[id]), "trigger %s", id)
				}
				assert.NotContains(t, grouped, empty, "a trigger without events has no entry")
			})
		}
	}

	t.Run("a trigger outside the requested list is never read", func(t *testing.T) {
		grouped, err := repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{TriggerIDs: []uuid.UUID{sparse}, From: fromS, To: toS, Interval: "1h"})
		require.NoError(t, err)
		assert.Len(t, grouped, 1)
		assert.Contains(t, grouped, sparse)
	})

	t.Run("invalid interval", func(t *testing.T) {
		_, err := repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{TriggerIDs: ids, From: fromS, To: toS, Interval: "3m"})
		assert.ErrorIs(t, err, port.ErrInvalidStatsInterval)
	})
}

func bucketsOrEmpty(b []port.StatsBucket) []port.StatsBucket {
	if b == nil {
		return []port.StatsBucket{}
	}
	return b
}

// GetStats keeps the first 10000 buckets of a trigger; so does the grouped query.
func TestEventRepository_GetStatsByTrigger_PerTriggerBucketCapMatchesGetStats(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewEventRepository(db.DB)
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec203cap")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	long := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "long", domain.VisibilityPrivate).ID
	short := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "short", domain.VisibilityPrivate).ID

	to := time.Now().UTC().Truncate(time.Minute)
	from := to.Add(-30 * 24 * time.Hour)
	// One event per minute, 12000 buckets: over the cap.
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT $2::timestamptz + g * interval '1 minute', $1, '{}', now() + interval '60 days' FROM generate_series(0, 11999) g`, long, from)
	require.NoError(t, err)
	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{tieEvent(short, from.Add(time.Hour), "s")}))

	fromS, toS := from.Format(time.RFC3339), to.Format(time.RFC3339)
	grouped, err := repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{TriggerIDs: []uuid.UUID{long, short}, From: fromS, To: toS, Interval: "1m"})
	require.NoError(t, err)
	single, err := repo.GetStats(ctx, port.StatsQuery{TriggerID: long, From: fromS, To: toS, Interval: "1m"})
	require.NoError(t, err)

	require.Len(t, single.Buckets, 10000)
	assert.Equal(t, single.Buckets, grouped[long])
	assert.Len(t, grouped[short], 1, "the cap is per trigger, not shared")
}

// More buckets than MaxScopedStatsBuckets across the triggers: an error, not a
// silent cut.
func TestEventRepository_GetStatsByTrigger_TooManyBuckets(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewEventRepository(db.DB)

	to := time.Now().UTC().Truncate(time.Minute)
	from := to.Add(-30 * 24 * time.Hour)
	n := port.MaxScopedStatsBuckets/port.MaxStatsBucketsPerTrigger + 1 // 21 triggers x 10000 buckets
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.New()
	}
	// Bench-style shortcut: no trigger rows, the events table has no use for them here.
	_, err := db.Pool.Exec(ctx, `ALTER TABLE events DROP CONSTRAINT events_trigger_id_fkey`)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT $2::timestamptz + g * interval '1 minute', t, '{}', now() + interval '60 days'
		FROM unnest($1::uuid[]) t, generate_series(0, 9999) g`, ids, from)
	require.NoError(t, err)

	_, err = repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{TriggerIDs: ids, From: from.Format(time.RFC3339), To: to.Format(time.RFC3339), Interval: "1m"})
	assert.ErrorIs(t, err, port.ErrScopedStatsTooLarge)

	got, err := repo.GetStatsByTrigger(ctx, port.ScopedStatsQuery{TriggerIDs: ids[:n-1], From: from.Format(time.RFC3339), To: to.Format(time.RFC3339), Interval: "1m"})
	require.NoError(t, err)
	assert.Len(t, got, n-1, "exactly at the cap is accepted")
}

type scopedStatsStack struct {
	pool   *pgxpool.Pool
	stats  *service.ScopedStatsService
	count  *queryCounter
	traced *postgres.DB
}

// newScopedStatsStack builds GET /stats's service on real repositories over a
// pool that counts every statement.
func newScopedStatsStack(t *testing.T, db *testhelpers.TestDB) *scopedStatsStack {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(db.DSN)
	require.NoError(t, err)
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	traced := &postgres.DB{Pool: pool}
	triggerRepo := postgres.NewTriggerRepository(traced)
	resolver := service.NewScopeResolver(triggerRepo, postgres.NewTriggerAccessRepository(traced),
		postgres.NewTenantMemberRepository(traced), postgres.NewGroupRepository(traced))
	return &scopedStatsStack{
		pool:   pool,
		stats:  service.NewScopedStatsService(resolver, postgres.NewEventRepository(traced), triggerRepo),
		count:  counter,
		traced: traced,
	}
}

// Resolution included, a call costs the same number of SQL statements for a
// scope of 3 triggers and for a scope of 30, authenticated and public.
func TestScopedStats_QueryCountDoesNotGrowWithTheScope(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	stack := newScopedStatsStack(t, db)

	type world struct {
		me       *domain.Account
		org      *domain.Tenant
		group    *domain.Group
		all      []uuid.UUID
		publicID []uuid.UUID
	}
	build := func(n int, tag string) world {
		me := newIntegrationAccount(t, accountRepo, tag+"-me")
		other := newIntegrationAccount(t, accountRepo, tag+"-other")
		org := domain.NewTenant(me.ID, tag+"-org", tag+"-org", nil)
		require.NoError(t, tenantRepo.Create(ctx, org))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(org.ID, me.ID, domain.TenantRoleViewer, nil)))
		group := domain.NewTenantGroup(org.ID, tag+"-group", "#aabbcc", "i")
		require.NoError(t, groupRepo.Create(ctx, group))

		w := world{me: me, org: org, group: group}
		at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
		var evs []*domain.Event
		add := func(id uuid.UUID) {
			w.all = append(w.all, id)
			evs = append(evs, tieEvent(id, at, tag))
		}
		for i := 0; i < n; i++ {
			add(newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, me.ID, me.ID, me.ID, fmt.Sprintf("%s-p%d", tag, i), domain.VisibilityPrivate).ID)
			add(newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, org.ID, uuid.Nil, me.ID, fmt.Sprintf("%s-o%d", tag, i), domain.VisibilityPrivate).ID)
			s := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, fmt.Sprintf("%s-s%d", tag, i), domain.VisibilityPrivate)
			require.NoError(t, accessRepo.Grant(ctx, domain.NewTriggerAccess(s.ID, domain.SubjectTypeAccount, me.ID, []string{domain.PermissionStats}, other.ID)))
			add(s.ID)
			g := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, org.ID, uuid.Nil, me.ID, fmt.Sprintf("%s-g%d", tag, i), domain.VisibilityPrivate)
			g.GroupID = &group.ID
			require.NoError(t, triggerRepo.Update(ctx, g))
			add(g.ID)
			pub := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, fmt.Sprintf("%s-pub%d", tag, i), domain.VisibilityPublic)
			w.publicID = append(w.publicID, pub.ID)
			evs = append(evs, tieEvent(pub.ID, at, tag))
		}
		require.NoError(t, eventRepo.BulkInsert(ctx, evs))
		return w
	}
	small, large := build(3, "small"), build(30, "large")

	forms := func(w world) map[string]service.ScopeSpec {
		return map[string]service.ScopeSpec{
			"scope=all":    {All: true},
			"owner=tenant": {Owner: &service.OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: w.org.ID}},
			"owner=me":     {Owner: &service.OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: w.me.ID}},
			"group_id":     {GroupID: &w.group.ID},
			"trigger_ids":  {TriggerIDs: w.all[:min(len(w.all), service.MaxScopeTriggerIDs)]},
		}
	}
	call := func(w world, spec service.ScopeSpec) int64 {
		before := stack.count.n.Load()
		res, err := stack.stats.GetScopedStats(ctx, accountSubject(w.me.ID), spec, "now-3h", "now", "1h", nil)
		require.NoError(t, err)
		assert.NotEmpty(t, res.Triggers)
		return stack.count.n.Load() - before
	}

	smallForms, largeForms := forms(small), forms(large)
	for name := range smallForms {
		t.Run(name, func(t *testing.T) {
			a, b := call(small, smallForms[name]), call(large, largeForms[name])
			t.Logf("%s: %d statements for the small scope, %d for the large one", name, a, b)
			assert.Equal(t, a, b, "statements per call must not depend on the number of triggers")
			assert.LessOrEqual(t, b, int64(5))
		})
	}

	t.Run("public", func(t *testing.T) {
		publicCall := func(w world) int64 {
			before := stack.count.n.Load()
			ids := w.publicID[:min(len(w.publicID), service.MaxScopeTriggerIDs)]
			res, err := stack.stats.GetPublicScopedStats(ctx, "test", ids, "now-3h", "now", "1h", nil)
			require.NoError(t, err)
			assert.Len(t, res.Triggers, len(ids))
			for _, tr := range res.Triggers {
				assert.Len(t, tr.Buckets, 1)
			}
			return stack.count.n.Load() - before
		}
		a, b := publicCall(small), publicCall(large)
		t.Logf("public: %d statements for 3 triggers, %d for 30", a, b)
		assert.Equal(t, a, b)
		assert.LessOrEqual(t, b, int64(2))
	})
}
