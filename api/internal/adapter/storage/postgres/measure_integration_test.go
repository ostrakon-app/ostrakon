//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-312: sum a numeric metadata key per period (stats) and per value (breakdown).
// The reference is a naive sum over the same events; only JSON numbers count.

func TestEventRepository_SumMeasure(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec312repo")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	turn, other := mk("cc-turn-end"), mk("other")

	rng := rand.New(rand.NewSource(312))
	tickets := []string{"BEC-1", "BEC-1", "BEC-2", "BEC-3"}
	sessions := []string{"s1", "s2"}
	now := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	type fixture struct {
		at     time.Time
		ticket string
		sess   string
		cost   float64
	}
	var counted []fixture
	var evs []*domain.Event
	add := func(id uuid.UUID, at time.Time, meta map[string]interface{}) {
		raw, err := json.Marshal(meta)
		require.NoError(t, err)
		evs = append(evs, &domain.Event{Time: at, TriggerID: id, Metadata: raw, ExpiresAt: now.Add(60 * 24 * time.Hour)})
	}
	for i := 0; i < 400; i++ {
		f := fixture{
			at:     now.Add(-time.Duration(rng.Intn(5*24*60)) * time.Minute),
			ticket: tickets[rng.Intn(len(tickets))],
			sess:   sessions[rng.Intn(len(sessions))],
			cost:   float64(rng.Intn(40)) / 4, // exact in float64
		}
		meta := map[string]interface{}{"ticket": f.ticket, "team_session": f.sess, "cost_usd": f.cost}
		switch rng.Intn(10) {
		case 0:
			delete(meta, "cost_usd")
		case 1:
			meta["cost_usd"] = "9.5" // a string is not a number
		case 2:
			meta["cost_usd"] = nil
		case 3:
			meta["cost_usd"] = true
		case 4:
			meta["cost_usd"] = map[string]interface{}{"n": 1}
		default:
			counted = append(counted, f)
		}
		add(turn, f.at, meta)
	}
	for i := 0; i < 50; i++ { // another trigger, never read
		add(other, now.Add(-time.Duration(rng.Intn(60))*time.Minute), map[string]interface{}{"ticket": "BEC-1", "cost_usd": 100})
	}
	require.NoError(t, repo.BulkInsert(ctx, evs))

	to := now.Add(4 * time.Hour).Format(time.RFC3339)
	base := port.ScopedBreakdownQuery{TriggerIDs: []uuid.UUID{turn}, From: "now-720h", To: to, Timezone: "UTC", Limit: 10, SumKey: "cost_usd"}

	sums := func(key func(fixture) string) (map[string]float64, map[string]int64, float64, int64) {
		v, n := map[string]float64{}, map[string]int64{}
		var tv float64
		var tn int64
		for _, f := range counted {
			v[key(f)] += f.cost
			n[key(f)]++
			tv += f.cost
			tn++
		}
		return v, n, tv, tn
	}

	t.Run("per ticket", func(t *testing.T) {
		q := base
		q.Dimension = "ticket"
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		wantV, wantN, wantTV, wantTN := sums(func(f fixture) string { return f.ticket })
		require.NotNil(t, got.TotalValue)
		assert.Equal(t, wantTV, *got.TotalValue)
		assert.Equal(t, wantTN, got.Total)
		require.Len(t, got.Buckets, len(wantV))
		for i, b := range got.Buckets {
			require.NotNil(t, b.Value)
			assert.Equal(t, wantV[b.Key], *b.Value, b.Key)
			assert.Equal(t, wantN[b.Key], b.Count, b.Key)
			if i > 0 {
				assert.GreaterOrEqual(t, *got.Buckets[i-1].Value, *b.Value, "ranked by descending sum")
			}
		}
	})

	t.Run("hour reads raw events, not the hourly aggregate", func(t *testing.T) {
		q := base
		q.Dimension = port.BreakdownHour
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		var sum float64
		for _, b := range got.Buckets {
			require.NotNil(t, b.Value)
			sum += *b.Value
		}
		_, _, wantTV, _ := sums(func(f fixture) string { return "" })
		assert.Equal(t, wantTV, sum)
		require.NotNil(t, got.TotalValue)
		assert.Equal(t, wantTV, *got.TotalValue)
		keys := make([]int, 0, len(got.Buckets))
		for _, b := range got.Buckets {
			var h int
			require.NoError(t, json.Unmarshal([]byte(b.Key), &h))
			keys = append(keys, h)
		}
		assert.True(t, sort.IntsAreSorted(keys), "natural hour order")
	})

	t.Run("pairs ticket x team_session", func(t *testing.T) {
		q := base
		q.Dimension, q.Cross = "ticket", "team_session"
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		want := map[[2]string]float64{}
		for _, f := range counted {
			want[[2]string{f.ticket, f.sess}] += f.cost
		}
		require.Len(t, got.Pairs, len(want))
		for _, p := range got.Pairs {
			require.NotNil(t, p.CrossKey)
			require.NotNil(t, p.Value)
			assert.Equal(t, want[[2]string{p.Key, *p.CrossKey}], *p.Value, p.Key+"/"+*p.CrossKey)
		}
	})

	t.Run("a filter narrows the sum", func(t *testing.T) {
		q := base
		q.Dimension, q.Filter = "ticket", map[string]interface{}{"team_session": "s1"}
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		var want float64
		for _, f := range counted {
			if f.sess == "s1" {
				want += f.cost
			}
		}
		require.NotNil(t, got.TotalValue)
		assert.Equal(t, want, *got.TotalValue)
	})

	t.Run("a key no event carries sums nothing, even a hostile one", func(t *testing.T) {
		for _, key := range []string{"nope", "cost_usd') OR 1=1; --", `a"b`, "ticket"} {
			q := base
			q.Dimension, q.SumKey = "ticket", key
			got, err := repo.GetScopedBreakdown(ctx, q)
			require.NoError(t, err, key)
			assert.Empty(t, got.Buckets, key)
			assert.Equal(t, int64(0), got.Total, key)
			require.NotNil(t, got.TotalValue, key)
			assert.Equal(t, 0.0, *got.TotalValue, key)
		}
	})

	t.Run("count is untouched", func(t *testing.T) {
		q := base
		q.Dimension, q.SumKey = "ticket", ""
		got, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		assert.Nil(t, got.TotalValue)
		for _, b := range got.Buckets {
			assert.Nil(t, b.Value)
		}
	})

	t.Run("stats sum per bucket", func(t *testing.T) {
		got, err := repo.GetStats(ctx, port.StatsQuery{TriggerID: turn, From: "now-720h", To: to, Interval: "1d", SumKey: "cost_usd"})
		require.NoError(t, err)
		_, _, wantTV, wantTN := sums(func(f fixture) string { return "" })
		require.NotNil(t, got.TotalValue)
		assert.Equal(t, wantTV, *got.TotalValue)
		assert.Equal(t, wantTN, got.Total)
		var sum float64
		for _, b := range got.Buckets {
			require.NotNil(t, b.Value)
			sum += *b.Value
		}
		assert.Equal(t, wantTV, sum)

		filtered, err := repo.GetStats(ctx, port.StatsQuery{TriggerID: turn, From: "now-720h", To: to, Interval: "1d", SumKey: "cost_usd", Filter: map[string]interface{}{"ticket": "BEC-2"}})
		require.NoError(t, err)
		var want float64
		for _, f := range counted {
			if f.ticket == "BEC-2" {
				want += f.cost
			}
		}
		require.NotNil(t, filtered.TotalValue)
		assert.Equal(t, want, *filtered.TotalValue)

		count, err := repo.GetStats(ctx, port.StatsQuery{TriggerID: turn, From: "now-720h", To: to, Interval: "1d"})
		require.NoError(t, err)
		assert.Nil(t, count.TotalValue)
		assert.Equal(t, int64(400), count.Total, "count still counts every event")
	})
}
