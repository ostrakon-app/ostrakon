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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-206 reproduction, now the acceptance test of BEC-202. With the former
// time-only cursor, every event sharing the cursor instant but not served yet
// was skipped. The (time, id) cursor must serve each event exactly once, in the
// exact global (time, id) order, within one trigger and across triggers.

func tieEvent(trigger uuid.UUID, at time.Time, label string) *domain.Event {
	return &domain.Event{
		Time:      at,
		TriggerID: trigger,
		Metadata:  json.RawMessage(fmt.Sprintf(`{"label":%q}`, label)),
		ExpiresAt: at.Add(24 * time.Hour),
	}
}

func labelOf(t *testing.T, e *domain.Event) string {
	t.Helper()
	var m struct {
		Label string `json:"label"`
	}
	require.NoError(t, json.Unmarshal(e.Metadata, &m))
	return m.Label
}

// pageAll drains GetEvents with the repository's own cursor and returns the
// labels in served order.
func pageAll(t *testing.T, repo *postgres.EventRepository, q port.EventsQuery) []string {
	t.Helper()
	var served []string
	for i := 0; i < 100; i++ {
		res, err := repo.GetEvents(context.Background(), q)
		require.NoError(t, err)
		for _, e := range res.Events {
			served = append(served, labelOf(t, e))
		}
		if !res.HasMore {
			return served
		}
		q.Cursor = res.NextCursor
	}
	t.Fatal("paging did not terminate")
	return nil
}

// globalOrder is the reference: every label of the triggers in (time, id) order.
func globalOrder(t *testing.T, db *testhelpers.TestDB, ids []uuid.UUID, order string) []string {
	t.Helper()
	rows, err := db.Pool.Query(context.Background(),
		`SELECT metadata->>'label' FROM events WHERE trigger_id = ANY($1) ORDER BY time `+order+`, id `+order, ids)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		require.NoError(t, rows.Scan(&l))
		out = append(out, l)
	}
	require.NoError(t, rows.Err())
	return out
}

func diffLabels(want, got []string) (lost, dup []string) {
	count := map[string]int{}
	for _, g := range got {
		count[g]++
	}
	for _, w := range want {
		if count[w] == 0 {
			lost = append(lost, w)
		}
	}
	for l, c := range count {
		if c > 1 {
			dup = append(dup, l)
		}
	}
	sort.Strings(lost)
	sort.Strings(dup)
	return lost, dup
}

type cursorFixture struct {
	db         *testhelpers.TestDB
	repo       *postgres.EventRepository
	trA        *domain.Trigger
	all        []uuid.UUID
	tie, older time.Time
	wantA      []string
	wantAll    []string
}

func newCursorFixture(t *testing.T) *cursorFixture {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "bec202")
	mk := func(name string) *domain.Trigger {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate)
	}
	trA, trB, trC := mk("bec202-a"), mk("bec202-b"), mk("bec202-c")

	f := &cursorFixture{db: db, repo: repo, trA: trA, all: []uuid.UUID{trA.ID, trB.ID, trC.ID}}
	f.tie = time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	f.older = f.tie.Add(-time.Minute)

	// Trigger A: 7 events at the same instant + 2 older ones.
	var evs []*domain.Event
	for i := 0; i < 7; i++ {
		l := fmt.Sprintf("A-tie-%d", i)
		evs = append(evs, tieEvent(trA.ID, f.tie, l))
		f.wantA = append(f.wantA, l)
	}
	for i := 0; i < 2; i++ {
		l := fmt.Sprintf("A-old-%d", i)
		evs = append(evs, tieEvent(trA.ID, f.older.Add(-time.Duration(i)*time.Second), l))
		f.wantA = append(f.wantA, l)
	}
	f.wantAll = append(f.wantAll, f.wantA...)
	// Triggers B and C: 4 events each at the very same instant as A.
	for name, tr := range map[string]*domain.Trigger{"B": trB, "C": trC} {
		for i := 0; i < 4; i++ {
			l := fmt.Sprintf("%s-tie-%d", name, i)
			evs = append(evs, tieEvent(tr.ID, f.tie, l))
			f.wantAll = append(f.wantAll, l)
		}
	}
	require.NoError(t, repo.BulkInsert(ctx, evs))
	return f
}

func TestEventRepository_GetEvents_IdenticalTimestamps(t *testing.T) {
	f := newCursorFixture(t)

	for _, order := range []string{"desc", "asc"} {
		for _, limit := range []int{1, 3, 4} {
			t.Run(fmt.Sprintf("intra-trigger %s limit %d", order, limit), func(t *testing.T) {
				got := pageAll(t, f.repo, port.EventsQuery{
					TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: order, Limit: limit,
				})
				assert.Equal(t, globalOrder(t, f.db, f.all[:1], order), got, "exact (time, id) order, no loss, no duplicate")
			})

			t.Run(fmt.Sprintf("inter-trigger %s limit %d, trigger_id = ANY", order, limit), func(t *testing.T) {
				got := pageAll(t, f.repo, port.EventsQuery{
					TriggerIDs: f.all, From: "now-3h", To: "now", SortOrder: order, Limit: limit,
				})
				lost, dup := diffLabels(f.wantAll, got)
				assert.Empty(t, lost, "lost events")
				assert.Empty(t, dup, "duplicated events")
				assert.Equal(t, globalOrder(t, f.db, f.all, order), got, "exact (time, id) order")
			})
		}
	}
}

