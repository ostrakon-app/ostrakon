package worker

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

// IngestWorker handles async event ingestion with batching
type IngestWorker struct {
	eventChan   chan *domain.Event
	repo        port.EventRepository
	broadcaster port.Broadcaster
	batchSize   int
	bufferSize  int
	flushInt    time.Duration
	workers     int
	wg          sync.WaitGroup
	ctx         context.Context
	cancel      context.CancelFunc

	// mu orders Push against Shutdown: Push holds the read side around its
	// non-blocking send, Shutdown takes the write side to flip closed and close
	// the channel. A send never blocks, so neither side waits on the other for
	// more than a few instructions, even with a full buffer.
	mu     sync.RWMutex
	closed bool

	// pending counts accepted events not yet flushed or failed (queued or in a worker batch)
	pending atomic.Int64
	// Rate limiting of the buffer-full warning
	fullWarnEvery time.Duration
	lastFullWarn  atomic.Int64 // unix nanos of the last emitted warning
	suppressed    atomic.Int64 // drops since the last emitted warning
}

// fullWarnInterval is the minimum delay between two buffer-full warnings
const fullWarnInterval = 10 * time.Second

// NewIngestWorker creates a new ingest worker
func NewIngestWorker(repo port.EventRepository, cfg config.BufferConfig) *IngestWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &IngestWorker{
		eventChan:     make(chan *domain.Event, cfg.Size),
		repo:          repo,
		batchSize:     cfg.BatchSize,
		bufferSize:    cfg.Size,
		flushInt:      cfg.FlushInterval,
		workers:       cfg.Workers,
		ctx:           ctx,
		cancel:        cancel,
		fullWarnEvery: fullWarnInterval,
	}
}

// WithBroadcaster sets the broadcaster for real-time event distribution
func (w *IngestWorker) WithBroadcaster(b port.Broadcaster) *IngestWorker {
	w.broadcaster = b
	return w
}

// Start starts the worker pool
func (w *IngestWorker) Start() {
	telemetry.SetBufferCapacity(w.bufferSize)
	for i := 0; i < w.workers; i++ {
		w.wg.Add(1)
		go w.worker(i)
	}
	slog.Info("ingest workers started", "count", w.workers)
}

// Push adds an event to the buffer without blocking. It returns
// service.ErrBufferFull when the buffer is full and service.ErrShuttingDown
// once Shutdown has started.
func (w *IngestWorker) Push(event *domain.Event) error {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return service.ErrShuttingDown
	}

	// Counted before the send so a fast worker never decrements below zero
	w.pending.Add(1)
	select {
	case w.eventChan <- event:
		return nil
	default:
		// Buffer full, drop event
		w.pending.Add(-1)
		telemetry.RecordEventDropped()
		w.warnBufferFull()
		return service.ErrBufferFull
	}
}

// warnBufferFull logs at most one warning per fullWarnEvery, with the number
// of drops suppressed since the previous one. Lock-free: Push is the hot path.
func (w *IngestWorker) warnBufferFull() {
	now := time.Now().UnixNano()
	last := w.lastFullWarn.Load()
	if now-last < int64(w.fullWarnEvery) || !w.lastFullWarn.CompareAndSwap(last, now) {
		w.suppressed.Add(1)
		return
	}
	slog.Warn("event buffer full, dropping events",
		"capacity", w.bufferSize, "suppressed", w.suppressed.Swap(0))
}

// Shutdown gracefully stops the workers and flushes remaining events
func (w *IngestWorker) Shutdown(timeout time.Duration) {
	slog.Info("shutting down ingest workers...")

	// Signal workers to stop accepting new events
	w.cancel()

	// Refuse new pushes, then close the channel so workers drain and exit.
	// The closed flag also makes a second Shutdown a no-op instead of a double close.
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.eventChan)
	}
	w.mu.Unlock()

	// Wait for workers to finish with timeout
	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		slog.Info("ingest workers shut down gracefully")
	case <-time.After(timeout):
		lost := int(w.pending.Load())
		telemetry.RecordEventsLostShutdown(lost)
		slog.Warn("ingest workers shutdown timed out, events lost", "lost", lost)
	}
}

// BufferLen returns the current buffer length
func (w *IngestWorker) BufferLen() int {
	return len(w.eventChan)
}

