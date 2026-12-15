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
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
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

func TestOIDCFlowStore_CLICodeIsSingleUseAndExpires(t *testing.T) {
	store, mr, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()
	code := port.OIDCCLICode{
		AccountID: uuid.New(), Provider: "keycloak", Challenge: "c", RedirectURI: "http://127.0.0.1:53412/",
		Event: domain.LoginEventOIDCLogin,
	}
	require.NoError(t, store.SaveCLICode(ctx, "hash-1", code, 60*time.Second))
	assert.Equal(t, 60*time.Second, mr.TTL("oidc:cli:code:hash-1"))

	got, err := store.TakeCLICode(ctx, "hash-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, code, *got)

	again, err := store.TakeCLICode(ctx, "hash-1")
	require.NoError(t, err)
	assert.Nil(t, again, "a code works once")

	require.NoError(t, store.SaveCLICode(ctx, "hash-2", code, 60*time.Second))
	mr.FastForward(61 * time.Second)
	expired, err := store.TakeCLICode(ctx, "hash-2")
	require.NoError(t, err)
	assert.Nil(t, expired)
}

func TestOIDCFlowStore_CLICodeRedisDownFailsClosed(t *testing.T) {
	store, mr, _ := newTestOIDCFlowStore(t)
	mr.Close()
	ctx := context.Background()

	assert.Error(t, store.SaveCLICode(ctx, "h", port.OIDCCLICode{}, time.Minute))
	got, err := store.TakeCLICode(ctx, "h")
	assert.Error(t, err)
	assert.Nil(t, got)
}

func TestOIDCFlowStore_CLIFlowFieldsRoundTrip(t *testing.T) {
	store, _, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()
	flow := port.OIDCFlow{
		Provider: "keycloak", Mode: port.OIDCModeCLI, Nonce: "n", CodeVerifier: "v",
		RedirectURI: "http://127.0.0.1:53412/", CodeChallenge: "ch", CLIState: "st",
	}
	require.NoError(t, store.SaveFlow(ctx, "s", flow, time.Minute))
	got, err := store.TakeFlow(ctx, "s")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, flow, *got)
}

func TestOIDCFlowStore_PendingCLI(t *testing.T) {
	store, mr, _ := newTestOIDCFlowStore(t)
	ctx := context.Background()
	p := port.OIDCCLIPending{
		AccountID: uuid.New(), Provider: "keycloak", RedirectURI: "http://127.0.0.1:53412/", CLIState: "st",
		Challenge: "ch", Event: domain.LoginEventOIDCSignup, CreatedAt: time.Now().UTC().Truncate(time.Second),
		ClientIP: "203.0.113.9", ClientUserAgent: "ostra/1.0", BinderHash: "bh",
	}
	require.NoError(t, store.SavePendingCLI(ctx, "h1", p, 5*time.Minute))
	assert.Equal(t, 5*time.Minute, mr.TTL("oidc:cli:pending:h1"))

	t.Run("get does not consume", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			got, err := store.GetPendingCLI(ctx, "h1")
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, p, *got)
		}
	})

	t.Run("take is single use", func(t *testing.T) {
		got, err := store.TakePendingCLI(ctx, "h1")
		require.NoError(t, err)
		require.NotNil(t, got)
		again, err := store.TakePendingCLI(ctx, "h1")
		require.NoError(t, err)
		assert.Nil(t, again)
		gone, err := store.GetPendingCLI(ctx, "h1")
		require.NoError(t, err)
		assert.Nil(t, gone)
	})

	t.Run("it expires", func(t *testing.T) {
		require.NoError(t, store.SavePendingCLI(ctx, "h2", p, 5*time.Minute))
		mr.FastForward(5*time.Minute + time.Second)
		got, err := store.GetPendingCLI(ctx, "h2")
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("redis down fails closed", func(t *testing.T) {
		mr.Close()
		assert.Error(t, store.SavePendingCLI(ctx, "h", p, time.Minute))
		got, err := store.GetPendingCLI(ctx, "h")
		assert.Error(t, err)
		assert.Nil(t, got)
		got, err = store.TakePendingCLI(ctx, "h")
		assert.Error(t, err)
		assert.Nil(t, got)
	})
}
