package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

// gatedStats blocks every query until released, to hold concurrency slots.
type gatedStats struct {
	entered chan struct{}
	release chan struct{}
}

func (g *gatedStats) GetStatsByTrigger(ctx context.Context, q port.ScopedStatsQuery) (map[uuid.UUID][]port.StatsBucket, error) {
	g.entered <- struct{}{}
	<-g.release
	return map[uuid.UUID][]port.StatsBucket{}, nil
}

func TestScopedStatsService_PublicConcurrencyCaps(t *testing.T) {
	triggers := mock.NewMockTriggerRepository()
	tr := factory.NewTriggerBuilder().AsPublic().Build()
	require.NoError(t, triggers.Create(context.Background(), tr))
	ids := []uuid.UUID{tr.ID}

	newSvc := func() (*ScopedStatsService, *gatedStats) {
		gate := &gatedStats{entered: make(chan struct{}, 64), release: make(chan struct{})}
		return NewScopedStatsService(nil, gate, triggers), gate
	}
	call := func(svc *ScopedStatsService, client string) error {
		_, err := svc.GetPublicScopedStats(context.Background(), client, ids, "now-1h", "now", "1m", nil)
		return err
	}
	hold := func(svc *ScopedStatsService, gate *gatedStats, client string, n int) chan error {
		done := make(chan error, n)
		for i := 0; i < n; i++ {
			go func() { done <- call(svc, client) }()
		}
		for i := 0; i < n; i++ {
			<-gate.entered
		}
		return done
	}

	t.Run("one client is capped, then released", func(t *testing.T) {
		svc, gate := newSvc()
		done := hold(svc, gate, "203.0.113.1", MaxConcurrentPublicStatsPerClient)

		err := call(svc, "203.0.113.1")
		assert.True(t, errors.Is(err, ErrTooManyScopedStats))

		close(gate.release)
		for i := 0; i < MaxConcurrentPublicStatsPerClient; i++ {
			require.NoError(t, <-done)
		}
		assert.NoError(t, call(svc, "203.0.113.1"), "slots are released after completion")
	})

	t.Run("distinct clients do not block each other", func(t *testing.T) {
		svc, gate := newSvc()
		done := hold(svc, gate, "203.0.113.1", MaxConcurrentPublicStatsPerClient)
		other := hold(svc, gate, "203.0.113.2", 1)

		close(gate.release)
		for i := 0; i < MaxConcurrentPublicStatsPerClient; i++ {
			require.NoError(t, <-done)
		}
		require.NoError(t, <-other)
	})

	t.Run("the global ceiling holds across clients", func(t *testing.T) {
		svc, gate := newSvc()
		var dones []chan error
		for i := 0; i < MaxConcurrentPublicStats; i++ {
			dones = append(dones, hold(svc, gate, uuid.NewString(), 1))
		}

		err := call(svc, uuid.NewString())
		assert.True(t, errors.Is(err, ErrTooManyScopedStats))

		close(gate.release)
		for _, d := range dones {
			require.NoError(t, <-d)
		}
		assert.NoError(t, call(svc, uuid.NewString()))
	})
}
