package worker_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/worker"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

// counterValue reads a counter from the default registry (0 if not registered).
func counterValue(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() == name {
			return f.GetMetric()[0].GetCounter().GetValue()
		}
	}
	return 0
}

// stubEventRepo overrides BulkInsert only; other methods panic if called.
type stubEventRepo struct {
	port.EventRepository
	insert func(events []*domain.Event) error
}

func (s *stubEventRepo) BulkInsert(_ context.Context, events []*domain.Event) error {
	return s.insert(events)
}

func newEvents(n int) []*domain.Event {
	events := make([]*domain.Event, n)
	for i := range events {
		events[i] = &domain.Event{}
	}
	return events
}

func TestIngestWorker_FullBufferCountsDroppedEvents(t *testing.T) {
	// Workers are not started: nothing drains the channel.
	w := worker.NewIngestWorker(&stubEventRepo{}, config.BufferConfig{Size: 2, BatchSize: 1, FlushInterval: time.Hour})
	dropped := counterValue(t, "becounted_events_dropped_total")

	accepted := 0
	for _, e := range newEvents(5) {
		if w.Push(e) {
			accepted++
		}
	}

	assert.Equal(t, 2, accepted)
	assert.Equal(t, 3.0, counterValue(t, "becounted_events_dropped_total")-dropped)
}

func TestIngestWorker_FullBufferWarningIsRateLimited(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	w := worker.NewIngestWorker(&stubEventRepo{}, config.BufferConfig{Size: 1, BatchSize: 1, FlushInterval: time.Hour})
	for _, e := range newEvents(101) { // 1 accepted, 100 dropped
		w.Push(e)
	}

	assert.Equal(t, 1, strings.Count(logs.String(), "event buffer full"), "one warning for a burst of drops")
}

func TestIngestWorker_ShutdownTimeoutCountsLostEvents(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	repo := &stubEventRepo{insert: func([]*domain.Event) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return nil
	}}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 1, FlushInterval: time.Hour, Workers: 1})
	w.Start()
	t.Cleanup(func() { close(release) })
	lost := counterValue(t, "becounted_events_lost_shutdown_total")

	// One event is stuck in the blocked insert, four stay queued.
	require.True(t, w.Push(newEvents(1)[0]))
	<-entered
	for _, e := range newEvents(4) {
		require.True(t, w.Push(e))
	}

	w.Shutdown(50 * time.Millisecond)

	assert.Equal(t, 5.0, counterValue(t, "becounted_events_lost_shutdown_total")-lost)
}

func TestIngestWorker_GracefulShutdownLosesNothing(t *testing.T) {
	repo := &stubEventRepo{insert: func([]*domain.Event) error { return nil }}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 2, FlushInterval: time.Hour, Workers: 1})
	w.Start()
	lost := counterValue(t, "becounted_events_lost_shutdown_total")

	for _, e := range newEvents(5) {
		require.True(t, w.Push(e))
	}
	w.Shutdown(5 * time.Second)

	assert.Equal(t, 0.0, counterValue(t, "becounted_events_lost_shutdown_total")-lost)
}

func TestIngestWorker_FailedInsertCountsEventsOfTheBatch(t *testing.T) {
	repo := &stubEventRepo{insert: func([]*domain.Event) error { return errors.New("db down") }}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 3, FlushInterval: time.Hour, Workers: 1})
	w.Start()
	failed := counterValue(t, "becounted_events_flush_failed_total")
	dropped := counterValue(t, "becounted_events_dropped_total")

	for _, e := range newEvents(3) {
		require.True(t, w.Push(e))
	}

	// Three attempts with 100+200+400ms backoff before the batch is given up.
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_events_flush_failed_total")-failed == 3
	}, 5*time.Second, 20*time.Millisecond, "the three events of the failed batch are counted")
	assert.Equal(t, 0.0, counterValue(t, "becounted_events_dropped_total")-dropped, "a failed insert is not a buffer-full drop")
	w.Shutdown(5 * time.Second)
}
