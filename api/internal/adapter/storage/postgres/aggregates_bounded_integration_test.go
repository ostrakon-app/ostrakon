//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BoundedTriggerIDs leaves out the old events of those triggers alone in the scoped
// facets and in every shape of the breakdown, the hourly aggregate path included.
func TestEventRepository_ScopedAggregates_BoundedTriggers(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "ost443agg")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	newTrigger := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	public, mine := newTrigger("agg-public"), newTrigger("agg-mine")

	now := time.Now().UTC().Truncate(time.Second)
	event := func(trigger uuid.UUID, age time.Duration, meta string) *domain.Event {
		return &domain.Event{Time: now.Add(-age), TriggerID: trigger, Metadata: json.RawMessage(meta), ExpiresAt: now.Add(90 * 24 * time.Hour)}
	}
	const day = 24 * time.Hour
	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{
		event(public, 40*day, `{"page":"public-old","n":1}`),
		event(public, 20*day, `{"page":"public-recent","n":2}`),
		event(mine, 40*day, `{"page":"mine-old","n":4}`),
		event(mine, 20*day, `{"page":"mine-recent","n":8}`),
	}))

	ids := []uuid.UUID{public, mine}
	// A window of 25 days starting before the bound.
	from := now.Add(-45 * day).Format(time.RFC3339)
	to := now.Add(-19 * day).Format(time.RFC3339)
	since := now.Add(-30 * day)

	t.Run("facets", func(t *testing.T) {
		query := port.ScopedFacetQuery{TriggerIDs: ids, Field: "page", From: from, To: to, Limit: 10}
		all, err := repo.GetScopedMetadataFacets(ctx, query)
		require.NoError(t, err)
		require.EqualValues(t, 4, all.TotalEvents)

		query.BoundedTriggerIDs, query.BoundedSince = []uuid.UUID{public}, since
		for _, filter := range []map[string]interface{}{nil, {"page": "public-old"}} {
			query.Filter = filter
			got, err := repo.GetScopedMetadataFacets(ctx, query)
			require.NoError(t, err)
			values := []string{}
			for _, v := range got.Top {
				values = append(values, string(v.Value))
			}
			if filter != nil {
				assert.Zero(t, got.TotalEvents)
				assert.Empty(t, values)
				continue
			}
			assert.EqualValues(t, 3, got.TotalEvents)
			assert.ElementsMatch(t, []string{`"public-recent"`, `"mine-old"`, `"mine-recent"`}, values)
		}
	})

	breakdown := func(t *testing.T, dimension, cross, sumKey string) *port.ScopedBreakdownResult {
		t.Helper()
		got, err := repo.GetScopedBreakdown(ctx, port.ScopedBreakdownQuery{
			TriggerIDs: ids, Dimension: dimension, Cross: cross, SumKey: sumKey, From: from, To: to,
			Timezone: "UTC", Limit: 10, BoundedTriggerIDs: []uuid.UUID{public}, BoundedSince: since,
		})
		require.NoError(t, err)
		return got
	}

	t.Run("breakdown by key", func(t *testing.T) {
		got := breakdown(t, "page", "", "")
		assert.EqualValues(t, 3, got.Total)
		for _, b := range got.Buckets {
			assert.NotEqual(t, "public-old", b.Key)
		}
	})
	t.Run("breakdown sum", func(t *testing.T) {
		got := breakdown(t, "page", "", "n")
		require.NotNil(t, got.TotalValue)
		assert.EqualValues(t, 14, *got.TotalValue)
	})
	t.Run("breakdown pairs", func(t *testing.T) {
		assert.Len(t, breakdown(t, "page", "n", "").Pairs, 3)
	})
	for _, axis := range []string{port.BreakdownHour, port.BreakdownWeekday} {
		t.Run("breakdown by "+axis, func(t *testing.T) {
			assert.EqualValues(t, 3, breakdown(t, axis, "", "").Total)
		})
	}
}
