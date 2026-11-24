package redis_test

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	redisadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
)

func redisErrorCount(t *testing.T, op string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != "becounted_redis_errors_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "op" && l.GetValue() == op {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestCache_CountsRedisErrorsButNotMisses(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := redisadapter.NewCache(client)
	ctx := context.Background()

	before := redisErrorCount(t, "cache")
	got, err := cache.GetAPIKey(ctx, "absent")
	require.NoError(t, err)
	require.Nil(t, got)
	assert.Equal(t, before, redisErrorCount(t, "cache"), "a cache miss is not an error")

	mr.Close()
	_, err = cache.GetAPIKey(ctx, "absent")
	require.Error(t, err)
	assert.Equal(t, before+1, redisErrorCount(t, "cache"))

	require.Error(t, cache.DenyAccount(ctx, uuid.New(), 1))
	assert.Equal(t, before+2, redisErrorCount(t, "cache"))
}
