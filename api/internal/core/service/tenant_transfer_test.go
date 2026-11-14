package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
)

func newTransferService(
	accountRepo *mock.MockAccountRepository,
	tenantRepo *mock.MockTenantRepository,
	memberRepo *mock.MockTenantMemberRepository,
	triggerRepo *mock.MockTriggerRepository,
) *TenantService {
	return NewTenantService(tenantRepo, memberRepo, mock.NewMockTenantInvitationRepository(), accountRepo).
		WithTriggerRepo(triggerRepo)
}

// TestTenantServiceTransferTriggerToTenant covers the account -> tenant path.
// Transfer changes ownership, so only admin/owner may receive triggers.
func TestTenantServiceTransferTriggerToTenant(t *testing.T) {
	setup := func(t *testing.T, role domain.TenantRole) (*TenantService, *domain.Account, *domain.Tenant, *domain.Trigger, *mock.MockTriggerRepository) {
		t.Helper()
		ctx := context.Background()

		accountRepo := mock.NewMockAccountRepository()
		tenantRepo := mock.NewMockTenantRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerRepo := mock.NewMockTriggerRepository()

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(ctx, account))

		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))

		member := factory.ValidTenantMember(tenant.ID, account.ID, role)
		require.NoError(t, memberRepo.Create(ctx, member))

		trigger := factory.ValidTrigger(account.ID)
		groupID := uuid.New()
		trigger.GroupID = &groupID
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		svc := newTransferService(accountRepo, tenantRepo, memberRepo, triggerRepo)
		return svc, account, tenant, trigger, triggerRepo
	}

	t.Run("member cannot transfer", func(t *testing.T) {
		svc, account, tenant, trigger, triggerRepo := setup(t, domain.TenantRoleMember)

		err := svc.TransferTriggerToTenant(context.Background(), account.ID, trigger.ID, tenant.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeAccount, got.OwnerType)
		assert.Equal(t, account.ID, got.OwnerID)
	})

	t.Run("admin can transfer", func(t *testing.T) {
		svc, account, tenant, trigger, triggerRepo := setup(t, domain.TenantRoleAdmin)

		err := svc.TransferTriggerToTenant(context.Background(), account.ID, trigger.ID, tenant.ID)
		assert.NoError(t, err)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeTenant, got.OwnerType)
		assert.Equal(t, tenant.ID, got.OwnerID)
		assert.Equal(t, uuid.Nil, got.AccountID)
		assert.Equal(t, domain.VisibilityTenant, got.Visibility)
		assert.Nil(t, got.GroupID)
	})

	t.Run("owner can transfer", func(t *testing.T) {
		svc, account, tenant, trigger, triggerRepo := setup(t, domain.TenantRoleOwner)

		err := svc.TransferTriggerToTenant(context.Background(), account.ID, trigger.ID, tenant.ID)
		assert.NoError(t, err)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeTenant, got.OwnerType)
		assert.Equal(t, tenant.ID, got.OwnerID)
		assert.Equal(t, uuid.Nil, got.AccountID)
		assert.Equal(t, domain.VisibilityTenant, got.Visibility)
		assert.Nil(t, got.GroupID)
	})
}

// TestTenantServiceTransferTriggerToAccount covers the tenant -> account path.
// Transfer changes ownership, so only admin/owner may transfer out, and the
// target account must exist.
func TestTenantServiceTransferTriggerToAccount(t *testing.T) {
	setup := func(t *testing.T, role domain.TenantRole, withTarget bool) (*TenantService, *domain.Account, *domain.Account, *domain.Trigger, *mock.MockTriggerRepository) {
		t.Helper()
		ctx := context.Background()

		accountRepo := mock.NewMockAccountRepository()
		tenantRepo := mock.NewMockTenantRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerRepo := mock.NewMockTriggerRepository()

		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(ctx, account))

		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))

		member := factory.ValidTenantMember(tenant.ID, account.ID, role)
		require.NoError(t, memberRepo.Create(ctx, member))

		trigger := factory.TenantTrigger(tenant.ID, account.ID)
		groupID := uuid.New()
		trigger.GroupID = &groupID
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		target := factory.ValidAccount()
		if withTarget {
			require.NoError(t, accountRepo.Create(ctx, target))
		}

		svc := newTransferService(accountRepo, tenantRepo, memberRepo, triggerRepo)
		return svc, account, target, trigger, triggerRepo
	}

	t.Run("member cannot transfer", func(t *testing.T) {
		svc, account, target, trigger, triggerRepo := setup(t, domain.TenantRoleMember, true)

		err := svc.TransferTriggerToAccount(context.Background(), account.ID, trigger.ID, target.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeTenant, got.OwnerType)
	})

	t.Run("admin can transfer", func(t *testing.T) {
		svc, account, target, trigger, triggerRepo := setup(t, domain.TenantRoleAdmin, true)

		err := svc.TransferTriggerToAccount(context.Background(), account.ID, trigger.ID, target.ID)
		assert.NoError(t, err)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeAccount, got.OwnerType)
		assert.Equal(t, target.ID, got.OwnerID)
		assert.Equal(t, target.ID, got.AccountID)
		assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
		assert.Nil(t, got.GroupID)
	})

	t.Run("owner can transfer", func(t *testing.T) {
		svc, account, target, trigger, triggerRepo := setup(t, domain.TenantRoleOwner, true)

		err := svc.TransferTriggerToAccount(context.Background(), account.ID, trigger.ID, target.ID)
		assert.NoError(t, err)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeAccount, got.OwnerType)
		assert.Equal(t, target.ID, got.OwnerID)
		assert.Equal(t, target.ID, got.AccountID)
		assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
		assert.Nil(t, got.GroupID)
	})

	t.Run("non-existent target account rejected", func(t *testing.T) {
		svc, account, target, trigger, triggerRepo := setup(t, domain.TenantRoleAdmin, false)
		_ = target // never seeded into accountRepo

		err := svc.TransferTriggerToAccount(context.Background(), account.ID, trigger.ID, target.ID)
		assert.ErrorIs(t, err, ErrAccountNotFound)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeTenant, got.OwnerType)
	})

	t.Run("member rejected before target lookup", func(t *testing.T) {
		svc, account, target, trigger, triggerRepo := setup(t, domain.TenantRoleMember, false)
		_ = target // never seeded into accountRepo

		err := svc.TransferTriggerToAccount(context.Background(), account.ID, trigger.ID, target.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)
		assert.NotErrorIs(t, err, ErrAccountNotFound)

		got, _ := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NotNil(t, got)
		assert.Equal(t, domain.OwnerTypeTenant, got.OwnerType)
	})
}
