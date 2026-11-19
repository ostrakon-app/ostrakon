package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

// slowEventRepo makes GetEvents wait for the context, like a query running past
// its deadline.
type slowEventRepo struct {
	*mock.MockEventRepository
}

func (r slowEventRepo) GetEvents(ctx context.Context, _ port.EventsQuery) (*port.EventsResult, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func newScopedEventService(repo port.EventRepository) (*EventService, *scopeFixture) {
	f := newScopeFixture()
	es := NewEventService(nil, f.triggers, nil, repo, nil).WithScopeResolver(f.resolver)
	return es, f
}

func TestEventService_GetScopedEvents_ConcurrencyCap(t *testing.T) {
	es, f := newScopedEventService(mock.NewMockEventRepository())
	me := uuid.New()
	f.seed(t, factory.ValidTrigger(me))
	spec := ScopeSpec{All: true}

	for i := 0; i < MaxConcurrentScopedEvents; i++ {
		require.True(t, es.scopedListings.acquireUpTo(me, MaxConcurrentScopedEvents))
	}
	_, err := es.GetScopedEvents(context.Background(), accountSubject(me), spec, "now-1h", "now", nil, "desc", 10, nil)
	assert.ErrorIs(t, err, ErrTooManyScopedEvents)

	// The cap is per account and released afterwards.
	_, err = es.GetScopedEvents(context.Background(), accountSubject(uuid.New()), spec, "now-1h", "now", nil, "desc", 10, nil)
	assert.NoError(t, err)
	es.scopedListings.release(me)
	_, err = es.GetScopedEvents(context.Background(), accountSubject(me), spec, "now-1h", "now", nil, "desc", 10, nil)
	assert.NoError(t, err)
	assert.Equal(t, MaxConcurrentScopedEvents-1, es.scopedListings.active[me], "a finished call gives its slot back")
}

func TestEventService_GetScopedEvents_TimeoutAndInvalidRange(t *testing.T) {
	es, f := newScopedEventService(slowEventRepo{mock.NewMockEventRepository()})
	me := uuid.New()
	f.seed(t, factory.ValidTrigger(me))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := es.GetScopedEvents(ctx, accountSubject(me), ScopeSpec{All: true}, "now-1h", "now", nil, "desc", 10, nil)
	assert.ErrorIs(t, err, ErrScopedEventsTimeout)
	assert.Empty(t, es.scopedListings.active, "the slot is released after a timeout")

	for _, tc := range [][2]string{{"whenever", "now"}, {"now", "now-1h"}} {
		_, err = es.GetScopedEvents(context.Background(), accountSubject(me), ScopeSpec{All: true}, tc[0], tc[1], nil, "desc", 10, nil)
		assert.ErrorIs(t, err, ErrInvalidTimeRange, tc)
	}
}

func TestEventService_GetScopedEvents_WithoutResolverIsAnError(t *testing.T) {
	es := NewEventService(nil, mock.NewMockTriggerRepository(), nil, mock.NewMockEventRepository(), nil)
	_, err := es.GetScopedEvents(context.Background(), accountSubject(uuid.New()), ScopeSpec{All: true}, "now-1h", "now", nil, "desc", 10, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "scope resolver not configured")
}

// capturingEventRepo records the query GetEvents receives.
type capturingEventRepo struct {
	*mock.MockEventRepository
	got port.EventsQuery
}

func (r *capturingEventRepo) GetEvents(_ context.Context, q port.EventsQuery) (*port.EventsResult, error) {
	r.got = q
	return &port.EventsResult{}, nil
}

func TestClampScopedCursor(t *testing.T) {
	to := time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)
	floor := to.Add(-MaxScopedEventsLookback)
	id := int64(7)
	inside := &domain.EventCursor{Time: to.Add(-time.Hour), ID: &id}

	t.Run("nil stays nil", func(t *testing.T) {
		assert.Nil(t, clampScopedCursor(nil, to, true))
	})
	t.Run("asc older than to-30d goes to the floor", func(t *testing.T) {
		got := clampScopedCursor(&domain.EventCursor{Time: time.Time{}}, to, true)
		assert.Equal(t, floor, got.Time)
		require.NotNil(t, got.ID)
		assert.Equal(t, int64(0), *got.ID)
	})
	t.Run("asc cursor inside the window is untouched", func(t *testing.T) {
		assert.Same(t, inside, clampScopedCursor(inside, to, true))
		onFloor := &domain.EventCursor{Time: floor, ID: &id}
		assert.Same(t, onFloor, clampScopedCursor(onFloor, to, true))
	})
	t.Run("asc cursor after to is not clamped", func(t *testing.T) {
		future := &domain.EventCursor{Time: to.Add(time.Hour), ID: &id}
		assert.Same(t, future, clampScopedCursor(future, to, true))
	})
	t.Run("desc newer than to goes to to", func(t *testing.T) {
		got := clampScopedCursor(&domain.EventCursor{Time: to.Add(1000 * 24 * time.Hour), ID: &id}, to, false)
		assert.Equal(t, to, got.Time)
		require.NotNil(t, got.ID)
		assert.Equal(t, int64(math.MaxInt64), *got.ID)
	})
	t.Run("desc cursor inside or older is untouched", func(t *testing.T) {
		assert.Same(t, inside, clampScopedCursor(inside, to, false))
		old := &domain.EventCursor{Time: time.Time{}}
		assert.Same(t, old, clampScopedCursor(old, to, false))
	})
}

func TestEventService_GetScopedEvents_ClampsTheCursorBeforeTheRepository(t *testing.T) {
	repo := &capturingEventRepo{MockEventRepository: mock.NewMockEventRepository()}
	es, f := newScopedEventService(repo)
	me := uuid.New()
	f.seed(t, factory.ValidTrigger(me))
	to := time.Now().UTC().Truncate(time.Second)
	toStr := to.Format(time.RFC3339)

	_, err := es.GetScopedEvents(context.Background(), accountSubject(me), ScopeSpec{All: true}, "now-30d", toStr, nil, "asc", 10, &domain.EventCursor{Time: time.Time{}})
	require.NoError(t, err)
	require.NotNil(t, repo.got.Cursor)
	assert.Equal(t, to.Add(-MaxScopedEventsLookback), repo.got.Cursor.Time, "the repository never sees a cursor below to-30d")

	_, err = es.GetScopedEvents(context.Background(), accountSubject(me), ScopeSpec{All: true}, "now-30d", toStr, nil, "desc", 10, &domain.EventCursor{Time: to.Add(24 * time.Hour)})
	require.NoError(t, err)
	assert.Equal(t, to, repo.got.Cursor.Time, "nor one above to when descending")
}
