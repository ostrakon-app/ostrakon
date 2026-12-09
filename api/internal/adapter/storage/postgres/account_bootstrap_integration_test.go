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

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func bootstrapCandidate() *domain.Account {
	tag := uuid.NewString()[:8]
	username := "boot-" + tag
	email := username + "@example.test"
	hash := "bootstrap-hash"
	return &domain.Account{
		ID:           uuid.New(),
		Username:     &username,
		Email:        &email,
		PasswordHash: &hash,
		Plan:         domain.PlanFree,
		CreatedAt:    time.Now().UTC().Truncate(time.Microsecond),
	}
}

// TestAccountRepository_CreateBootstrap_ConcurrentFirstRegistrations runs on a
// migrated database: the reserved system account (migration 019, plan admin) is
// already there and must not count as an account.
func TestAccountRepository_CreateBootstrap_ConcurrentFirstRegistrations(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	// Widen the race window: every insert holds its transaction open for a while
	// before commit, so without the advisory lock all racers would see an empty
	// instance before the first one commits.
	_, err := db.Pool.Exec(ctx, `
		CREATE FUNCTION slow_account_insert() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_sleep(0.3); RETURN NEW; END $$;
		CREATE TRIGGER slow_account_insert BEFORE INSERT ON accounts
		FOR EACH ROW EXECUTE FUNCTION slow_account_insert();`)
	require.NoError(t, err)

	const racers = 4
	accounts := make([]*domain.Account, racers)
	for i := range accounts {
		accounts[i] = bootstrapCandidate()
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, racers)
	for i := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = repo.CreateBootstrap(ctx, accounts[i])
		}()
	}
	close(start)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	var admins int
	require.NoError(t, db.Pool.QueryRow(ctx,
		`SELECT count(*) FROM accounts WHERE plan = 'admin' AND id <> $1`, uuid.Nil).Scan(&admins))
	assert.Equal(t, 1, admins, "concurrent first registrations must yield exactly one admin")

	// The in-memory plan matches what was stored.
	inMemoryAdmins := 0
	for _, a := range accounts {
		got, err := repo.GetByID(ctx, a.ID)
		require.NoError(t, err)
		assert.Equal(t, a.Plan, got.Plan)
		if a.Plan == domain.PlanAdmin {
			inMemoryAdmins++
		}
	}
	assert.Equal(t, 1, inMemoryAdmins)

	// Once an account exists, the next registration is a plain one.
	later := bootstrapCandidate()
	require.NoError(t, repo.CreateBootstrap(ctx, later))
	assert.Equal(t, domain.PlanFree, later.Plan)

	// Duplicate username or email maps to port sentinel errors.
	dupUser := bootstrapCandidate()
	dupUser.Username = later.Username
	assert.ErrorIs(t, repo.CreateBootstrap(ctx, dupUser), port.ErrUsernameTaken)

	dupEmail := bootstrapCandidate()
	dupEmail.Email = later.Email
	assert.ErrorIs(t, repo.CreateBootstrap(ctx, dupEmail), port.ErrEmailTaken)
}

func TestAccountRepository_HasAccountOnPlans(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	repo := postgres.NewAccountRepository(db.DB)

	// Fresh migrated DB: only the reserved system account (plan admin).
	got, err := repo.HasAccountOnPlans(ctx, domain.PaidPlans())
	require.NoError(t, err)
	assert.False(t, got)
	got, err = repo.HasAccountOnPlans(ctx, []domain.PlanTier{domain.PlanAdmin})
	require.NoError(t, err)
	assert.False(t, got, "the system account never counts")

	for _, plan := range []domain.PlanTier{domain.PlanFree, domain.PlanAdmin} {
		a := bootstrapCandidate()
		a.Plan = plan
		require.NoError(t, repo.Create(ctx, a))
	}
	got, err = repo.HasAccountOnPlans(ctx, domain.PaidPlans())
	require.NoError(t, err)
	assert.False(t, got, "free and admin accounts are not paid")

	for _, plan := range domain.PaidPlans() {
		t.Run(string(plan), func(t *testing.T) {
			a := bootstrapCandidate()
			a.Plan = plan
			require.NoError(t, repo.Create(ctx, a))
			got, err := repo.HasAccountOnPlans(ctx, domain.PaidPlans())
			require.NoError(t, err)
			assert.True(t, got)
			got, err = repo.HasAccountOnPlans(ctx, []domain.PlanTier{plan})
			require.NoError(t, err)
			assert.True(t, got)
		})
	}
}

func TestTenantRepository_HasTenantOnPlans(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	got, err := tenantRepo.HasTenantOnPlans(ctx, domain.PaidPlans())
	require.NoError(t, err)
	assert.False(t, got, "no tenant yet")

	owner := newIntegrationAccount(t, accountRepo, "tenant-plan-owner") // free
	newTenant := func(plan domain.PlanTier) *domain.Tenant {
		tenant := domain.NewTenant(owner.ID, "org", "org-"+uuid.NewString()[:8], nil)
		tenant.Plan = plan
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		return tenant
	}

	newTenant(domain.PlanFree)
	got, err = tenantRepo.HasTenantOnPlans(ctx, domain.PaidPlans())
	require.NoError(t, err)
	assert.False(t, got, "a free tenant is not paid")

	for _, plan := range domain.PaidPlans() {
		t.Run(string(plan), func(t *testing.T) {
			tenant := newTenant(plan)
			got, err := tenantRepo.HasTenantOnPlans(ctx, domain.PaidPlans())
			require.NoError(t, err)
			assert.True(t, got, "paid tenant with a free owner")
			accountPaid, err := accountRepo.HasAccountOnPlans(ctx, domain.PaidPlans())
			require.NoError(t, err)
			assert.False(t, accountPaid, "the owner stays free")

			require.NoError(t, tenantRepo.Delete(ctx, tenant.ID))
			got, err = tenantRepo.HasTenantOnPlans(ctx, domain.PaidPlans())
			require.NoError(t, err)
			assert.False(t, got, "a deleted tenant no longer counts")
		})
	}
}