// workerWithBackoff wraps worker with panic recovery and exponential backoff
func (w *IngestWorker) workerWithBackoff(id int, restartCount int) {
	const maxRestarts = 5
	const baseBackoff = 100 * time.Millisecond

	defer w.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("ingest worker panicked", "worker", id, "panic", r, "restart_count", restartCount)

			// Do not restart during shutdown — prevents infinite panic loop on closed channel
			if w.ctx.Err() != nil {
				slog.Info("not restarting panicked worker, context cancelled", "worker", id)
				return
			}
			if restartCount >= maxRestarts {
				slog.Error("ingest worker exceeded max restarts, not restarting",
					"worker", id, "max_restarts", maxRestarts)
				return
			}

			// Exponential backoff before restart
			backoff := baseBackoff * time.Duration(1<<restartCount) // 100ms, 200ms, 400ms, 800ms, 1.6s
			slog.Info("restarting ingest worker after backoff",
				"worker", id, "backoff", backoff, "restart_count", restartCount+1)
			time.Sleep(backoff)

			w.wg.Add(1)
			go w.workerWithBackoff(id, restartCount+1)
		}
	}()

	w.workerLoop(id)
}

func (w *IngestWorker) worker(id int) {
	w.workerWithBackoff(id, 0)
}

func (w *IngestWorker) workerLoop(id int) {

	batch := make([]*domain.Event, 0, w.batchSize)
	ticker := time.NewTicker(w.flushInt)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}

		count := len(batch)
		// settled is set once pending was decremented for this batch, so the
		// recover below never decrements twice
		settled := false
		// A panic in the repo or the flush path loses the batch: count it as a
		// failed flush, release pending and keep the worker loop alive.
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			slog.Error("ingest flush panicked, events lost",
				"worker", id, "count", count, "panic", r, "stack", string(debug.Stack()))
			if !settled {
				w.pending.Add(-int64(count))
				telemetry.RecordEventsFlushFailed(count)
			}
			batch = batch[:0]
		}()
		const maxRetries = 3
		var lastErr error

		// Retry with exponential backoff
		for attempt := 0; attempt < maxRetries; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := w.repo.BulkInsert(ctx, batch)
			cancel()

			if err == nil {
				w.pending.Add(-int64(count))
				settled = true
				slog.Debug("flushed events", "worker", id, "count", count)
				telemetry.RecordEventsFlushed(count)

				// Broadcast events to SSE clients after successful insert
				// Use PublishBatchAggregated to send ONE message per trigger/source instead of N messages
				if w.broadcaster != nil {
					// Create a copy of batch for async broadcast
					eventsCopy := make([]*domain.Event, len(batch))
					copy(eventsCopy, batch)
					go func() {
						// A panic in the broadcaster would kill the whole process from this
						// goroutine: the events are already stored, so log, count and move on.
						defer func() {
							if r := recover(); r != nil {
								telemetry.RecordSSEBroadcastPanic()
								slog.Error("sse broadcast panicked",
									"worker", id, "count", len(eventsCopy), "panic", r, "stack", string(debug.Stack()))
							}
						}()
						// SECURITY: Add timeout to prevent goroutine leaks if broadcast hangs
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						defer cancel()
						if err := w.broadcaster.PublishBatchAggregated(ctx, eventsCopy); err != nil {
							slog.Error("failed to broadcast events", "worker", id, "count", len(eventsCopy), "error", err)
						}
					}()
				}
				batch = batch[:0]
				telemetry.RecordBufferSize(len(w.eventChan))
				return
			}

			lastErr = err
			backoff := time.Duration(1<<attempt) * 100 * time.Millisecond // 100ms, 200ms, 400ms
			slog.Warn("flush failed, retrying", "worker", id, "attempt", attempt+1, "backoff", backoff, "error", err)
			time.Sleep(backoff)
		}

		// All retries failed - log and record dropped events
		slog.Error("flush failed after all retries, events lost",
			"worker", id, "count", count, "error", lastErr)
		w.pending.Add(-int64(count))
		settled = true
		telemetry.RecordEventsFlushFailed(count)
		batch = batch[:0]
		telemetry.RecordBufferSize(len(w.eventChan))
	}

	for {
		select {
		case event, ok := <-w.eventChan:
			if !ok {
				// Channel closed, flush remaining and exit
				flush()
				return
			}

			batch = append(batch, event)
			if len(batch) >= w.batchSize {
				flush()
			}

		case <-ticker.C:
			flush()

		case <-w.ctx.Done():
			// Context cancelled, drain remaining events from channel
			for event := range w.eventChan {
				batch = append(batch, event)
				if len(batch) >= w.batchSize {
					flush()
				}
			}
			flush()
			return
		}
	}
}

func (w *IngestWorker) startWorker(id int) {
	w.wg.Add(1)
	go w.worker(id)
}
