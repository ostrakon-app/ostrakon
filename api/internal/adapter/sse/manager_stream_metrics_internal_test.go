package sse

import (
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

func counterValue(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() == name {
			require.Len(t, f.GetMetric(), 1, "%s must be a single label-free series", name)
			return f.GetMetric()[0].GetCounter().GetValue()
		}
	}
	return 0
}

func activeConnections(t *testing.T) float64 {
	v, _ := gaugeValue(t, "becounted_sse_active_connections")
	return v
}

func TestManager_ActiveConnectionsGauge(t *testing.T) {
	base := activeConnections(t)
	mgr := newControlTestManager()
	trig := uuid.New()
	acc := uuid.New()

	c1 := NewClient(&acc, []uuid.UUID{trig}, 4)
	c2 := NewClient(&acc, []uuid.UUID{trig}, 4)
	anon := NewClient(nil, []uuid.UUID{trig}, 4)
	for _, c := range []*Client{c1, c2, anon} {
		require.NoError(t, mgr.RegisterClient(c))
	}
	assert.Equal(t, 3.0, activeConnections(t)-base)

	mgr.UnregisterClient(c1.ID())
	assert.Equal(t, 2.0, activeConnections(t)-base)

	mgr.UnregisterClient(c1.ID())
	mgr.UnregisterClient("unknown")
	assert.Equal(t, 2.0, activeConnections(t)-base, "double or unknown unregister must not decrement")

	// Revoke paths: account close, then anonymous close on trigger revoke.
	assert.Equal(t, 1, mgr.CloseAccountStreams(acc))
	assert.Equal(t, 1.0, activeConnections(t)-base)
	assert.Equal(t, 1, mgr.RevokeTriggerAccess(trig, domain.OwnerTypeAccount, acc))
	assert.Equal(t, 0.0, activeConnections(t)-base)
	mgr.UnregisterClient(anon.ID())
	assert.Equal(t, 0.0, activeConnections(t)-base, "the stream loop's own unregister is a no-op")
}

func TestManager_RejectedRegistrationDoesNotCount(t *testing.T) {
	base := activeConnections(t)
	mgr := newControlTestManager()
	mgr.config.MaxClients = 1
	require.NoError(t, mgr.RegisterClient(NewClient(nil, nil, 4)))
	require.ErrorIs(t, mgr.RegisterClient(NewClient(nil, nil, 4)), ErrTooManyClients)
	assert.Equal(t, 1.0, activeConnections(t)-base)
}

func TestManager_MessageSentAndDroppedCounters(t *testing.T) {
	mgr := newControlTestManager()
	trig := uuid.New()
	a1, a2 := uuid.New(), uuid.New()
	c1 := NewClient(&a1, []uuid.UUID{trig}, 4)
	c2 := NewClient(&a2, []uuid.UUID{trig}, 4)
	require.NoError(t, mgr.RegisterClient(c1))
	require.NoError(t, mgr.RegisterClient(c2))

	sent0 := counterValue(t, "becounted_sse_messages_sent_total")
	dropped0 := counterValue(t, "becounted_sse_messages_dropped_total")

	mgr.Distribute(trig, []byte("m"))
	assert.Equal(t, 2.0, counterValue(t, "becounted_sse_messages_sent_total")-sent0)
	assert.Equal(t, 0.0, counterValue(t, "becounted_sse_messages_dropped_total")-dropped0)

	// A full buffer drops, one count per message, and the sent count stays put.
	slowAcc := uuid.New()
	slow := NewClient(&slowAcc, []uuid.UUID{trig}, 1)
	require.NoError(t, mgr.RegisterClient(slow))
	mgr.Distribute(trig, []byte("m")) // 3 delivered, buffer of slow now full
	sent1 := counterValue(t, "becounted_sse_messages_sent_total")
	assert.Equal(t, 5.0, sent1-sent0)
	mgr.Distribute(trig, []byte("m")) // c1, c2 deliver, slow drops
	assert.Equal(t, 2.0, counterValue(t, "becounted_sse_messages_sent_total")-sent1)
	assert.Equal(t, 1.0, counterValue(t, "becounted_sse_messages_dropped_total")-dropped0)

	// A closed client is neither sent nor dropped.
	mgr.UnregisterClient(slow.ID())
	c1.Close()
	mgr.Distribute(trig, []byte("m"))
	assert.Equal(t, 1.0, counterValue(t, "becounted_sse_messages_dropped_total")-dropped0, "closed client must not count as dropped")
}
