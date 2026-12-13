package middleware_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
)

func TestAllowN(t *testing.T) {
	ctx := context.Background()

	count := func(t *testing.T, client *redis.Client, key string, n int) (allowed int) {
		t.Helper()
		for i := 0; i < n; i++ {
			ok, err := middleware.AllowN(ctx, client, key, 3, time.Hour)
			require.NoError(t, err)
			if ok {
				allowed++
			}
		}
		return allowed
	}

	t.Run("in memory without Redis, per key, for the whole window", func(t *testing.T) {
		key := "rename:" + uuid.NewString()
		assert.Equal(t, 3, count(t, nil, key, 6))
		assert.Equal(t, 3, count(t, nil, "rename:"+uuid.NewString(), 6), "another key has its own budget")
	})

	t.Run("on Redis the key gets the window as TTL", func(t *testing.T) {
		mr := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		key := "rename:" + uuid.NewString()

		assert.Equal(t, 3, count(t, client, key, 6))
		assert.Equal(t, time.Hour, mr.TTL(key))
	})

	t.Run("a failing Redis falls back to memory, still limiting", func(t *testing.T) {
		mr := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		mr.Close()

		assert.Equal(t, 3, count(t, client, "rename:"+uuid.NewString(), 6))
	})

	t.Run("a nil limiter counts in memory", func(t *testing.T) {
		var rl *middleware.RateLimiter
		key := "rename:" + uuid.NewString()
		ok, err := rl.AllowN(ctx, key, 1, time.Hour)
		require.NoError(t, err)
		assert.True(t, ok)
		ok, _ = rl.AllowN(ctx, key, 1, time.Hour)
		assert.False(t, ok)
	})
}
