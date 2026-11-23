//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// Exact pane figures over a scope of triggers (BEC-229): the breakdown of one SQL
// statement equals a naive count of the same events, the whole path on real
// repositories reports skipped triggers and hides server-generated keys from a
// public-only reader, and the number of statements does not grow with the scope.

type breakdownFixture struct {
	trigger uuid.UUID
	at      time.Time
	meta    map[string]interface{}
}

func (f breakdownFixture) value(axis, tz string) (string, bool) {
	loc, _ := time.LoadLocation(tz)
	switch axis {
	case port.BreakdownHour:
		return strconv.Itoa(f.at.In(loc).Hour()), true
	case port.BreakdownWeekday:
		return strconv.Itoa((int(f.at.In(loc).Weekday())+6)%7 + 1), true
	}
	switch v := f.meta[axis].(type) {
	case string:
		return v, v != ""
	case float64, bool:
		return fmt.Sprint(v), true
	}
	return "", false
}

// naiveBreakdown is the reference: count the fixtures the way the endpoint is
// specified, then cut to the limit.
func naiveBreakdown(fixtures []breakdownFixture, q port.ScopedBreakdownQuery) ([]port.BreakdownBucket, int64) {
	counts := map[string]int64{}
	var total int64
	for _, f := range fixtures {
		if key, ok := f.value(q.Dimension, q.Timezone); ok {
			counts[key]++
			total++
		}
	}
	return rank(counts, q.Dimension, q.Limit), total
}

