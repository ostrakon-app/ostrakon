package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

// metricsCollectTimeout bounds one collection so a stuck database cannot pile
// up cycles.
const metricsCollectTimeout = 30 * time.Second

// MetricsCollectorWorker periodically reads the business counts and the
// events_hourly refresh lag and publishes them as Prometheus gauges. A scrape
// never runs a query: it serves the last published values. A failing query is
// logged and leaves the previous values in place, so /metrics keeps answering.
// Every instance runs its own collector; the values are identical, so
// dashboards should aggregate across instances with max or avg, not sum.
type MetricsCollectorWorker struct {
	repo     port.MetricsRepository
	interval time.Duration
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// NewMetricsCollectorWorker creates a new metrics collector worker
func NewMetricsCollectorWorker(repo port.MetricsRepository, interval time.Duration) *MetricsCollectorWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &MetricsCollectorWorker{
		repo:     repo,
		interval: interval,
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Start starts the collector
func (w *MetricsCollectorWorker) Start() {
	w.wg.Add(1)
	go w.run()
	slog.Info("metrics collector started", "interval", w.interval)
}

// Stop stops the collector and waits for the collection in flight to give up
func (w *MetricsCollectorWorker) Stop() {
	w.cancel()
	w.wg.Wait()
	slog.Info("metrics collector stopped")
}

func (w *MetricsCollectorWorker) run() {
	defer w.wg.Done()

	// Collect right away so the gauges exist before the first interval elapses.
	w.collect()

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.collect()
		case <-w.ctx.Done():
			return
		}
	}
}

// collect runs one cycle. A panic is recovered and logged: the collector keeps
// ticking and the gauges keep their previous values.
func (w *MetricsCollectorWorker) collect() {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("metrics collector panicked", "panic", r)
		}
	}()

	ctx, cancel := context.WithTimeout(w.ctx, metricsCollectTimeout)
	defer cancel()

	counts, err := w.repo.BusinessCounts(ctx)
	if err != nil {
		slog.Error("failed to collect business metrics, keeping previous values", "error", err)
	} else {
		telemetry.SetBusinessCounts(counts)
	}

	lag, ok, err := w.repo.EventsHourlyRefreshLag(ctx)
	if err != nil {
		slog.Error("failed to collect events_hourly refresh lag, keeping previous value", "error", err)
		return
	}
	telemetry.SetEventsHourlyLag(lag, ok)
}
