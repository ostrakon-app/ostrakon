package sse

import (
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gaugeValue(t *testing.T, name string) (float64, bool) {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		require.Len(t, f.GetMetric(), 1, "%s must be a single label-free series", name)
		return f.GetMetric()[0].GetGauge().GetValue(), true
	}
	return 0, false
}

// TestManager_SubscriptionMetricsCarryNoTriggerID guards the cardinality rule:
// subscriptions are exported as totals, never as a series per trigger id.
func TestManager_SubscriptionMetricsCarryNoTriggerID(t *testing.T) {
	mgr := newInternalTestManager()
	t1, t2 := uuid.New(), uuid.New()
	a1, a2 := uuid.New(), uuid.New()

	c1 := NewClient(&a1, []uuid.UUID{t1, t2}, 4)
	c2 := NewClient(&a2, []uuid.UUID{t1}, 4)
	require.NoError(t, mgr.RegisterClient(c1))
	require.NoError(t, mgr.RegisterClient(c2))

	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				assert.NotEqual(t, "trigger_id", l.GetName(), "metric %s", f.GetName())
				assert.NotContains(t, []string{t1.String(), t2.String()}, l.GetValue(), "metric %s", f.GetName())
			}
		}
	}

	subs, ok := gaugeValue(t, "becounted_sse_subscriptions")
	require.True(t, ok)
	assert.Equal(t, 3.0, subs)
	trigs, ok := gaugeValue(t, "becounted_sse_subscribed_triggers")
	require.True(t, ok)
	assert.Equal(t, 2.0, trigs)

	mgr.UnregisterClient(c1.ID())
	subs, _ = gaugeValue(t, "becounted_sse_subscriptions")
	trigs, _ = gaugeValue(t, "becounted_sse_subscribed_triggers")
	assert.Equal(t, 1.0, subs)
	assert.Equal(t, 1.0, trigs, "a trigger with no subscriber left must not be counted")

	mgr.UnregisterClient(c2.ID())
	subs, _ = gaugeValue(t, "becounted_sse_subscriptions")
	trigs, _ = gaugeValue(t, "becounted_sse_subscribed_triggers")
	assert.Equal(t, 0.0, subs)
	assert.Equal(t, 0.0, trigs)
}
