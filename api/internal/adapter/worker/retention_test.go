package worker_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/worker"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

func TestRetentionWorker_DeletesExpiredTenantInvitationsOnly(t *testing.T) {
	ctx := context.Background()
	invitations := mock.NewMockTenantInvitationRepository()
	tenantID, createdBy := uuid.New(), uuid.New()
	expired := factory.NewTenantInvitationBuilder().WithTenantID(tenantID).WithCreatedBy(createdBy).AsExpired().Build()
	valid := factory.ValidTenantInvitation(tenantID, createdBy)
	require.NoError(t, invitations.Create(ctx, expired))
	require.NoError(t, invitations.Create(ctx, valid))

	w := worker.NewRetentionWorker(mock.NewMockEventRepository(), mock.NewMockRefreshTokenRepository(), time.Hour).
		WithTenantInvitationRepo(invitations)
	w.Start()
	require.Eventually(t, func() bool {
		got, err := invitations.GetByID(ctx, expired.ID)
		return err == nil && got == nil
	}, 5*time.Second, 5*time.Millisecond, "the expired invitation is purged")
	w.Stop()

	kept, err := invitations.GetByID(ctx, valid.ID)
	require.NoError(t, err)
	assert.NotNil(t, kept, "a valid invitation is kept")
}

// blockingEventRepo blocks DeleteExpired until its context is cancelled.
type blockingEventRepo struct {
	*mock.MockEventRepository
	started   chan struct{}
	cancelled atomic.Bool
}

func (r *blockingEventRepo) DeleteExpired(ctx context.Context) (int64, error) {
	close(r.started)
	<-ctx.Done()
	r.cancelled.Store(true)
	return 0, ctx.Err()
}

func TestRetentionWorker_StopAbortsAndWaitsForRunInFlight(t *testing.T) {
	events := &blockingEventRepo{MockEventRepository: mock.NewMockEventRepository(), started: make(chan struct{})}
	w := worker.NewRetentionWorker(events, mock.NewMockRefreshTokenRepository(), time.Hour)
	w.Start()
	select {
	case <-events.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first run did not start")
	}

	done := make(chan struct{})
	go func() {
		w.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop blocked on the run in flight")
	}
	assert.True(t, events.cancelled.Load(), "Stop cancels the run in flight and waits for it")
}
