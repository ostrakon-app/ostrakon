package worker_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/worker"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

type fakeMetricsRepo struct {
	mu        sync.Mutex
	counts    *domain.BusinessCounts
	countsErr error
	lag       time.Duration
	lagOK     bool
	lagErr    error
	calls     int
	panics    bool
}

func (f *fakeMetricsRepo) BusinessCounts(context.Context) (*domain.BusinessCounts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.panics {
		panic("boom")
	}
	return f.counts, f.countsErr
}

func (f *fakeMetricsRepo) EventsHourlyRefreshLag(context.Context) (time.Duration, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lag, f.lagOK, f.lagErr
}

func (f *fakeMetricsRepo) set(fn func(*fakeMetricsRepo)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeMetricsRepo) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func gauge(t *testing.T, name string) (float64, bool) {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() == name && len(f.GetMetric()) > 0 {
			return f.GetMetric()[0].GetGauge().GetValue(), true
		}
	}
	return 0, false
}

func counts(groups int64) *domain.BusinessCounts {
	return &domain.BusinessCounts{
		AccountsByPlan:       map[domain.PlanTier]int64{domain.PlanFree: 1},
		TriggersByVisibility: map[domain.TriggerVisibility]int64{domain.VisibilityPrivate: 1},
		Groups:               groups,
	}
}

func TestMetricsCollectorWorker_PublishesAndKeepsPreviousValuesOnError(t *testing.T) {
	repo := &fakeMetricsRepo{counts: counts(11), lag: 42 * time.Second, lagOK: true}
	w := worker.NewMetricsCollectorWorker(repo, 20*time.Millisecond)
	w.Start()
	t.Cleanup(w.Stop)

	require.Eventually(t, func() bool {
		v, ok := gauge(t, "becounted_groups")
		return ok && v == 11
	}, 2*time.Second, 10*time.Millisecond)
	lag, ok := gauge(t, "becounted_cagg_events_hourly_lag_seconds")
	require.True(t, ok)
	assert.Equal(t, 42.0, lag)

	// Both queries now fail: the collector keeps ticking and the last values stay.
	repo.set(func(f *fakeMetricsRepo) {
		f.countsErr = errors.New("db down")
		f.lagErr = errors.New("db down")
		f.counts = counts(999)
	})
	seen := repo.callCount()
	require.Eventually(t, func() bool { return repo.callCount() >= seen+3 }, 2*time.Second, 10*time.Millisecond)

	v, _ := gauge(t, "becounted_groups")
	assert.Equal(t, 11.0, v, "previous business values survive a failed collection")
	lag, ok = gauge(t, "becounted_cagg_events_hourly_lag_seconds")
	require.True(t, ok)
	assert.Equal(t, 42.0, lag, "previous lag survives a failed collection")

	// Recovery: the next successful collection replaces them, and an unknown lag
	// (job never ran) drops the series.
	repo.set(func(f *fakeMetricsRepo) {
		f.countsErr, f.lagErr = nil, nil
		f.counts = counts(12)
		f.lagOK = false
	})
	require.Eventually(t, func() bool {
		v, _ := gauge(t, "becounted_groups")
		_, lagPresent := gauge(t, "becounted_cagg_events_hourly_lag_seconds")
		return v == 12 && !lagPresent
	}, 2*time.Second, 10*time.Millisecond)
}

func TestMetricsCollectorWorker_SurvivesAPanic(t *testing.T) {
	repo := &fakeMetricsRepo{panics: true}
	w := worker.NewMetricsCollectorWorker(repo, 10*time.Millisecond)
	w.Start()
	t.Cleanup(w.Stop)

	require.Eventually(t, func() bool { return repo.callCount() >= 3 }, 2*time.Second, 10*time.Millisecond,
		"a panicking collection must not stop the ticker")
}
