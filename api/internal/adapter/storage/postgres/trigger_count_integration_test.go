//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestTriggerRepository_CountByOwner covers BEC-169: the tenant trigger quota
// counts only the triggers owned by the given owner scope. Tenant-owned and
// account-owned triggers must not bleed into each other's counts, and
// system-owned triggers sharing an owner_id must be excluded by owner_type.
func TestTriggerRepository_CountByOwner(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "count-by-owner")

	tenantA := domain.NewTenant(owner.ID, "Counted", "counted-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantA))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenantA.ID, owner.ID, domain.TenantRoleOwner, nil)))

	tenantB := domain.NewTenant(owner.ID, "Sparse", "sparse-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantB))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenantB.ID, owner.ID, domain.TenantRoleOwner, nil)))

	// Tenant A: two tenant-owned triggers.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantA.ID, uuid.Nil, owner.ID, "tenant-a1", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantA.ID, uuid.Nil, owner.ID, "tenant-a2", domain.VisibilityPrivate)

	// Tenant B: one tenant-owned trigger.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantB.ID, uuid.Nil, owner.ID, "tenant-b1", domain.VisibilityPrivate)

	// Account-owned trigger: excluded from tenant counts and vice versa.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "account-owned", domain.VisibilityPrivate)

	// System-owned trigger pointing at tenant A's id: excluded by owner_type.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeSystem, tenantA.ID, uuid.Nil, owner.ID, "system-owned", domain.VisibilityPublic)

	t.Run("counts only the tenant's own triggers", func(t *testing.T) {
		count, err := triggerRepo.CountByOwner(ctx, string(domain.OwnerTypeTenant), tenantA.ID)
		require.NoError(t, err)
		assert.Equal(t, 2, count)
	})

	t.Run("counts account-owned triggers independently", func(t *testing.T) {
		count, err := triggerRepo.CountByOwner(ctx, string(domain.OwnerTypeAccount), owner.ID)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("returns zero for an owner with no triggers", func(t *testing.T) {
		count, err := triggerRepo.CountByOwner(ctx, string(domain.OwnerTypeTenant), uuid.New())
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})
}
