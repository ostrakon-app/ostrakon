package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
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
