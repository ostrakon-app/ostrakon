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
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestTriggerService_Create_TenantOwnership verifies the migration 027
// invariant end to end: a trigger created through the tenant-owner create path
// is persisted with owner_type = 'tenant', owner_id = the tenant, and
// account_id = the reserved zero account (never the creator's account id).
func TestTriggerService_Create_TenantOwnership(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)

	account := newIntegrationAccount(t, accountRepo, "create-owner")
	tenant := domain.NewTenant(account.ID, "Create tenant", "create-owner-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, account.ID, domain.TenantRoleOwner, nil)))

	svc := service.NewTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo).WithTenantRepo(tenantRepo)
	trigger, err := svc.Create(
		ctx, account.ID, &service.OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenant.ID}, "tenant-trigger",
		nil, nil, nil, nil,
		nil, false, nil, nil, nil, nil,
	)
	require.NoError(t, err)

	assert.Equal(t, domain.OwnerTypeTenant, trigger.OwnerType)
	assert.Equal(t, tenant.ID, trigger.OwnerID)
	assert.Equal(t, uuid.Nil, trigger.AccountID)

	var storedAccountID uuid.UUID
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT account_id FROM triggers WHERE id = $1`, trigger.ID).Scan(&storedAccountID))
	assert.Equal(t, uuid.Nil, storedAccountID)
}
