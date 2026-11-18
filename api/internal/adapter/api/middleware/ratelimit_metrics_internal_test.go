package middleware

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rateLimitRedisErrors(t *testing.T) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != "becounted_redis_errors_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "op" && l.GetValue() == "rate_limit" {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestRateLimiter_RedisFailureIsCountedAndFallsBack(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	rl := NewRateLimiter(client)
	t.Cleanup(rl.Stop)

	before := rateLimitRedisErrors(t)
	count, err := rl.increment(context.Background(), "k")
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Equal(t, before, rateLimitRedisErrors(t), "a healthy Redis is not an error")

	mr.Close()
	count, err = rl.increment(context.Background(), "k2")
	require.NoError(t, err, "the limiter degrades to memory instead of failing the request")
	assert.Equal(t, 1, count)
	assert.Equal(t, before+1, rateLimitRedisErrors(t))
}
