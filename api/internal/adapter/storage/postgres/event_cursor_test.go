package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

func TestBuildEventsSelect_Cursor(t *testing.T) {
	ts := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	id := int64(42)
	from, to := ts.Add(-time.Hour), ts.Add(time.Hour)
	tid := uuid.New()

	tests := []struct {
		name      string
		query     port.EventsQuery
		withID    bool
		contains  []string
		forbidden []string
		wantArgs  int
	}{
		{
			name:     "no cursor",
			query:    port.EventsQuery{TriggerID: tid},
			contains: []string{"WHERE trigger_id = $1", "SELECT time, trigger_id"},
			wantArgs: 3,
		},
		{
			name:     "desc with id uses row comparison and chunk bound",
			query:    port.EventsQuery{TriggerID: tid, SortOrder: "desc", Cursor: &domain.EventCursor{Time: ts, ID: &id}},
			withID:   true,
			contains: []string{"SELECT id, time", "AND time <= $4 AND (time, id) < ($4, $5)"},
			wantArgs: 5,
		},
		{
			name:     "asc with id mirrors",
			query:    port.EventsQuery{TriggerID: tid, SortOrder: "asc", Cursor: &domain.EventCursor{Time: ts, ID: &id}},
			withID:   true,
			contains: []string{"AND time >= $4 AND (time, id) > ($4, $5)"},
			wantArgs: 5,
		},
		{
			name:      "legacy desc keeps strict time",
			query:     port.EventsQuery{TriggerID: tid, SortOrder: "desc", Cursor: &domain.EventCursor{Time: ts}},
			withID:    true,
			contains:  []string{"AND time < $4"},
			forbidden: []string{"(time, id)"},
			wantArgs:  4,
		},
		{
			name:      "legacy asc keeps strict time",
			query:     port.EventsQuery{TriggerID: tid, SortOrder: "asc", Cursor: &domain.EventCursor{Time: ts}},
			contains:  []string{"AND time > $4"},
			forbidden: []string{"(time, id)"},
			wantArgs:  4,
		},
		{
			name: "filter index follows cursor args",
			query: port.EventsQuery{TriggerID: tid, SortOrder: "desc", Cursor: &domain.EventCursor{Time: ts, ID: &id},
				Filter: map[string]interface{}{"k": "v"}},
			contains: []string{"AND metadata @> $6"},
			wantArgs: 6,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := buildEventsSelect(tt.query, from, to, tt.withID)
			require.NoError(t, err)
			flat := strings.Join(strings.Fields(sql), " ")
			for _, c := range tt.contains {
				assert.Contains(t, flat, c)
			}
			for _, f := range tt.forbidden {
				assert.NotContains(t, flat, f)
			}
			assert.Len(t, args, tt.wantArgs)
		})
	}
}

func TestBuildEventsSelect_TriggerIDsOverrideTriggerID(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	_, args, err := buildEventsSelect(port.EventsQuery{TriggerID: uuid.New(), TriggerIDs: []uuid.UUID{a, b}}, time.Now(), time.Now(), true)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{a, b}, args[0])
}

func TestBuildEventsSelect_TriggerCondition(t *testing.T) {
	a, b := uuid.New(), uuid.New()

	sql, args, err := buildEventsSelect(port.EventsQuery{TriggerIDs: []uuid.UUID{a}}, time.Now(), time.Now(), true)
	require.NoError(t, err)
	assert.Contains(t, sql, "WHERE trigger_id = $1")
	assert.Equal(t, a, args[0], "a single id is bound as a scalar")

	sql, _, err = buildEventsSelect(port.EventsQuery{TriggerIDs: []uuid.UUID{a, b}}, time.Now(), time.Now(), true)
	require.NoError(t, err)
	assert.Contains(t, sql, "WHERE trigger_id = ANY($1)")
}

func TestCursorWindow(t *testing.T) {
	base := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	from, to := base.Add(-time.Hour), base.Add(time.Hour)
	// A relative window recomputed on a later page: from has moved past the cursor.
	movedFrom, movedTo := base.Add(30*time.Minute), base.Add(2*time.Hour)
	cursor := &domain.EventCursor{Time: base}

	tests := []struct {
		name     string
		from, to time.Time
		cursor   *domain.EventCursor
		asc      bool
		wantFrom time.Time
		wantTo   time.Time
	}{
		{"no cursor keeps the window", from, to, nil, true, from, to},
		{"asc: the cursor replaces the start", movedFrom, movedTo, cursor, true, base, movedTo},
		{"desc: the cursor replaces the end", from, movedTo, cursor, false, from, base},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotFrom, gotTo := cursorWindow(tt.from, tt.to, tt.cursor, tt.asc)
			assert.True(t, tt.wantFrom.Equal(gotFrom))
			assert.True(t, tt.wantTo.Equal(gotTo))
		})
	}
}

func TestEventTriggerIDs_DropsDuplicates(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	got := eventTriggerIDs(port.EventsQuery{TriggerIDs: []uuid.UUID{a, b, a, b, a}})
	assert.Equal(t, []uuid.UUID{a, b}, got, "first occurrence order is kept")

	_, args, err := buildEventsSelect(port.EventsQuery{TriggerIDs: []uuid.UUID{a, a}}, time.Now(), time.Now(), true)
	require.NoError(t, err)
	assert.Equal(t, a, args[0], "two identical ids are one trigger")
}
