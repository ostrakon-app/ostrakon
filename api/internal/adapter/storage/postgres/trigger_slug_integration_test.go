//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/storage/postgres"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/testhelpers"
)

func newSlugTrigger(owner uuid.UUID, name string, slug *string) *domain.Trigger {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.Trigger{
		ID: uuid.New(), AccountID: owner, OwnerType: domain.OwnerTypeAccount, OwnerID: owner, CreatedBy: owner,
		Name: name, Slug: slug, Tags: []string{}, Visibility: domain.VisibilityPrivate,
		EventMode: domain.EventModeBoth, CreatedAt: now, UpdatedAt: now,
	}
}

// The slug index is global while SlugExists is owner-scoped: a slug held by
// another owner, or lost to a concurrent create, must surface as
// port.ErrTriggerSlugTaken (never a raw 23505), and only for the slug index.
func TestTriggerRepository_SlugUniqueViolationMapping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	repo := postgres.NewTriggerRepository(db.DB)

	a := newIntegrationAccount(t, accountRepo, "slug-a")
	b := newIntegrationAccount(t, accountRepo, "slug-b")
	slug := "taken-" + uuid.NewString()[:8]
	require.NoError(t, repo.Create(ctx, newSlugTrigger(a.ID, "first", &slug)))

	t.Run("create with a slug held by another owner", func(t *testing.T) {
		err := repo.Create(ctx, newSlugTrigger(b.ID, "other", &slug))
		assert.ErrorIs(t, err, port.ErrTriggerSlugTaken)
	})

	t.Run("update to a slug held by another owner", func(t *testing.T) {
		tr := newSlugTrigger(b.ID, "to-rename", nil)
		require.NoError(t, repo.Create(ctx, tr))
		tr.Slug = &slug
		assert.ErrorIs(t, repo.Update(ctx, tr), port.ErrTriggerSlugTaken)
	})

	t.Run("name violation is not mapped to the slug error", func(t *testing.T) {
		err := repo.Create(ctx, newSlugTrigger(a.ID, "first", nil))
		require.Error(t, err)
		assert.NotErrorIs(t, err, port.ErrTriggerSlugTaken)
	})

	t.Run("concurrent creates with the same slug give ErrSlugExists, never a raw error", func(t *testing.T) {
		svc := service.NewTriggerService(repo, accountRepo)
		raceSlug := "race-" + uuid.NewString()[:8]
		const n = 8
		errs := make([]error, n)
		accounts := make([]*domain.Account, n)
		for i := range accounts {
			accounts[i] = newIntegrationAccount(t, accountRepo, "slug-race")
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = svc.Create(ctx, accounts[i].ID, nil, "race", &raceSlug, nil, nil, nil, nil, false, nil, nil, nil, nil)
			}()
		}
		close(start)
		wg.Wait()
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
				continue
			}
			assert.ErrorIs(t, err, service.ErrSlugExists)
		}
		assert.Equal(t, 1, ok, "exactly one create wins")
	})
}
