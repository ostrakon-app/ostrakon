//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// A client cursor must not widen the scoped listing past its 30 day window: the
// repository makes the cursor the start of the window, so the service clamps it.
func TestScopedEvents_OutOfWindowCursorIsTheFirstPage(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	stack := newScopedStack(t, db)
	me := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "clamp-me")
	tr := newIntegrationTrigger(t, postgres.NewTriggerRepository(db.DB), domain.OwnerTypeAccount, me.ID, me.ID, me.ID, "clamp", domain.VisibilityPrivate)

	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, postgres.NewEventRepository(db.DB).BulkInsert(ctx, []*domain.Event{
		tieEvent(tr.ID, now.Add(-40*24*time.Hour), "outside"),
		tieEvent(tr.ID, now.Add(-20*24*time.Hour), "old"),
		tieEvent(tr.ID, now.Add(-time.Hour), "recent"),
	}))

	subject := accountSubject(me.ID)
	labels := func(sort string, cursor *domain.EventCursor) []string {
		res, err := stack.events.GetScopedEvents(ctx, subject, service.ScopeSpec{All: true}, "now-30d", "now", nil, sort, 10, cursor)
		require.NoError(t, err)
		var out []string
		for _, e := range res.Events {
			out = append(out, labelOf(t, e))
		}
		return out
	}

	ancient := &domain.EventCursor{Time: time.Time{}}
	zero := int64(0)
	ancientWithID := &domain.EventCursor{Time: time.Time{}, ID: &zero}
	assert.Equal(t, []string{"old", "recent"}, labels("asc", nil))
	assert.Equal(t, labels("asc", nil), labels("asc", ancient), "legacy ancient cursor: same as no cursor")
	assert.Equal(t, labels("asc", nil), labels("asc", ancientWithID), "0001-01-01|0: same as no cursor")

	future := &domain.EventCursor{Time: now.Add(1000 * 24 * time.Hour), ID: &zero}
	assert.Equal(t, []string{"recent", "old"}, labels("desc", nil))
	assert.Equal(t, labels("desc", nil), labels("desc", future), "far-future desc cursor: same as no cursor")

	// A legitimate cursor inside the window still pages exactly.
	inside := &domain.EventCursor{Time: now.Add(-20 * 24 * time.Hour), ID: func() *int64 { v := int64(1 << 40); return &v }()}
	assert.Equal(t, []string{"recent"}, labels("asc", inside))
}
