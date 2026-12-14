package redis_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	redisadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

func newTestCache(t *testing.T) *redisadapter.Cache {
	t.Helper()

	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return redisadapter.NewCache(client)
}

func TestCache_InvalidateAPIKeysByAccount(t *testing.T) {
	cache := newTestCache(t)
	ctx := context.Background()
	accountID, otherAccountID := uuid.New(), uuid.New()

	require.NoError(t, cache.SetAPIKey(ctx, "hash-a", &redisadapter.CachedAPIKey{
		ID: "a", AccountID: accountID, Plan: domain.PlanFree,
	}))
	require.NoError(t, cache.SetAPIKey(ctx, "hash-b", &redisadapter.CachedAPIKey{
		ID: "b", AccountID: accountID, Plan: domain.PlanFree,
	}))
	require.NoError(t, cache.SetAPIKey(ctx, "hash-c", &redisadapter.CachedAPIKey{
		ID: "c", AccountID: otherAccountID, Plan: domain.PlanFree,
	}))

	require.NoError(t, cache.InvalidateAPIKeysByAccount(ctx, accountID))

	for _, hash := range []string{"hash-a", "hash-b"} {
		cached, err := cache.GetAPIKey(ctx, hash)
		require.NoError(t, err)
		assert.Nil(t, cached, "the deleted account's cached key %s must be purged", hash)
	}

	kept, err := cache.GetAPIKey(ctx, "hash-c")
	require.NoError(t, err)
	require.NotNil(t, kept, "another account's cached key must survive")
	assert.Equal(t, otherAccountID, kept.AccountID)
}

// TestCache_InvalidateAPIKeysByAccount_ScansEveryPage seeds more keys than one
// SCAN page, so the purge cannot rely on deleting while it walks the keyspace.
func TestCache_InvalidateAPIKeysByAccount_ScansEveryPage(t *testing.T) {
	cache := newTestCache(t)
	ctx := context.Background()
	accountID := uuid.New()

	const total = 250 // more than the 100-key SCAN batch
	for i := 0; i < total; i++ {
		hash := fmt.Sprintf("hash-%03d", i)
		require.NoError(t, cache.SetAPIKey(ctx, hash, &redisadapter.CachedAPIKey{
			ID: fmt.Sprintf("id-%03d", i), AccountID: accountID, Plan: domain.PlanFree,
		}))
	}
	require.NoError(t, cache.SetAPIKey(ctx, "keep", &redisadapter.CachedAPIKey{
		ID: "keep", AccountID: uuid.New(), Plan: domain.PlanFree,
	}))

	require.NoError(t, cache.InvalidateAPIKeysByAccount(ctx, accountID))

	for i := 0; i < total; i++ {
		cached, err := cache.GetAPIKey(ctx, fmt.Sprintf("hash-%03d", i))
		require.NoError(t, err)
		require.Nil(t, cached, "key %d survived the purge", i)
	}

	kept, err := cache.GetAPIKey(ctx, "keep")
	require.NoError(t, err)
	assert.NotNil(t, kept)
}

func TestCache_AccountDenylist(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := redisadapter.NewCache(client)
	ctx := context.Background()
	accountID := uuid.New()

	denied, err := cache.IsAccountDenied(ctx, accountID)
	require.NoError(t, err)
	assert.False(t, denied)

	require.NoError(t, cache.DenyAccount(ctx, accountID, 15*time.Minute))

	denied, err = cache.IsAccountDenied(ctx, accountID)
	require.NoError(t, err)
	assert.True(t, denied)

	// The entry must expire with the last token it revokes, never outlive it.
	mr.FastForward(15*time.Minute + time.Second)

	denied, err = cache.IsAccountDenied(ctx, accountID)
	require.NoError(t, err)
	assert.False(t, denied)
}

func TestCache_SessionDenylist(t *testing.T) {
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := redisadapter.NewCache(client)
	ctx := context.Background()
	sessionID := uuid.New()

	denied, err := cache.IsSessionDenied(ctx, sessionID)
	require.NoError(t, err)
	assert.False(t, denied)

	require.NoError(t, cache.DenySession(ctx, sessionID, 15*time.Minute))
	assert.True(t, mr.Exists("revoked:sid:"+sessionID.String()))

	denied, err = cache.IsSessionDenied(ctx, sessionID)
	require.NoError(t, err)
	assert.True(t, denied)

	other, err := cache.IsSessionDenied(ctx, uuid.New())
	require.NoError(t, err)
	assert.False(t, other, "another session is not affected")

	// The entry must expire with the last access token it revokes.
	mr.FastForward(15*time.Minute + time.Second)

	denied, err = cache.IsSessionDenied(ctx, sessionID)
	require.NoError(t, err)
	assert.False(t, denied)
}
