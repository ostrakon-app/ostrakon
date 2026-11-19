package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/worker"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

func TestAccountPurgeWorker_PurgesOnlyPendingAccounts(t *testing.T) {
	ctx := context.Background()
	repo := mock.NewMockAccountRepository()
	live := factory.ValidAccount()
	pending := factory.ValidAccount()
	require.NoError(t, repo.Create(ctx, live))
	require.NoError(t, repo.Create(ctx, pending))
	require.NoError(t, repo.RequestDeletion(ctx, pending.ID))

	w := worker.NewAccountPurgeWorker(repo, time.Hour)
	w.Start()
	// The first cycle runs asynchronously at start: wait for its effect.
	require.Eventually(t, func() bool {
		gone, err := repo.GetByID(ctx, pending.ID)
		return err == nil && gone == nil
	}, 5*time.Second, 5*time.Millisecond, "the pending account is purged")
	w.Stop()

	kept, err := repo.GetByID(ctx, live.ID)
	require.NoError(t, err)
	assert.NotNil(t, kept, "a live account is never purged")
}
