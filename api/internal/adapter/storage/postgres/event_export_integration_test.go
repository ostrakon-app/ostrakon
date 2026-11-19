//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestEventRepository_ExportEvents covers BEC-93: the export streams every
// matching event in ascending order, past the 1000-row page cap of GetEvents,
// and applies the same range and metadata filter as the list.
func TestEventRepository_ExportEvents(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "export")
	trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "export", domain.VisibilityPrivate)

	base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	const total = 1500
	events := make([]*domain.Event, 0, total+1)
	for i := 0; i < total; i++ {
		kind := "a"
		if i%3 == 0 {
			kind = "b"
		}
		events = append(events, &domain.Event{
			Time:      base.Add(time.Duration(i) * time.Second),
			TriggerID: trigger.ID,
			Metadata:  json.RawMessage(`{"kind":"` + kind + `"}`),
			ExpiresAt: time.Now().Add(24 * time.Hour),
		})
	}
	// Outside the range.
	events = append(events, &domain.Event{
		Time:      base.Add(-48 * time.Hour),
		TriggerID: trigger.ID,
		Metadata:  json.RawMessage(`{"kind":"old"}`),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	})
	require.NoError(t, eventRepo.BulkInsert(ctx, events))

	collect := func(t *testing.T, q port.EventsQuery) []*domain.Event {
		t.Helper()
		var got []*domain.Event
		require.NoError(t, eventRepo.ExportEvents(ctx, q, func(e *domain.Event) error {
			got = append(got, e)
			return nil
		}))
		return got
	}

	t.Run("streams all events beyond the list page cap, ascending", func(t *testing.T) {
		got := collect(t, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now"})
		require.Len(t, got, total)
		for i := 1; i < len(got); i++ {
			assert.False(t, got[i].Time.Before(got[i-1].Time))
		}
	})

	t.Run("applies the metadata filter", func(t *testing.T) {
		got := collect(t, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now", Filter: map[string]interface{}{"kind": "b"}})
		assert.Len(t, got, total/3)
	})

	t.Run("stops when the callback errors", func(t *testing.T) {
		stop := assert.AnError
		n := 0
		err := eventRepo.ExportEvents(ctx, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now"}, func(*domain.Event) error {
			n++
			return stop
		})
		assert.ErrorIs(t, err, stop)
		assert.Equal(t, 1, n)
	})

	t.Run("a cancelled context aborts the query and the pool stays usable", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		n := 0
		err := eventRepo.ExportEvents(cctx, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now"}, func(*domain.Event) error {
			n++
			cancel()
			return nil
		})
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 1, n, "stream must stop at the first row after the cancel, buffered or not")

		_, err = db.Pool.Exec(ctx, "SELECT 1")
		assert.NoError(t, err)
		assert.Len(t, collect(t, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now"}), total)
	})

	t.Run("a cancel is seen even when the whole result is already buffered", func(t *testing.T) {
		// Two rows fit in a single read: pgx serves them without touching the
		// context, so only the repository's own check can report the cancel.
		small := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "export-small", domain.VisibilityPrivate)
		require.NoError(t, eventRepo.BulkInsert(ctx, []*domain.Event{
			{Time: base, TriggerID: small.ID, Metadata: json.RawMessage(`{}`), ExpiresAt: time.Now().Add(24 * time.Hour)},
			{Time: base.Add(time.Second), TriggerID: small.ID, Metadata: json.RawMessage(`{}`), ExpiresAt: time.Now().Add(24 * time.Hour)},
		}))
		cctx, cancel := context.WithCancel(ctx)
		n := 0
		err := eventRepo.ExportEvents(cctx, port.EventsQuery{TriggerID: small.ID, From: "now-3h", To: "now"}, func(*domain.Event) error {
			n++
			cancel()
			return nil
		})
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 1, n)
	})

	t.Run("a callback error cancels the query and releases the connection", func(t *testing.T) {
		before := db.Pool.Stat().AcquiredConns()
		err := eventRepo.ExportEvents(ctx, port.EventsQuery{TriggerID: trigger.ID, From: "now-3h", To: "now"}, func(*domain.Event) error {
			return assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.Eventually(t, func() bool { return db.Pool.Stat().AcquiredConns() <= before }, 5*time.Second, 50*time.Millisecond)
	})
}
