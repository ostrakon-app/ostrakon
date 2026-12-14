package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	redisadapter "github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/redis"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

func newTestDeviceStore(t *testing.T) (*redisadapter.DeviceGrantStore, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return redisadapter.NewDeviceGrantStore(client), mr
}

func pendingGrant() port.DeviceGrant {
	now := time.Now().UTC().Truncate(time.Second)
	return port.DeviceGrant{
		Status: port.DeviceStatusPending, IP: "198.51.100.9", UserAgent: "ostra/0.9.0",
		CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute),
	}
}

func TestDeviceGrantStore_CodesAreHashedKeys(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	require.NoError(t, store.Create(context.Background(), "devhash", "userhash", pendingGrant(), 10*time.Minute))
	assert.ElementsMatch(t, []string{"device:code:devhash", "device:user:userhash"}, mr.Keys())
	assert.Equal(t, 10*time.Minute, mr.TTL("device:code:devhash"))
	assert.Equal(t, 10*time.Minute, mr.TTL("device:user:userhash"))
}

func TestDeviceGrantStore_DecideIsSingleAndKeepsTTL(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	ctx := context.Background()
	require.NoError(t, store.Create(ctx, "dev", "usr", pendingGrant(), 10*time.Minute))

	got, err := store.PeekByUserCode(ctx, "usr")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "198.51.100.9", got.IP)

	mr.FastForward(4 * time.Minute)
	account := uuid.New()
	ok, err := store.Decide(ctx, "usr", port.DeviceStatusApproved, account)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, 6*time.Minute, mr.TTL("device:code:dev"), "the decision does not extend the life")

	ok, err = store.Decide(ctx, "usr", port.DeviceStatusDenied, uuid.Nil)
	require.NoError(t, err)
	assert.False(t, ok, "single decision")
	got, err = store.PeekByUserCode(ctx, "usr")
	require.NoError(t, err)
	assert.Nil(t, got, "a decided code cannot be looked up")

	grant, slow, err := store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	assert.False(t, slow)
	require.NotNil(t, grant)
	assert.Equal(t, port.DeviceStatusApproved, grant.Status)
	assert.Equal(t, account, grant.AccountID)

	// Another poller meanwhile sees a grant being issued, never the approval.
	grant, _, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	require.NotNil(t, grant)
	assert.Equal(t, port.DeviceStatusIssuing, grant.Status)

	require.NoError(t, store.Finish(ctx, "dev"))
	grant, _, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	assert.Nil(t, grant, "a finished grant is gone")
}

func TestDeviceGrantStore_ReleaseLetsTheNextPollRetry(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	ctx := context.Background()
	account := uuid.New()
	require.NoError(t, store.Create(ctx, "dev", "usr", pendingGrant(), 10*time.Minute))
	ok, err := store.Decide(ctx, "usr", port.DeviceStatusApproved, account)
	require.NoError(t, err)
	require.True(t, ok)

	grant, _, err := store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	require.NotNil(t, grant)
	assert.Equal(t, port.DeviceStatusApproved, grant.Status, "the first poll claims it")

	require.NoError(t, store.Release(ctx, "dev"))
	grant, _, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	require.NotNil(t, grant)
	assert.Equal(t, port.DeviceStatusApproved, grant.Status, "released: the approval is still there")
	assert.Equal(t, account, grant.AccountID)
	assert.Equal(t, 10*time.Minute, mr.TTL("device:code:dev"))
}

func TestDeviceGrantStore_DecideLeavesADecidedGrantAlone(t *testing.T) {
	store, _ := newTestDeviceStore(t)
	ctx := context.Background()
	account := uuid.New()
	require.NoError(t, store.Create(ctx, "dev", "usr", pendingGrant(), 10*time.Minute))
	ok, _ := store.Decide(ctx, "usr", port.DeviceStatusApproved, account)
	require.True(t, ok)

	// A second user key pointing at the same grant cannot overwrite the decision.
	require.NoError(t, store.Create(ctx, "dev", "usr2", func() port.DeviceGrant {
		g := pendingGrant()
		g.Status = port.DeviceStatusApproved
		g.AccountID = account
		return g
	}(), 10*time.Minute))
	ok, err := store.Decide(ctx, "usr2", port.DeviceStatusDenied, uuid.Nil)
	require.NoError(t, err)
	assert.False(t, ok)
	grant, _, err := store.Poll(ctx, "dev", time.Second)
	require.NoError(t, err)
	assert.Equal(t, port.DeviceStatusApproved, grant.Status)
}

func TestDeviceGrantStore_DecideExpired(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	ctx := context.Background()
	require.NoError(t, store.Create(ctx, "dev", "usr", pendingGrant(), time.Minute))
	mr.FastForward(2 * time.Minute)
	ok, err := store.Decide(ctx, "usr", port.DeviceStatusApproved, uuid.New())
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, mr.Keys(), "an expired grant is not resurrected")

	// The user key outliving the device key must not resurrect it either.
	require.NoError(t, store.Create(ctx, "dev2", "usr2", pendingGrant(), time.Minute))
	mr.Del("device:code:dev2")
	ok, err = store.Decide(ctx, "usr2", port.DeviceStatusApproved, uuid.New())
	require.NoError(t, err)
	assert.False(t, ok)
	assert.False(t, mr.Exists("device:code:dev2"))
}

func TestDeviceGrantStore_PollSlowDown(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	ctx := context.Background()

	grant, slow, err := store.Poll(ctx, "unknown", 5*time.Second)
	require.NoError(t, err)
	assert.Nil(t, grant)
	assert.False(t, slow)
	assert.False(t, mr.Exists("device:poll:unknown"), "polling an unknown code writes nothing")

	require.NoError(t, store.Create(ctx, "dev", "usr", pendingGrant(), 10*time.Minute))
	grant, slow, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	require.NotNil(t, grant)
	assert.False(t, slow)
	assert.Equal(t, 5*time.Second, mr.TTL("device:poll:dev"))

	_, slow, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	assert.True(t, slow, "polled again within the interval")

	mr.FastForward(6 * time.Second)
	_, slow, err = store.Poll(ctx, "dev", 5*time.Second)
	require.NoError(t, err)
	assert.False(t, slow)
}

func TestDeviceGrantStore_RedisDownIsAnError(t *testing.T) {
	store, mr := newTestDeviceStore(t)
	mr.Close()
	ctx := context.Background()
	assert.Error(t, store.Create(ctx, "d", "u", pendingGrant(), time.Minute))
	_, err := store.PeekByUserCode(ctx, "u")
	assert.Error(t, err)
	_, err = store.Decide(ctx, "u", port.DeviceStatusDenied, uuid.Nil)
	assert.Error(t, err)
	_, _, err = store.Poll(ctx, "d", time.Second)
	assert.Error(t, err)
}
