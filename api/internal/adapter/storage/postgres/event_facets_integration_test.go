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

// TestEventRepository_GetMetadataFacets covers BEC-192: the facets of a field
// are computed over every event of the range and filter, not over a page.
func TestEventRepository_GetMetadataFacets(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "facets")
	newTrigger := func(name string) *domain.Trigger {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate)
	}
	tr, other := newTrigger("facets-1"), newTrigger("facets-other")

	now := time.Now()
	event := func(triggerID uuid.UUID, age time.Duration, meta string) *domain.Event {
		return &domain.Event{Time: now.Add(-age), TriggerID: triggerID, Metadata: json.RawMessage(meta), ExpiresAt: now.Add(60 * 24 * time.Hour)}
	}

	// 134 matching events: more than any page the explorer loads.
	var events []*domain.Event
	for i := 0; i < 100; i++ {
		events = append(events, event(tr.ID, time.Minute, `{"country":"FR","page":"/home","n":5}`))
	}
	for i := 0; i < 30; i++ {
		events = append(events, event(tr.ID, time.Minute, `{"country":"US","page":"/about","n":20}`))
	}
	events = append(events,
		event(tr.ID, time.Minute, `{"country":"DE","page":"/home","n":"oops"}`), // string under a numeric key
		event(tr.ID, time.Minute, `{"country":true,"n":null}`),                  // boolean + null
		event(tr.ID, time.Minute, `{"country":{"nested":1},"n":[1]}`),           // object/array are not facet values
		event(tr.ID, time.Minute, `{"other":1}`),                                // field absent
		event(tr.ID, 40*24*time.Hour, `{"country":"JP"}`),                       // outside the 30d lookback
		event(other.ID, time.Minute, `{"country":"ZZ"}`),                        // other trigger
	)
	require.NoError(t, eventRepo.BulkInsert(ctx, events))

	query := func(field string, mut func(*port.FacetQuery)) *port.FacetResult {
		q := port.FacetQuery{TriggerID: tr.ID, Field: field, From: "now-1h", To: now.Add(time.Minute).Format(time.RFC3339), Limit: 5}
		if mut != nil {
			mut(&q)
		}
		res, err := eventRepo.GetMetadataFacets(ctx, q)
		require.NoError(t, err)
		return res
	}
	values := func(res *port.FacetResult) map[string]int64 {
		out := map[string]int64{}
		for _, v := range res.Top {
			out[string(v.Value)] = v.Count
		}
		return out
	}

	t.Run("top values, coverage and totals cover every event of the range", func(t *testing.T) {
		res := query("country", nil)
		assert.Equal(t, int64(134), res.TotalEvents)
		assert.Equal(t, int64(133), res.Present)
		require.Len(t, res.Top, 4)
		assert.Equal(t, `"FR"`, string(res.Top[0].Value))
		assert.Equal(t, int64(100), res.Top[0].Count)
		assert.Equal(t, `"US"`, string(res.Top[1].Value))
		assert.Equal(t, int64(30), res.Top[1].Count)
		// objects are not returned, the boolean keeps its JSON type
		assert.Equal(t, map[string]int64{`"FR"`: 100, `"US"`: 30, `"DE"`: 1, `true`: 1}, values(res))
		assert.Nil(t, res.Min)
		assert.Nil(t, res.Max)
	})

	t.Run("limit caps the top values", func(t *testing.T) {
		res := query("country", func(q *port.FacetQuery) { q.Limit = 2 })
		require.Len(t, res.Top, 2)
		assert.Equal(t, `"FR"`, string(res.Top[0].Value))
	})

	t.Run("limit 0 skips the top values but keeps the totals and range", func(t *testing.T) {
		res := query("n", func(q *port.FacetQuery) { q.Limit = 0 })
		assert.Empty(t, res.Top)
		assert.Equal(t, int64(134), res.TotalEvents)
		assert.Equal(t, int64(133), res.Present)
		require.NotNil(t, res.Min)
		assert.Equal(t, 5.0, *res.Min)
		assert.Equal(t, 20.0, *res.Max)
	})

	t.Run("min and max ignore non-numeric types", func(t *testing.T) {
		res := query("n", nil)
		require.NotNil(t, res.Min)
		require.NotNil(t, res.Max)
		assert.Equal(t, 5.0, *res.Min)
		assert.Equal(t, 20.0, *res.Max)
		assert.Equal(t, map[string]int64{"5": 100, "20": 30, `"oops"`: 1}, values(res))
	})

	t.Run("metadata filter narrows every figure", func(t *testing.T) {
		res := query("country", func(q *port.FacetQuery) { q.Filter = map[string]interface{}{"page": "/home"} })
		assert.Equal(t, int64(101), res.TotalEvents)
		assert.Equal(t, int64(101), res.Present)
		assert.Equal(t, map[string]int64{`"FR"`: 100, `"DE"`: 1}, values(res))

		num := query("n", func(q *port.FacetQuery) { q.Filter = map[string]interface{}{"page": "/about"} })
		require.NotNil(t, num.Min)
		assert.Equal(t, 20.0, *num.Min)
		assert.Equal(t, 20.0, *num.Max)
	})

	t.Run("the lookback is clamped to 30 days", func(t *testing.T) {
		res := query("country", func(q *port.FacetQuery) { q.From = "now-1500h"; q.To = "now" })
		assert.NotContains(t, values(res), `"JP"`)
		assert.WithinDuration(t, now.Add(-30*24*time.Hour), res.From, time.Minute)
	})

	t.Run("an unknown field yields zero coverage", func(t *testing.T) {
		res := query("missing", nil)
		assert.Equal(t, int64(134), res.TotalEvents)
		assert.Equal(t, int64(0), res.Present)
		assert.Empty(t, res.Top)
	})

	t.Run("a key is data, not SQL", func(t *testing.T) {
		res := query(`x' OR '1'='1`, nil)
		assert.Equal(t, int64(0), res.Present)
	})

	t.Run("invalid time range", func(t *testing.T) {
		_, err := eventRepo.GetMetadataFacets(ctx, port.FacetQuery{TriggerID: tr.ID, Field: "country", From: "garbage", To: "now"})
		require.ErrorIs(t, err, port.ErrInvalidTimeRange)
	})
}
