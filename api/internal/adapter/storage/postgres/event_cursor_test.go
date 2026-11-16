package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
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
