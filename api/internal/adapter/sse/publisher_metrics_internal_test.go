package sse

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/config"
)

func pubsubErrors(t *testing.T) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != "becounted_redis_errors_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "op" && l.GetValue() == "pubsub" {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestPublisher_PublishFailureIsCounted(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	pub := NewPublisher(client, config.SSEConfig{BatchSize: 10})

	before := pubsubErrors(t)
	require.NoError(t, pub.publishControl(context.Background(), "sse:control:test"))
	assert.Equal(t, before, pubsubErrors(t))

	mr.Close()
	require.Error(t, pub.publishControl(context.Background(), "sse:control:test:"+uuid.NewString()))
	assert.Equal(t, before+1, pubsubErrors(t))
}
