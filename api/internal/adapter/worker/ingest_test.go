package worker_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/worker"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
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
		if err := w.Push(e); err == nil {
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
		_ = w.Push(e)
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
	require.NoError(t, w.Push(newEvents(1)[0]))
	<-entered
	for _, e := range newEvents(4) {
		require.NoError(t, w.Push(e))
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
		require.NoError(t, w.Push(e))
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
		require.NoError(t, w.Push(e))
	}

	// Three attempts with 100+200+400ms backoff before the batch is given up.
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_events_flush_failed_total")-failed == 3
	}, 5*time.Second, 20*time.Millisecond, "the three events of the failed batch are counted")
	assert.Equal(t, 0.0, counterValue(t, "becounted_events_dropped_total")-dropped, "a failed insert is not a buffer-full drop")
	w.Shutdown(5 * time.Second)
}

func TestIngestWorker_PanicInInsertCountsBatchAndReleasesPending(t *testing.T) {
	var calls atomic.Int32
	repo := &stubEventRepo{insert: func([]*domain.Event) error {
		if calls.Add(1) == 1 {
			panic("boom")
		}
		return nil
	}}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 3, FlushInterval: time.Hour, Workers: 1})
	w.Start()
	failed := counterValue(t, "becounted_events_flush_failed_total")
	flushed := counterValue(t, "becounted_events_flushed_total")
	lost := counterValue(t, "becounted_events_lost_shutdown_total")

	for _, e := range newEvents(3) {
		require.NoError(t, w.Push(e))
	}
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_events_flush_failed_total")-failed == 3
	}, 5*time.Second, 10*time.Millisecond, "the panicked batch is counted as failed")

	// The worker survived: a second batch is flushed.
	for _, e := range newEvents(3) {
		require.NoError(t, w.Push(e))
	}
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_events_flushed_total")-flushed == 3
	}, 5*time.Second, 10*time.Millisecond, "the worker keeps flushing after a panic")

	// pending is back to 0: the shutdown reports nothing lost even on timeout.
	w.Shutdown(5 * time.Second)
	assert.Equal(t, 0.0, counterValue(t, "becounted_events_lost_shutdown_total")-lost)
}

func TestIngestWorker_PanicedBatchDoesNotOverReportLostOnShutdownTimeout(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	var calls atomic.Int32
	repo := &stubEventRepo{insert: func([]*domain.Event) error {
		if calls.Add(1) == 1 {
			panic("boom")
		}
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
	failed := counterValue(t, "becounted_events_flush_failed_total")
	lost := counterValue(t, "becounted_events_lost_shutdown_total")

	require.NoError(t, w.Push(newEvents(1)[0]))
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_events_flush_failed_total")-failed == 1
	}, 5*time.Second, 10*time.Millisecond)

	// One event stuck in a blocked insert, two queued: three lost, not four.
	require.NoError(t, w.Push(newEvents(1)[0]))
	<-entered
	for _, e := range newEvents(2) {
		require.NoError(t, w.Push(e))
	}
	w.Shutdown(50 * time.Millisecond)

	assert.Equal(t, 3.0, counterValue(t, "becounted_events_lost_shutdown_total")-lost)
}

func TestIngestWorker_PushAfterShutdownReturnsErrShuttingDown(t *testing.T) {
	repo := &stubEventRepo{insert: func([]*domain.Event) error { return nil }}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 2, FlushInterval: time.Hour, Workers: 1})
	w.Start()
	w.Shutdown(5 * time.Second)

	var err error
	require.NotPanics(t, func() { err = w.Push(newEvents(1)[0]) })
	assert.ErrorIs(t, err, service.ErrShuttingDown)
	require.NotPanics(t, func() { w.Shutdown(time.Second) }, "a second Shutdown is a no-op")
}

func TestIngestWorker_ConcurrentPushAndShutdownDoesNotPanic(t *testing.T) {
	repo := &stubEventRepo{insert: func([]*domain.Event) error { return nil }}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 4, BatchSize: 2, FlushInterval: time.Hour, Workers: 1})
	w.Start()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				err := w.Push(&domain.Event{})
				if err != nil && !errors.Is(err, service.ErrBufferFull) && !errors.Is(err, service.ErrShuttingDown) {
					t.Errorf("unexpected error: %v", err)
				}
			}
		}()
	}
	require.NotPanics(t, func() { w.Shutdown(5 * time.Second) })
	wg.Wait()
}

// panicBroadcaster panics on its first call, then records the batch sizes it receives.
type panicBroadcaster struct {
	port.Broadcaster
	calls atomic.Int32
	got   chan int
}

func (b *panicBroadcaster) PublishBatchAggregated(_ context.Context, events []*domain.Event) error {
	if b.calls.Add(1) == 1 {
		panic("broadcast boom")
	}
	b.got <- len(events)
	return nil
}

func TestIngestWorker_BroadcastPanicIsRecoveredCountedAndKeepsServing(t *testing.T) {
	repo := &stubEventRepo{insert: func([]*domain.Event) error { return nil }}
	b := &panicBroadcaster{got: make(chan int, 1)}
	w := worker.NewIngestWorker(repo, config.BufferConfig{Size: 10, BatchSize: 2, FlushInterval: time.Hour, Workers: 1}).
		WithBroadcaster(b)
	w.Start()
	panics := counterValue(t, "becounted_sse_broadcast_panics_total")

	for _, e := range newEvents(2) {
		require.NoError(t, w.Push(e))
	}
	require.Eventually(t, func() bool {
		return counterValue(t, "becounted_sse_broadcast_panics_total")-panics == 1
	}, 5*time.Second, 10*time.Millisecond, "the broadcast panic is counted")

	// The process and the worker survived: the next flush still broadcasts.
	for _, e := range newEvents(2) {
		require.NoError(t, w.Push(e))
	}
	select {
	case n := <-b.got:
		assert.Equal(t, 2, n)
	case <-time.After(5 * time.Second):
		t.Fatal("next flush did not broadcast")
	}
	w.Shutdown(5 * time.Second)
}