func rank(counts map[string]int64, axis string, limit int) []port.BreakdownBucket {
	out := make([]port.BreakdownBucket, 0, len(counts))
	for k, n := range counts {
		out = append(out, port.BreakdownBucket{Key: k, Count: n})
	}
	builtin := axis == port.BreakdownHour || axis == port.BreakdownWeekday
	sort.Slice(out, func(i, j int) bool {
		if builtin {
			a, _ := strconv.Atoi(out[i].Key)
			b, _ := strconv.Atoi(out[j].Key)
			return a < b
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if !builtin && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func TestEventRepository_GetScopedBreakdown_EqualsANaiveCountOfTheScope(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec229repo")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	a, b, c, outside := mk("a"), mk("b"), mk("c"), mk("outside")

	rng := rand.New(rand.NewSource(229))
	pages := []string{"/home", "/home", "/home", "/pricing", "/pricing", "/docs", "/blog", "/about"}
	countries := []string{"FR", "FR", "FR", "US", "US", "DE", "JP"}
	now := time.Now()
	var fixtures []breakdownFixture
	var evs []*domain.Event
	add := func(id uuid.UUID, at time.Time, meta map[string]interface{}, inScope bool) {
		raw, err := json.Marshal(meta)
		require.NoError(t, err)
		evs = append(evs, &domain.Event{Time: at, TriggerID: id, Metadata: raw, ExpiresAt: now.Add(60 * 24 * time.Hour)})
		if inScope {
			fixtures = append(fixtures, breakdownFixture{trigger: id, at: at, meta: meta})
		}
	}
	for i := 0; i < 600; i++ {
		id := []uuid.UUID{a, b, c}[rng.Intn(3)]
		at := now.Add(-time.Duration(rng.Intn(5*24*60)) * time.Minute)
		meta := map[string]interface{}{"page": pages[rng.Intn(len(pages))], "_geo_country": countries[rng.Intn(len(countries))]}
		switch rng.Intn(12) {
		case 0:
			delete(meta, "page")
		case 1:
			meta["page"] = ""
		case 2:
			meta["page"] = map[string]interface{}{"nested": 1}
		case 3:
			meta["page"] = float64(rng.Intn(3))
		case 4:
			meta["page"] = true
		case 5:
			delete(meta, "_geo_country")
		}
		add(id, at, meta, true)
	}
	for i := 0; i < 100; i++ { // another trigger, never in the scope
		add(outside, now.Add(-time.Duration(rng.Intn(60))*time.Minute), map[string]interface{}{"page": "/outside"}, false)
	}
	for i := 0; i < 20; i++ { // older than the 30 days
		add(a, now.Add(-40*24*time.Hour), map[string]interface{}{"page": "/old"}, false)
	}
	require.NoError(t, repo.BulkInsert(ctx, evs))

	ids := []uuid.UUID{a, b, c}
	base := port.ScopedBreakdownQuery{TriggerIDs: ids, From: "now-720h", To: now.Add(time.Minute).UTC().Format(time.RFC3339), Timezone: "UTC", Limit: 3}

	for _, tc := range []struct{ name, dim, tz string }{
		{"metadata key, top 3", "page", "UTC"},
		{"server-generated key", "_geo_country", "UTC"},
		{"hour in UTC", port.BreakdownHour, "UTC"},
		{"hour in Asia/Tokyo", port.BreakdownHour, "Asia/Tokyo"},
		{"weekday in America/Los_Angeles", port.BreakdownWeekday, "America/Los_Angeles"},
		{"absent key", "nope", "UTC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := base
			q.Dimension, q.Timezone = tc.dim, tc.tz
			got, err := repo.GetScopedBreakdown(ctx, q)
			require.NoError(t, err)
			want, wantTotal := naiveBreakdown(fixtures, q)
			assert.Equal(t, wantTotal, got.Total, "total = every event of the scope carrying the dimension")
			assert.Equal(t, want, got.Buckets)
			assert.NotNil(t, got.Buckets)
		})
	}

	t.Run("total is the sum of the per-trigger totals", func(t *testing.T) {
		var sum int64
		for _, id := range ids {
			q := base
			q.TriggerIDs, q.Dimension = []uuid.UUID{id}, "page"
			q.Limit = service.MaxBreakdownLimit
			one, err := repo.GetScopedBreakdown(ctx, q)
			require.NoError(t, err)
			sum += one.Total
		}
		q := base
		q.Dimension = "page"
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.Equal(t, sum, got.Total)
	})

	t.Run("a filter narrows every count", func(t *testing.T) {
		q := base
		q.Dimension, q.Filter = port.BreakdownHour, map[string]interface{}{"page": "/home"}
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		var want int64
		for _, f := range fixtures {
			if f.meta["page"] == "/home" {
				want++
			}
		}
		assert.Equal(t, want, got.Total)
	})

	t.Run("pairs: weekday x hour is the punchcard", func(t *testing.T) {
		q := base
		q.Dimension, q.Cross, q.Timezone = port.BreakdownWeekday, port.BreakdownHour, "Europe/Paris"
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		want := map[[2]string]int64{}
		for _, f := range fixtures {
			d, _ := f.value(q.Dimension, q.Timezone)
			h, _ := f.value(q.Cross, q.Timezone)
			want[[2]string{d, h}]++
		}
		have := map[[2]string]int64{}
		for _, p := range got.Pairs {
			require.NotNil(t, p.CrossKey, "a builtin axis is never cut")
			have[[2]string{p.Key, *p.CrossKey}] += p.Count
		}
		assert.Equal(t, want, have)
	})

	t.Run("pairs: values beyond the cross limit are gathered, sums stay exact", func(t *testing.T) {
		q := base
		q.Dimension, q.Cross, q.Limit = "page", "_geo_country", 2
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)

		both := map[string]map[string]int64{}
		for _, f := range fixtures {
			d, okD := f.value("page", "UTC")
			x, okX := f.value("_geo_country", "UTC")
			if okD && okX {
				if both[d] == nil {
					both[d] = map[string]int64{}
				}
				both[d][x]++
			}
		}
		dimCounts, crossCounts := map[string]int64{}, map[string]int64{}
		for d, row := range both {
			for x, n := range row {
				dimCounts[d] += n
				crossCounts[x] += n
			}
		}
		topD, topC := map[string]bool{}, map[string]bool{}
		for _, v := range rank(dimCounts, "page", 2) {
			topD[v.Key] = true
		}
		for _, v := range rank(crossCounts, "_geo_country", 2) {
			topC[v.Key] = true
		}

		want := map[[2]string]int64{}
		for d, row := range both {
			if !topD[d] {
				continue
			}
			for x, n := range row {
				key := [2]string{d, "\x00other"}
				if topC[x] {
					key[1] = x
				}
				want[key] += n
			}
		}
		have := map[[2]string]int64{}
		for _, p := range got.Pairs {
			x := "\x00other"
			if p.CrossKey != nil {
				x = *p.CrossKey
			}
			have[[2]string{p.Key, x}] += p.Count
		}
		assert.Equal(t, want, have)
		assert.NotEmpty(t, have)
	})

	t.Run("no trigger, no query", func(t *testing.T) {
		q := base
		q.TriggerIDs, q.Dimension = nil, "page"
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.Empty(t, got.Buckets)
		assert.Zero(t, got.Total)
	})
}

// The whole path: a group of two triggers is the sum of the triggers, an
// unauthorised trigger is skipped and reported, a trigger read through its public
// visibility alone never leaks a "_" key, and a call costs as many statements for
// 3 triggers as for 30.
func TestScopedBreakdown_ServicePath(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	stack := newScopedMetaStack(t, db)

	me := newIntegrationAccount(t, accountRepo, "bec229-me")
	other := newIntegrationAccount(t, accountRepo, "bec229-other")
	org := domain.NewTenant(me.ID, "bec229-org", "bec229-org", nil)
	require.NoError(t, tenantRepo.Create(ctx, org))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(org.ID, me.ID, domain.TenantRoleViewer, nil)))
	group := domain.NewTenantGroup(org.ID, "bec229-group", "#aabbcc", "i")
	require.NoError(t, groupRepo.Create(ctx, group))

	inGroup := func(name string) uuid.UUID {
		tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, org.ID, uuid.Nil, me.ID, name, domain.VisibilityPrivate)
		tr.GroupID = &group.ID
		require.NoError(t, triggerRepo.Update(ctx, tr))
		return tr.ID
	}
	g1, g2 := inGroup("g1"), inGroup("g2")
	private := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, "private", domain.VisibilityPrivate).ID
	public := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, "public", domain.VisibilityPublic).ID

	var evs []*domain.Event
	add := func(id uuid.UUID, n int, meta string) {
		for i := 0; i < n; i++ {
			evs = append(evs, scopedMetaEvent(id, time.Minute, meta))
		}
	}
	add(g1, 10, `{"page":"/a","_geo_country":"FR"}`)
	add(g1, 4, `{"page":"/b","_geo_country":"US"}`)
	add(g2, 7, `{"page":"/a","_geo_country":"FR"}`)
	add(g2, 5, `{"page":"/c","_geo_country":"FR"}`)
	add(private, 50, `{"page":"/a","_geo_country":"FR"}`)
	add(public, 6, `{"page":"/a","_geo_country":"FR","_source_ip":"203.0.113.7"}`)
	require.NoError(t, eventRepo.BulkInsert(ctx, evs))

	subject := accountSubject(me.ID)
	counts := func(b *service.ScopedBreakdown) map[string]int64 {
		out := map[string]int64{}
		for _, v := range b.Result.Buckets {
			out[v.Key] = v.Count
		}
		return out
	}

	t.Run("group totals are the sum of its triggers", func(t *testing.T) {
		got, err := stack.meta.GetScopedBreakdown(ctx, subject, service.ScopeSpec{GroupID: &group.ID}, "page", "", "", "", "now-1h", "now", nil, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"/a": 17, "/b": 4, "/c": 5}, counts(got))
		assert.Equal(t, int64(26), got.Result.Total)
		assert.Empty(t, got.SkippedTriggerIDs)

		var sum int64
		for _, id := range []uuid.UUID{g1, g2} {
			one, err := stack.meta.GetScopedBreakdown(ctx, subject, service.ScopeSpec{TriggerIDs: []uuid.UUID{id}}, "page", "", "", "", "now-1h", "now", nil, nil)
			require.NoError(t, err)
			sum += one.Result.Total
		}
		assert.Equal(t, got.Result.Total, sum)
	})

	t.Run("@country on a group the caller owns", func(t *testing.T) {
		got, err := stack.meta.GetScopedBreakdown(ctx, subject, service.ScopeSpec{GroupID: &group.ID}, service.CountryDimension, "", "", "", "now-1h", "now", nil, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"FR": 22, "US": 4}, counts(got))
	})

	t.Run("an unauthorised trigger is skipped, reported and not counted", func(t *testing.T) {
		got, err := stack.meta.GetScopedBreakdown(ctx, subject, service.ScopeSpec{TriggerIDs: []uuid.UUID{g1, g2, private}}, "page", "", "", "", "now-1h", "now", nil, nil)
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{private}, got.SkippedTriggerIDs)
		assert.Equal(t, int64(26), got.Result.Total)
		assert.Equal(t, int64(17), counts(got)["/a"], "the private trigger's 50 events are not in")
	})

	t.Run("a public-only trigger exposes no _ key", func(t *testing.T) {
		scope := service.ScopeSpec{TriggerIDs: []uuid.UUID{g1, public}}
		for _, dim := range []string{"_source_ip", "_geo_country", service.CountryDimension} {
			_, err := stack.meta.GetScopedBreakdown(ctx, subject, scope, dim, "", "", "", "now-1h", "now", nil, nil)
			assert.ErrorIs(t, err, service.ErrInvalidFacetField, dim)
		}
		_, err := stack.meta.GetScopedBreakdown(ctx, subject, scope, "page", port.BreakdownHour, "", "", "now-1h", "now", nil, nil)
		require.NoError(t, err)
		_, err = stack.meta.GetScopedBreakdown(ctx, subject, scope, "page", "_source_ip", "", "", "now-1h", "now", nil, nil)
		assert.ErrorIs(t, err, service.ErrInvalidFacetField)
		_, err = stack.meta.GetScopedBreakdown(ctx, subject, scope, "page", "", "", "", "now-1h", "now", map[string]interface{}{"_geo_country": "FR"}, nil)
		assert.ErrorIs(t, err, service.ErrReservedMetadataFilter)

		got, err := stack.meta.GetScopedBreakdown(ctx, subject, scope, "page", "", "", "", "now-1h", "now", nil, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"/a": 16, "/b": 4}, counts(got), "the public trigger counts on user keys")
	})

	t.Run("an invalid timezone is refused", func(t *testing.T) {
		_, err := stack.meta.GetScopedBreakdown(ctx, subject, service.ScopeSpec{GroupID: &group.ID}, "hour", "", "Nowhere/Land", "", "now-1h", "now", nil, nil)
		assert.ErrorIs(t, err, service.ErrInvalidTimezone)
	})

	t.Run("statements per call do not depend on the number of triggers", func(t *testing.T) {
		const filler = 30
		var big []uuid.UUID
		var more []*domain.Event
		for i := 0; i < filler; i++ {
			id := inGroup(fmt.Sprintf("filler%d", i))
			big = append(big, id)
			more = append(more, scopedMetaEvent(id, time.Minute, `{"page":"/a","_geo_country":"FR"}`))
		}
		require.NoError(t, eventRepo.BulkInsert(ctx, more))

		measure := func(spec service.ScopeSpec, dim, cross string) int64 {
			before := stack.count.n.Load()
			_, err := stack.meta.GetScopedBreakdown(ctx, subject, spec, dim, cross, "UTC", "", "now-1h", "now", nil, nil)
			require.NoError(t, err)
			return stack.count.n.Load() - before
		}
		for _, axes := range [][2]string{{"page", ""}, {"hour", "weekday"}, {"page", "_geo_country"}} {
			small := measure(service.ScopeSpec{TriggerIDs: []uuid.UUID{g1, g2}}, axes[0], axes[1])
			large := measure(service.ScopeSpec{TriggerIDs: big}, axes[0], axes[1])
			t.Logf("%v: %d statements for 2 triggers, %d for %d", axes, small, large, filler)
			assert.Equal(t, small, large)
			assert.LessOrEqual(t, large, int64(7))
		}
	})
}
