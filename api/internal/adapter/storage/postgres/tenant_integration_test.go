//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// TestTenantRepository_TriggerCountAndColor covers BEC-130: the tenant reads
// carry the tenant-owned trigger count and the display colour. The count comes
// from a scalar subquery, so it must filter on owner_type and stay correlated
// to the right tenant row.
func TestTenantRepository_TriggerCountAndColor(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "tenant-count-owner")

	// Tenant A: two tenant-owned triggers count.
	tenantA := domain.NewTenant(owner.ID, "Counted", "counted-"+uuid.NewString()[:8], nil)
	tenantA.Color = "#6366f1"
	require.NoError(t, tenantRepo.Create(ctx, tenantA))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenantA.ID, owner.ID, domain.TenantRoleOwner, nil)))

	// Tenant B: a single trigger, so a subquery correlated to the wrong tenant
	// shows up as a wrong count on one of the two rows.
	tenantB := domain.NewTenant(owner.ID, "Sparse", "sparse-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantB))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenantB.ID, owner.ID, domain.TenantRoleOwner, nil)))

	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantA.ID, uuid.Nil, owner.ID, "tenant-a1", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantA.ID, uuid.Nil, owner.ID, "tenant-a2", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantB.ID, uuid.Nil, owner.ID, "tenant-b1", domain.VisibilityPrivate)

	// Account-owned: excluded by owner_id alone.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "account-owned", domain.VisibilityPrivate)

	// System-owned but pointing at tenant A: legal under 027 (account_id is the
	// zero account) and excluded only by the owner_type predicate. Without that
	// predicate this trigger would be counted for tenant A.
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeSystem, tenantA.ID, uuid.Nil, owner.ID, "system-owned", domain.VisibilityPublic)

	t.Run("detail counts only tenant-owned triggers", func(t *testing.T) {
		got, err := tenantRepo.GetByID(ctx, tenantA.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, 2, got.TriggerCount)
	})

	t.Run("list counts each tenant independently", func(t *testing.T) {
		tenants, err := tenantRepo.GetByAccountID(ctx, owner.ID)
		require.NoError(t, err)
		require.Len(t, tenants, 2)

		counts := make(map[uuid.UUID]int, len(tenants))
		for _, tenant := range tenants {
			counts[tenant.ID] = tenant.TriggerCount
		}
		assert.Equal(t, 2, counts[tenantA.ID])
		assert.Equal(t, 1, counts[tenantB.ID])
	})

	t.Run("color round-trips through create and read", func(t *testing.T) {
		got, err := tenantRepo.GetByID(ctx, tenantA.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "#6366f1", got.Color)
	})

	t.Run("color defaults to empty", func(t *testing.T) {
		got, err := tenantRepo.GetByID(ctx, tenantB.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "", got.Color)
	})
}