// A legacy time-only cursor keeps the old strict comparison for one version.
func TestEventRepository_GetEvents_LegacyTimeOnlyCursor(t *testing.T) {
	f := newCursorFixture(t)
	ctx := context.Background()

	res, err := f.repo.GetEvents(ctx, port.EventsQuery{
		TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "desc", Limit: 100,
		Cursor: &domain.EventCursor{Time: f.tie},
	})
	require.NoError(t, err)
	var got []string
	for _, e := range res.Events {
		got = append(got, labelOf(t, e))
	}
	assert.ElementsMatch(t, []string{"A-old-0", "A-old-1"}, got, "time < cursor: the tie group is skipped, as before")

	res, err = f.repo.GetEvents(ctx, port.EventsQuery{
		TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "asc", Limit: 100,
		Cursor: &domain.EventCursor{Time: f.older.Add(-time.Hour)},
	})
	require.NoError(t, err)
	assert.Len(t, res.Events, 9, "time > cursor")

	// A page served under a legacy cursor hands back a full (time, id) cursor.
	res, err = f.repo.GetEvents(ctx, port.EventsQuery{
		TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "desc", Limit: 2,
		Cursor: &domain.EventCursor{Time: f.tie.Add(time.Second)},
	})
	require.NoError(t, err)
	require.NotNil(t, res.NextCursor)
	assert.NotNil(t, res.NextCursor.ID)
}

// The metadata filter keeps working with the cursor (argument numbering).
func TestEventRepository_GetEvents_CursorWithFilter(t *testing.T) {
	f := newCursorFixture(t)
	got := pageAll(t, f.repo, port.EventsQuery{
		TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "desc", Limit: 2,
		Filter: map[string]interface{}{"label": "A-tie-3"},
	})
	assert.Equal(t, []string{"A-tie-3"}, got)
}

// An event inserted after a page was served, with a time the cursor already
// passed, does not appear in the ongoing pagination (documented limit).
func TestEventRepository_GetEvents_LateInsertBehindCursorIsNotServed(t *testing.T) {
	f := newCursorFixture(t)
	ctx := context.Background()
	q := port.EventsQuery{TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "desc", Limit: 3}

	first, err := f.repo.GetEvents(ctx, q)
	require.NoError(t, err)
	require.NotNil(t, first.NextCursor)

	// Same instant as the tie group: its id is newer, so in desc it sorts
	// BEFORE the cursor position and is not served by the next pages.
	require.NoError(t, f.repo.BulkInsert(ctx, []*domain.Event{tieEvent(f.trA.ID, f.tie, "A-late")}))

	q.Cursor = first.NextCursor
	got := pageAll(t, f.repo, q)
	assert.NotContains(t, got, "A-late")
}

func TestEventRepository_GetEvents_RefusesSchemaBelowEventIDsRollout(t *testing.T) {
	for _, tc := range []struct {
		version uint
		ready   bool
	}{
		{version: 35, ready: false}, // id exists but is nullable and not indexed
		{version: 36, ready: false}, // NOT NULL but index missing: stay refused
		{version: 37, ready: true},
	} {
		t.Run(fmt.Sprintf("migration %d", tc.version), func(t *testing.T) {
			db := testhelpers.NewTestDBAt(t, tc.version)
			repo := postgres.NewEventRepository(db.DB)
			q := port.EventsQuery{TriggerID: uuid.New(), From: "now-1h", To: "now"}

			_, err := repo.GetEvents(context.Background(), q)
			checkErr := repo.CheckEventIDsReady(context.Background())
			if tc.ready {
				require.NoError(t, err)
				require.NoError(t, checkErr)
				return
			}
			require.ErrorIs(t, err, domain.ErrEventIDsNotReady)
			require.ErrorIs(t, checkErr, domain.ErrEventIDsNotReady)
		})
	}
}

// A forced schema_migrations version cannot fake a nullable column.
func TestEventRepository_CheckEventIDsReady_ChecksTheColumn(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewEventRepository(db.DB)
	require.NoError(t, repo.CheckEventIDsReady(ctx))

	_, err := db.Pool.Exec(ctx, `ALTER TABLE events ALTER COLUMN id DROP NOT NULL`)
	require.NoError(t, err)
	require.ErrorIs(t, repo.CheckEventIDsReady(ctx), domain.ErrEventIDsNotReady)
}

// A repeated trigger id must not repeat its rows (the per-trigger probes would).
func TestEventRepository_GetEvents_DuplicateTriggerIDsAreOneTrigger(t *testing.T) {
	f := newCursorFixture(t)
	ids := []uuid.UUID{f.all[0], f.all[1], f.all[0], f.all[1], f.all[2]}

	got := pageAll(t, f.repo, port.EventsQuery{TriggerIDs: ids, From: "now-3h", To: "now", SortOrder: "desc", Limit: 5})
	assert.Equal(t, globalOrder(t, f.db, f.all, "desc"), got)
}

// A relative from is recomputed on each page and may move past the cursor: the
// cursor, not the new from, starts the window when ascending.
func TestEventRepository_GetEvents_CursorStartsTheWindow(t *testing.T) {
	f := newCursorFixture(t)
	ctx := context.Background()

	// Page 1 stops inside the old events (older than the tie instant).
	first, err := f.repo.GetEvents(ctx, port.EventsQuery{
		TriggerID: f.trA.ID, From: "now-3h", To: "now", SortOrder: "asc", Limit: 1,
	})
	require.NoError(t, err)
	require.NotNil(t, first.NextCursor)
	require.True(t, first.NextCursor.Time.Before(f.tie))

	// Page 2 asks with a from that moved past the cursor, past the tie group too.
	later := f.tie.Add(30 * time.Second).Format(time.RFC3339Nano)
	second, err := f.repo.GetEvents(ctx, port.EventsQuery{
		TriggerID: f.trA.ID, From: later, To: "now", SortOrder: "asc", Limit: 100, Cursor: first.NextCursor,
	})
	require.NoError(t, err)
	assert.Len(t, second.Events, 8, "every event after the cursor, none dropped by the moved from")
}
