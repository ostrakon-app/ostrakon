//go:build integration

package postgres_test

import (
	"context"
	"fmt"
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

// BoundedTriggerIDs leaves out the old events of those triggers alone, on both
// multi-trigger query shapes, in both directions, filtered and behind a cursor.
func TestEventRepository_GetEvents_BoundedTriggers(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "ost443")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	now := time.Now().UTC().Truncate(time.Second)
	var ids []uuid.UUID
	var evs []*domain.Event
	for i := 0; i < 20; i++ {
		tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID,
			fmt.Sprintf("bounded-%d", i), domain.VisibilityPrivate)
		ids = append(ids, tr.ID)
		evs = append(evs,
			tieEvent(tr.ID, now.Add(-40*24*time.Hour), fmt.Sprintf("%d-old", i)),
			tieEvent(tr.ID, now.Add(-time.Hour), fmt.Sprintf("%d-recent", i)))
	}
	require.NoError(t, repo.BulkInsert(ctx, evs))

	list := func(query port.EventsQuery) []string {
		res, err := repo.GetEvents(ctx, query)
		require.NoError(t, err)
		out := []string{}
		for _, e := range res.Events {
			out = append(out, labelOf(t, e))
		}
		return out
	}

	// 1 trigger, 3 (one probe per trigger) and 20 (ANY).
	for _, n := range []int{1, 3, 20} {
		for _, sort := range []string{"asc", "desc"} {
			t.Run(fmt.Sprintf("%d triggers %s", n, sort), func(t *testing.T) {
				query := port.EventsQuery{
					TriggerID: ids[0], TriggerIDs: ids[:n], From: "now-60d", To: "now", SortOrder: sort, Limit: 100,
					BoundedTriggerIDs: ids[:1], BoundedSince: now.Add(-30 * 24 * time.Hour),
				}
				got := list(query)
				assert.Len(t, got, 2*n-1)
				assert.NotContains(t, got, "0-old")

				// A cursor behind the bound does not reach behind it.
				zero, far := int64(0), int64(1<<40)
				if sort == "asc" {
					query.Cursor = &domain.EventCursor{Time: now.Add(-90 * 24 * time.Hour), ID: &zero}
					assert.NotContains(t, list(query), "0-old")
				} else {
					query.Cursor = &domain.EventCursor{Time: now.Add(-35 * 24 * time.Hour), ID: &far}
					assert.NotContains(t, list(query), "0-old")
				}

				query.Cursor = nil
				query.Filter = map[string]interface{}{"label": "0-old"}
				assert.Empty(t, list(query))
			})
		}
	}
}
