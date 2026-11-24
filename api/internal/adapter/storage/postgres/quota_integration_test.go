//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// batchBuffer is an IngestBuffer that keeps what the service pushes.
type batchBuffer struct {
	mu     sync.Mutex
	events []*domain.Event
}

func (b *batchBuffer) Push(e *domain.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, e)
	return nil
}

func (b *batchBuffer) BufferLen() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events)
}

func newQuotaTrigger(t *testing.T, db *testhelpers.TestDB, public bool) *domain.Trigger {
	t.Helper()
	accountRepo := postgres.NewAccountRepository(db.DB)
	owner := newIntegrationAccount(t, accountRepo, "quota")
	now := time.Now().UTC().Truncate(time.Microsecond)
	trigger := &domain.Trigger{
		ID: uuid.New(), AccountID: owner.ID, OwnerType: domain.OwnerTypeAccount, OwnerID: owner.ID, CreatedBy: owner.ID,
		Name: "quota-" + uuid.NewString()[:8], Tags: []string{}, Visibility: domain.VisibilityPrivate,
		EventMode: domain.EventModeBoth, CreatedAt: now, UpdatedAt: now,
	}
	if public {
		trigger.Visibility = domain.VisibilityPublic
		trigger.AllowPublicEvents = true
	}
	require.NoError(t, postgres.NewTriggerRepository(db.DB).Create(context.Background(), trigger))
	return trigger
}

// runTogether releases every job at once through a barrier, no sleeps.
func runTogether(jobs ...func()) {
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	for _, job := range jobs {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			job()
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
}

func TestPublicEventQuotaRepository_IncrementByNAndCheck(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewPublicEventQuotaRepository(db.DB)

	t.Run("first batch without a row is accepted per the defaults", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 5)
		require.NoError(t, err)
		assert.Equal(t, 5, got)

		quota, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		require.NotNil(t, quota)
		assert.Equal(t, 5, quota.CurrentHourly)
		assert.Equal(t, 5, quota.CurrentDaily)
	})

	t.Run("non positive n grants nothing and writes nothing", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 0)
		require.NoError(t, err)
		assert.Equal(t, 0, got)

		quota, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Nil(t, quota)
	})

	t.Run("unlimited quota grants everything", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		require.NoError(t, repo.Upsert(ctx, domain.NewPublicEventQuota(trigger.ID, 0, 0)))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 500)
		require.NoError(t, err)
		assert.Equal(t, 500, got)
	})

	t.Run("partial availability grants only the remainder", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		quota := domain.NewPublicEventQuota(trigger.ID, 10, 0)
		quota.CurrentHourly = 7
		require.NoError(t, repo.Upsert(ctx, quota))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 8)
		require.NoError(t, err)
		assert.Equal(t, 3, got)

		stored, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, 10, stored.CurrentHourly)
		assert.Equal(t, 3, stored.CurrentDaily)
	})

	t.Run("the tighter of the hourly and daily limits wins", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		require.NoError(t, repo.Upsert(ctx, domain.NewPublicEventQuota(trigger.ID, 100, 4)))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 9)
		require.NoError(t, err)
		assert.Equal(t, 4, got)
	})

	t.Run("saturated quota grants zero without error", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		quota := domain.NewPublicEventQuota(trigger.ID, 5, 0)
		quota.CurrentHourly = 5
		require.NoError(t, repo.Upsert(ctx, quota))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 3)
		require.NoError(t, err)
		assert.Equal(t, 0, got)

		stored, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, 5, stored.CurrentHourly)
	})

	t.Run("expired windows reset", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		quota := domain.NewPublicEventQuota(trigger.ID, 5, 5)
		quota.CurrentHourly = 5
		quota.CurrentDaily = 5
		quota.LastHourlyReset = time.Now().Add(-2 * time.Hour)
		quota.LastDailyReset = time.Now().Add(-48 * time.Hour)
		require.NoError(t, repo.Upsert(ctx, quota))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 3)
		require.NoError(t, err)
		assert.Equal(t, 3, got)

		stored, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, 3, stored.CurrentHourly)
		assert.Equal(t, 3, stored.CurrentDaily)
		assert.WithinDuration(t, time.Now(), stored.LastHourlyReset, time.Minute)
		assert.WithinDuration(t, time.Now(), stored.LastDailyReset, time.Minute)
	})

	t.Run("only the hourly window resets when the daily one is still open", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		quota := domain.NewPublicEventQuota(trigger.ID, 5, 6)
		quota.CurrentHourly = 5
		quota.CurrentDaily = 5
		quota.LastHourlyReset = time.Now().Add(-2 * time.Hour)
		require.NoError(t, repo.Upsert(ctx, quota))

		got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 4)
		require.NoError(t, err)
		assert.Equal(t, 1, got, "daily has one slot left")
	})

	t.Run("two concurrent batches never exceed the capacity", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		require.NoError(t, repo.Upsert(ctx, domain.NewPublicEventQuota(trigger.ID, 10, 0)))

		var granted [2]int
		var errs [2]error
		runTogether(
			func() { granted[0], errs[0] = repo.IncrementByNAndCheck(ctx, trigger.ID, 8) },
			func() { granted[1], errs[1] = repo.IncrementByNAndCheck(ctx, trigger.ID, 8) },
		)
		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		assert.Equal(t, 10, granted[0]+granted[1])

		stored, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, 10, stored.CurrentHourly)
		assert.Equal(t, 10, stored.CurrentDaily)
	})

	t.Run("concurrent first batches on a missing row stay exact", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)

		var total atomic.Int64
		var failed atomic.Int64
		jobs := make([]func(), 6)
		for i := range jobs {
			jobs[i] = func() {
				got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 4)
				if err != nil {
					failed.Add(1)
					return
				}
				total.Add(int64(got))
			}
		}
		runTogether(jobs...)
		assert.Zero(t, failed.Load())
		assert.EqualValues(t, 24, total.Load(), "unlimited by default")

		stored, err := repo.GetByTriggerID(ctx, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, 24, stored.CurrentHourly)
	})

	t.Run("single events racing a batch never overrun", func(t *testing.T) {
		trigger := newQuotaTrigger(t, db, true)
		require.NoError(t, repo.Upsert(ctx, domain.NewPublicEventQuota(trigger.ID, 10, 0)))

		var granted atomic.Int64
		var failed atomic.Int64
		jobs := []func(){
			func() {
				got, err := repo.IncrementByNAndCheck(ctx, trigger.ID, 8)
				if err != nil {
					failed.Add(1)
					return
				}
				granted.Add(int64(got))
			},
		}
		for range 8 {
			jobs = append(jobs, func() {
				ok, err := repo.IncrementAndCheck(ctx, trigger.ID)
				if err != nil {
					failed.Add(1)
					return
				}
				if ok {
					granted.Add(1)
				}
			})
		}
		runTogether(jobs...)
		assert.Zero(t, failed.Load())
		// 8 batch slots + 8 singles compete for 10: every slot the batch did not
		// take goes to a single event, and none beyond the limit.
		assert.LessOrEqual(t, granted.Load(), int64(10))
	})
}

