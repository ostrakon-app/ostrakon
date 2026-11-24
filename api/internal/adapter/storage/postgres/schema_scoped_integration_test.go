//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// Multi-trigger metadata schema and facets (BEC-207): the facets of one grouped
// query equal the SUM of the per-trigger facets (a merge of per-trigger top
// values would not), the merged schema is the union of the per-trigger schemas,
// then the whole path on real repositories: a constant number of queries.

func scopedMetaEvent(trigger uuid.UUID, age time.Duration, meta string) *domain.Event {
	now := time.Now()
	return &domain.Event{Time: now.Add(-age), TriggerID: trigger, Metadata: json.RawMessage(meta), ExpiresAt: now.Add(60 * 24 * time.Hour)}
}

func TestEventRepository_GetScopedMetadataFacets_EqualsSumOfPerTriggerFacets(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec207facets")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	a, b, c, empty, outside := mk("a"), mk("b"), mk("c"), mk("empty"), mk("outside")

	var evs []*domain.Event
	add := func(id uuid.UUID, n int, age time.Duration, meta string) {
		for i := 0; i < n; i++ {
			evs = append(evs, scopedMetaEvent(id, age, meta))
		}
	}
	// Each trigger has its own winner (x, z, w) but y is second everywhere: the
	// scope winner is y (27), which no per-trigger top 1 contains.
	add(a, 10, time.Minute, `{"v":"x","n":3}`)
	add(a, 9, time.Minute, `{"v":"y","n":8}`)
	add(b, 10, time.Minute, `{"v":"z","n":-2.5}`)
	add(b, 9, time.Minute, `{"v":"y"}`)
	add(c, 10, time.Minute, `{"v":"w","n":"oops"}`)
	add(c, 9, time.Minute, `{"v":"y","n":null}`)
	add(c, 4, time.Minute, `{"v":true}`)
	add(c, 3, time.Minute, `{"v":1}`)
	add(c, 2, time.Minute, `{"v":"1"}`)
	add(c, 2, time.Minute, `{"v":{"nested":1}}`)
	add(c, 1, time.Minute, `{"other":1}`)
	add(a, 5, 40*24*time.Hour, `{"v":"old"}`) // outside the 30 days
	add(outside, 50, time.Minute, `{"v":"y"}`)
	require.NoError(t, repo.BulkInsert(ctx, evs))

	ids := []uuid.UUID{a, b, c, empty}
	to := time.Now().Add(time.Minute).UTC().Format(time.RFC3339)

	for _, tc := range []struct {
		name   string
		field  string
		filter map[string]interface{}
		from   string
	}{
		{"strings, booleans and numbers under one key", "v", nil, "now-1h"},
		{"numeric range", "n", nil, "now-1h"},
		{"absent field", "nope", nil, "now-1h"},
		{"with a filter", "v", map[string]interface{}{"n": 8}, "now-1h"},
		{"window wider than 30 days is clamped", "v", nil, "2001-01-01T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.GetScopedMetadataFacets(ctx, port.ScopedFacetQuery{
				TriggerIDs: ids, Field: tc.field, From: tc.from, To: to, Filter: tc.filter, Limit: port.MaxStatsBucketsPerTrigger,
			})
			require.NoError(t, err)

			var total, present int64
			var lo, hi *float64
			counts := map[string]int64{}
			for _, id := range ids {
				one, err := repo.GetMetadataFacets(ctx, port.FacetQuery{
					TriggerID: id, Field: tc.field, From: tc.from, To: to, Filter: tc.filter, Limit: service.MaxFacetLimit,
				})
				require.NoError(t, err)
				total += one.TotalEvents
				present += one.Present
				if one.Min != nil && (lo == nil || *one.Min < *lo) {
					lo = one.Min
				}
				if one.Max != nil && (hi == nil || *one.Max > *hi) {
					hi = one.Max
				}
				for _, v := range one.Top {
					counts[string(v.Value)] += v.Count
				}
			}

			assert.Equal(t, total, got.TotalEvents)
			assert.Equal(t, present, got.Present)
			assert.Equal(t, lo, got.Min)
			assert.Equal(t, hi, got.Max)
			gotCounts := map[string]int64{}
			for _, v := range got.Top {
				gotCounts[string(v.Value)] = v.Count
			}
			assert.Equal(t, counts, gotCounts, "exact sums per value over the scope")
		})
	}

	t.Run("a top that is not any trigger's first", func(t *testing.T) {
		got, err := repo.GetScopedMetadataFacets(ctx, port.ScopedFacetQuery{TriggerIDs: ids, Field: "v", From: "now-1h", To: to, Limit: 1})
		require.NoError(t, err)
		require.Len(t, got.Top, 1)
		assert.Equal(t, `"y"`, string(got.Top[0].Value))
		assert.Equal(t, int64(27), got.Top[0].Count)
	})

	t.Run("limit 0 skips the top values", func(t *testing.T) {
		got, err := repo.GetScopedMetadataFacets(ctx, port.ScopedFacetQuery{TriggerIDs: ids, Field: "n", From: "now-1h", To: to, Limit: 0})
		require.NoError(t, err)
		assert.Empty(t, got.Top)
		assert.NotNil(t, got.Top)
		require.NotNil(t, got.Min)
		assert.Equal(t, -2.5, *got.Min)
		assert.Equal(t, 8.0, *got.Max)
	})

	t.Run("a trigger outside the list is never read", func(t *testing.T) {
		got, err := repo.GetScopedMetadataFacets(ctx, port.ScopedFacetQuery{TriggerIDs: []uuid.UUID{empty}, Field: "v", From: "now-1h", To: to, Limit: 5})
		require.NoError(t, err)
		assert.Zero(t, got.TotalEvents)
		assert.Empty(t, got.Top)
	})
}

