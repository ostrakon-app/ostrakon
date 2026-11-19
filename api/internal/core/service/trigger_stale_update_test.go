package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

func TestTriggerService_UpdateIfUnmodified(t *testing.T) {
	setup := func(t *testing.T) (*TriggerService, *mock.MockTriggerRepository, *mock.MockStreamRegistry, *domain.Account, *domain.Trigger) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		streams := mock.NewMockStreamRegistry()
		svc := setupTriggerService(triggerRepo, accountRepo).WithStreamRegistry(streams)
		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.NewTriggerBuilder().WithAccountID(account.ID).WithName("locked").Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))
		return svc, triggerRepo, streams, account, trigger
	}

	t.Run("second update with the same version is refused and the first one is kept", func(t *testing.T) {
		svc, repo, _, account, trigger := setup(t)
		version := trigger.UpdatedAt
		first, second := "first", "second"

		_, err := svc.UpdateIfUnmodified(context.Background(), account.ID, trigger.ID, &version,
			&first, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)

		updated, err := svc.UpdateIfUnmodified(context.Background(), account.ID, trigger.ID, &version,
			&second, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrTriggerStale)

		stored, err := repo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, "first", stored.Name)
	})

	t.Run("stale public write after going private leaves the trigger private", func(t *testing.T) {
		svc, repo, streams, account, trigger := setup(t)
		public, private := "public", "private"
		_, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, &public, nil, nil, nil, nil, nil)
		require.NoError(t, err)

		// A form loaded while the trigger was public, still holding that version.
		stale, err := repo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		staleVersion := stale.UpdatedAt

		_, err = svc.UpdateIfUnmodified(context.Background(), account.ID, trigger.ID, &staleVersion,
			nil, nil, nil, nil, nil, &private, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		revocations := len(streams.Revocations())

		updated, err := svc.UpdateIfUnmodified(context.Background(), account.ID, trigger.ID, &staleVersion,
			nil, nil, nil, nil, nil, &public, nil, nil, nil, nil, nil)
		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrTriggerStale)

		stored, err := repo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, stored.Visibility)
		assert.Len(t, streams.Revocations(), revocations)
	})

	t.Run("update without a version still applies", func(t *testing.T) {
		svc, _, _, account, trigger := setup(t)
		name := "renamed"
		updated, err := svc.Update(context.Background(), account.ID, trigger.ID,
			&name, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "renamed", updated.Name)
	})
}

// microsecondTriggerRepo stores a truncated copy on Create, like Postgres does.
type microsecondTriggerRepo struct{ *mock.MockTriggerRepository }

func (r microsecondTriggerRepo) Create(ctx context.Context, trigger *domain.Trigger) error {
	stored := *trigger
	stored.CreatedAt = stored.CreatedAt.Truncate(time.Microsecond)
	stored.UpdatedAt = stored.UpdatedAt.Truncate(time.Microsecond)
	return r.MockTriggerRepository.Create(ctx, &stored)
}

func TestTriggerService_CreatedUpdatedAtIsReusableAsVersion(t *testing.T) {
	triggerRepo := mock.NewMockTriggerRepository()
	accountRepo := mock.NewMockAccountRepository()
	svc := NewTriggerService(microsecondTriggerRepo{triggerRepo}, accountRepo)
	account := seedAccount(accountRepo, domain.PlanFree)

	created, err := svc.Create(context.Background(), account.ID, nil, "round-trip",
		nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
	require.NoError(t, err)

	// What a client sees: updated_at serialized, then sent back verbatim as version.
	raw, err := json.Marshal(created.UpdatedAt)
	require.NoError(t, err)
	var version time.Time
	require.NoError(t, json.Unmarshal(raw, &version))

	renamed := "renamed"
	updated, err := svc.UpdateIfUnmodified(context.Background(), account.ID, created.ID, &version,
		&renamed, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Name)
}