// A public batch must reach the real quota repository: the mock never saw the
// SQL, which is how the uuid = text failure shipped.
func TestEventService_IngestPublicBatch_RealQuotaRepository(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	quotaRepo := postgres.NewPublicEventQuotaRepository(db.DB)
	buffer := &batchBuffer{}
	svc := service.NewEventService(buffer, postgres.NewTriggerRepository(db.DB), postgres.NewAccountRepository(db.DB), nil, quotaRepo)

	batch := func(n int) []json.RawMessage {
		events := make([]json.RawMessage, n)
		for i := range events {
			events[i] = json.RawMessage(`{"k":"v"}`)
		}
		return events
	}

	trigger := newQuotaTrigger(t, db, true)
	require.NoError(t, quotaRepo.Upsert(ctx, domain.NewPublicEventQuota(trigger.ID, 5, 0)))

	accepted, err := svc.IngestPublicBatch(ctx, trigger.ID, batch(3), service.IngestOptions{})
	require.NoError(t, err)
	assert.Equal(t, 3, accepted)

	accepted, err = svc.IngestPublicBatch(ctx, trigger.ID, batch(4), service.IngestOptions{})
	require.NoError(t, err)
	assert.Equal(t, 2, accepted, "only the remainder is accepted")

	_, err = svc.IngestPublicBatch(ctx, trigger.ID, batch(1), service.IngestOptions{})
	assert.ErrorIs(t, err, service.ErrQuotaExceeded)
	assert.Equal(t, 5, buffer.BufferLen())

	// No quota row yet: the first batch goes through on the defaults.
	fresh := newQuotaTrigger(t, db, true)
	accepted, err = svc.IngestPublicBatch(ctx, fresh.ID, batch(2), service.IngestOptions{})
	require.NoError(t, err)
	assert.Equal(t, 2, accepted)
}
