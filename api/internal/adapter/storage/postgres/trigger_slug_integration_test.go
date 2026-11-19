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

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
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

// uq_triggers_owner_name is per owner: a lost race or a move onto an owner that
// already holds the name must surface as port.ErrTriggerNameTaken on Create and
// Update (rename and owner transfer), and as ErrTriggerNameExists via the service.
func TestTriggerRepository_NameUniqueViolationMapping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	repo := postgres.NewTriggerRepository(db.DB)

	a := newIntegrationAccount(t, accountRepo, "name-a")
	b := newIntegrationAccount(t, accountRepo, "name-b")
	require.NoError(t, repo.Create(ctx, newSlugTrigger(a.ID, "dup", nil)))

	t.Run("create with a name the owner holds", func(t *testing.T) {
		err := repo.Create(ctx, newSlugTrigger(a.ID, "dup", nil))
		assert.ErrorIs(t, err, port.ErrTriggerNameTaken)
		assert.NotErrorIs(t, err, port.ErrTriggerSlugTaken)
	})

	t.Run("update to a name the owner holds", func(t *testing.T) {
		tr := newSlugTrigger(a.ID, "other-name", nil)
		require.NoError(t, repo.Create(ctx, tr))
		tr.Name = "dup"
		assert.ErrorIs(t, repo.Update(ctx, tr), port.ErrTriggerNameTaken)
	})

	t.Run("transfer to an owner that holds the name", func(t *testing.T) {
		tr := newSlugTrigger(b.ID, "dup", nil)
		require.NoError(t, repo.Create(ctx, tr))
		tr.OwnerID, tr.AccountID = a.ID, a.ID
		assert.ErrorIs(t, repo.Update(ctx, tr), port.ErrTriggerNameTaken)
	})

	t.Run("slug violation still maps to the slug error", func(t *testing.T) {
		slug := "keep-" + uuid.NewString()[:8]
		require.NoError(t, repo.Create(ctx, newSlugTrigger(a.ID, "s1", &slug)))
		err := repo.Create(ctx, newSlugTrigger(b.ID, "s2", &slug))
		assert.ErrorIs(t, err, port.ErrTriggerSlugTaken)
		assert.NotErrorIs(t, err, port.ErrTriggerNameTaken)
	})

	t.Run("concurrent creates with the same owner and name give one success, rest ErrTriggerNameExists", func(t *testing.T) {
		svc := service.NewTriggerService(repo, accountRepo)
		owner := newIntegrationAccount(t, accountRepo, "name-race")
		const n = 8
		errs := make([]error, n)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = svc.Create(ctx, owner.ID, nil, "race-name", nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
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
			assert.ErrorIs(t, err, service.ErrTriggerNameExists)
		}
		assert.Equal(t, 1, ok, "exactly one create wins")
	})
}

// BEC-196: UpdateIfUnmodified only writes when updated_at still matches, at the
// column's microsecond precision (the version survives a Go time round trip).
func TestTriggerRepository_UpdateIfUnmodified(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	repo := postgres.NewTriggerRepository(db.DB)

	a := newIntegrationAccount(t, accountRepo, "lock-a")
	tr := newSlugTrigger(a.ID, "locked", nil)
	require.NoError(t, repo.Create(ctx, tr))

	stored, err := repo.GetByID(ctx, tr.ID)
	require.NoError(t, err)
	version := stored.UpdatedAt

	first := *stored
	first.Name = "first"
	require.NoError(t, repo.UpdateIfUnmodified(ctx, &first, version))
	assert.True(t, first.UpdatedAt.After(version), "new version is returned")

	second := *stored
	second.Name = "second"
	assert.ErrorIs(t, repo.UpdateIfUnmodified(ctx, &second, version), port.ErrTriggerStale)

	got, err := repo.GetByID(ctx, tr.ID)
	require.NoError(t, err)
	assert.Equal(t, "first", got.Name)
	assert.True(t, got.UpdatedAt.Equal(first.UpdatedAt))
}