func TestEventRepository_GetScopedMetadataSchema_IsTheUnionOfPerTriggerSchemas(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec207schema")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	one, two, chatty, quiet, empty, stale := mk("one"), mk("two"), mk("chatty"), mk("quiet"), mk("empty"), mk("stale")

	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{
		// conflict inside one trigger: boolean < string
		scopedMetaEvent(one, time.Minute, `{"mix":"s","only_one":1}`),
		scopedMetaEvent(one, 2*time.Minute, `{"mix":true}`),
		// conflict across triggers: number < string
		scopedMetaEvent(one, time.Minute, `{"cross":"s"}`),
		scopedMetaEvent(two, time.Minute, `{"cross":3,"only_two":[1],"nul":null,"obj":{"a":1}}`),
		scopedMetaEvent(quiet, time.Hour, `{"quiet":1}`),
		// older than the 30 days of the sample
		scopedMetaEvent(stale, 40*24*time.Hour, `{"stale":1}`),
	}))
	// chatty: 1200 events, only the 1000 most recent are sampled
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT now() - interval '1 minute' - g * interval '1 second', $1,
		       CASE WHEN g <= 1000 THEN '{"recent":1}'::jsonb ELSE '{"beyond_sample":1}'::jsonb END,
		       now() + interval '60 days'
		FROM generate_series(1, 1200) g`, chatty)
	require.NoError(t, err)

	since := time.Now().Add(-service.MaxScopedMetadataLookback).UTC().Format(time.RFC3339Nano)
	ids := []uuid.UUID{one, two, chatty, quiet, empty}

	got, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: ids, Since: since})
	require.NoError(t, err)

	// The reference: the per-trigger endpoint's schema, merged with its own type rule.
	want := map[string]string{}
	var wantSampled int64
	for _, id := range ids {
		fields, total, err := repo.GetMetadataSchema(ctx, id)
		require.NoError(t, err)
		wantSampled += min(total, port.SchemaSamplePerTrigger)
		for _, f := range fields {
			if cur, ok := want[f.Key]; !ok || f.Type < cur {
				want[f.Key] = f.Type
			}
		}
	}
	gotMap := map[string]string{}
	for _, f := range got.Fields {
		gotMap[f.Key] = f.Type
	}
	assert.Equal(t, want, gotMap)
	assert.Equal(t, wantSampled, got.SampledEvents)

	assert.Equal(t, "boolean", gotMap["mix"], "type conflict inside a trigger: smallest type")
	assert.Equal(t, "number", gotMap["cross"], "type conflict across triggers: same rule")
	assert.Equal(t, "array", gotMap["only_two"])
	assert.Equal(t, "null", gotMap["nul"])
	assert.Equal(t, "object", gotMap["obj"])
	assert.Contains(t, gotMap, "quiet", "a chatty trigger does not crowd out a quiet one")
	assert.NotContains(t, gotMap, "beyond_sample", "only the most recent events of a trigger are sampled")
	assert.True(t, sort.SliceIsSorted(got.Fields, func(i, j int) bool { return got.Fields[i].Key < got.Fields[j].Key }), "fields sorted by key")

	t.Run("events older than the window are not sampled", func(t *testing.T) {
		res, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{stale}, Since: since})
		require.NoError(t, err)
		assert.Empty(t, res.Fields)
		assert.Zero(t, res.SampledEvents)
		assert.NotNil(t, res.Fields)
	})

	t.Run("no events at all", func(t *testing.T) {
		res, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{empty}, Since: since})
		require.NoError(t, err)
		assert.Empty(t, res.Fields)
		assert.Zero(t, res.SampledEvents)
	})
}

type scopedMetaStack struct {
	meta  *service.ScopedMetadataService
	count *queryCounter
}

// newScopedMetaStack builds GET /events/schema and /events/facets's service on
// real repositories over a pool that counts every statement.
func newScopedMetaStack(t *testing.T, db *testhelpers.TestDB) *scopedMetaStack {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(db.DSN)
	require.NoError(t, err)
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	traced := &postgres.DB{Pool: pool}
	resolver := service.NewScopeResolver(postgres.NewTriggerRepository(traced), postgres.NewTriggerAccessRepository(traced),
		postgres.NewTenantMemberRepository(traced), postgres.NewGroupRepository(traced))
	return &scopedMetaStack{meta: service.NewScopedMetadataService(resolver, postgres.NewEventRepository(traced)), count: counter}
}

// Resolution included, a call costs the same number of SQL statements for a
// scope of 3 triggers and for a scope of 30.
func TestScopedMetadata_QueryCountDoesNotGrowWithTheScope(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	stack := newScopedMetaStack(t, db)

	type world struct {
		me    *domain.Account
		org   *domain.Tenant
		group *domain.Group
		all   []uuid.UUID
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
		var evs []*domain.Event
		add := func(id uuid.UUID) {
			w.all = append(w.all, id)
			evs = append(evs, scopedMetaEvent(id, time.Minute, `{"_source_ip":"1.1.1.1","page":"/a"}`))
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
	calls := map[string]func(w world, spec service.ScopeSpec){
		"schema": func(w world, spec service.ScopeSpec) {
			res, err := stack.meta.GetScopedSchema(ctx, accountSubject(w.me.ID), spec)
			require.NoError(t, err)
			assert.Equal(t, map[string]bool{"_source_ip": true, "page": true}, fieldKeys(res.Fields))
		},
		"facets": func(w world, spec service.ScopeSpec) {
			res, err := stack.meta.GetScopedFacets(ctx, accountSubject(w.me.ID), spec, "page", "now-3h", "now", nil, nil)
			require.NoError(t, err)
			require.Len(t, res.Result.Top, 1)
			assert.NotZero(t, res.Result.TotalEvents)
		},
		"facets on a _ field (schema check first)": func(w world, spec service.ScopeSpec) {
			res, err := stack.meta.GetScopedFacets(ctx, accountSubject(w.me.ID), spec, "_source_ip", "now-3h", "now", nil, nil)
			require.NoError(t, err)
			require.Len(t, res.Result.Top, 1)
		},
	}

	smallForms, largeForms := forms(small), forms(large)
	for callName, call := range calls {
		for name := range smallForms {
			t.Run(callName+" "+name, func(t *testing.T) {
				measure := func(w world, spec service.ScopeSpec) int64 {
					before := stack.count.n.Load()
					call(w, spec)
					return stack.count.n.Load() - before
				}
				a, b := measure(small, smallForms[name]), measure(large, largeForms[name])
				t.Logf("%s %s: %d statements for the small scope, %d for the large one", callName, name, a, b)
				assert.Equal(t, a, b, "statements per call must not depend on the number of triggers")
				assert.LessOrEqual(t, b, int64(7))
			})
		}
	}
}

func fieldKeys(fields []port.MetadataField) map[string]bool {
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		out[f.Key] = true
	}
	return out
}
