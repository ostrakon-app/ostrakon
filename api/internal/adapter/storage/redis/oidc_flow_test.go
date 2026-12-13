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

func newTestOIDCFlowStore(t *testing.T) (*redisadapter.OIDCFlowStore, *miniredis.Miniredis, *goredis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return redisadapter.NewOIDCFlowStore(client), mr, client
}

func TestOIDCFlowStore_SaveThenTakeIsSingleUse(t *testing.T) {
	store, _, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()
	flow := port.OIDCFlow{
		Provider: "keycloak", Mode: port.OIDCModeLink, Nonce: "n", CodeVerifier: "v",
		AccountID: uuid.New(), SessionID: uuid.New(),
	}
	require.NoError(t, store.SaveFlow(ctx, "state-1", flow, time.Minute))

	got, err := store.TakeFlow(ctx, "state-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, flow, *got)

	again, err := store.TakeFlow(ctx, "state-1")
	require.NoError(t, err)
	assert.Nil(t, again, "a state is single use")
}

func TestOIDCFlowStore_TakeUnknownAndExpired(t *testing.T) {
	store, mr, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()

	got, err := store.TakeFlow(ctx, "nope")
	require.NoError(t, err)
	assert.Nil(t, got)

	require.NoError(t, store.SaveFlow(ctx, "s", port.OIDCFlow{Provider: "p", Mode: port.OIDCModeLogin}, time.Minute))
	mr.FastForward(2 * time.Minute)
	got, err = store.TakeFlow(ctx, "s")
	require.NoError(t, err)
	assert.Nil(t, got, "an expired flow is gone")
}

func TestOIDCFlowStore_StepUp(t *testing.T) {
	store, mr, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()
	sid := uuid.New()

	has, err := store.HasStepUp(ctx, sid)
	require.NoError(t, err)
	assert.False(t, has)

	require.NoError(t, store.MarkStepUp(ctx, sid, 5*time.Minute))
	has, err = store.HasStepUp(ctx, sid)
	require.NoError(t, err)
	assert.True(t, has)

	other, err := store.HasStepUp(ctx, uuid.New())
	require.NoError(t, err)
	assert.False(t, other, "a mark belongs to one session")

	mr.FastForward(6 * time.Minute)
	has, err = store.HasStepUp(ctx, sid)
	require.NoError(t, err)
	assert.False(t, has, "the mark expires")
}

func TestOIDCFlowStore_StepUpRejectsNilSession(t *testing.T) {
	store, _, client := newTestOIDCFlowStore(t)
	ctx := context.Background()

	assert.Error(t, store.MarkStepUp(ctx, uuid.Nil, time.Minute))
	keys, err := client.Keys(ctx, "*").Result()
	require.NoError(t, err)
	assert.Empty(t, keys, "nothing is written for the nil session")

	// A mark planted under the nil id by any other means is still not honored.
	require.NoError(t, client.Set(ctx, "oidc:stepup:"+uuid.Nil.String(), "1", time.Minute).Err())
	has, err := store.HasStepUp(ctx, uuid.Nil)
	require.NoError(t, err)
	assert.False(t, has)
}

func TestOIDCFlowStore_FailsClosedWhenRedisIsDown(t *testing.T) {
	store, _, client := newTestOIDCFlowStore(t)
	ctx := context.Background()
	require.NoError(t, client.Close())

	assert.Error(t, store.SaveFlow(ctx, "s", port.OIDCFlow{Provider: "p"}, time.Minute))
	got, err := store.TakeFlow(ctx, "s")
	assert.Error(t, err)
	assert.Nil(t, got)
	assert.Error(t, store.MarkStepUp(ctx, uuid.New(), time.Minute))
	has, err := store.HasStepUp(ctx, uuid.New())
	assert.Error(t, err, "a Redis failure is an error, never false, nil")
	assert.False(t, has)
}
