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

// TestTenantServiceTransferRevokesTriggerStreams covers BEC-176: after a
// committed transfer, the open streams that lose access are told about the new
// owner, and a rejected transfer tells nobody.
func TestTenantServiceTransferRevokesTriggerStreams(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T, role domain.TenantRole) (*TenantService, *domain.Account, *domain.Account, *domain.Tenant, *mock.MockStreamRegistry, *mock.MockTriggerRepository) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		tenantRepo := mock.NewMockTenantRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		triggerRepo := mock.NewMockTriggerRepository()

		account := factory.ValidAccount()
		target := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(ctx, account))
		require.NoError(t, accountRepo.Create(ctx, target))

		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, role)))

		streams := mock.NewMockStreamRegistry()
		svc := newTransferService(accountRepo, tenantRepo, memberRepo, triggerRepo).WithStreamRegistry(streams)
		return svc, account, target, tenant, streams, triggerRepo
	}

	t.Run("tenant to account", func(t *testing.T) {
		svc, account, target, tenant, streams, triggerRepo := setup(t, domain.TenantRoleAdmin)
		trigger := factory.TenantTrigger(tenant.ID, account.ID)
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		require.NoError(t, svc.TransferTriggerToAccount(ctx, account.ID, trigger.ID, target.ID))

		assert.Equal(t, []mock.TriggerRevocation{
			{TriggerID: trigger.ID, OwnerType: domain.OwnerTypeAccount, OwnerID: target.ID},
		}, streams.Revocations())
	})

	t.Run("account to tenant", func(t *testing.T) {
		svc, account, _, tenant, streams, triggerRepo := setup(t, domain.TenantRoleAdmin)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		require.NoError(t, svc.TransferTriggerToTenant(ctx, account.ID, trigger.ID, tenant.ID))

		assert.Equal(t, []mock.TriggerRevocation{
			{TriggerID: trigger.ID, OwnerType: domain.OwnerTypeTenant, OwnerID: tenant.ID},
		}, streams.Revocations())
	})

	t.Run("rejected transfer revokes nothing", func(t *testing.T) {
		svc, account, target, tenant, streams, triggerRepo := setup(t, domain.TenantRoleMember)
		trigger := factory.TenantTrigger(tenant.ID, account.ID)
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		require.Error(t, svc.TransferTriggerToAccount(ctx, account.ID, trigger.ID, target.ID))

		assert.Empty(t, streams.Revocations())
	})
}

// TestTenantServiceDeleteTransferRevokesTriggerStreams covers the organization
// deletion path: every transferred trigger is revoked toward the owner.
func TestTenantServiceDeleteTransferRevokesTriggerStreams(t *testing.T) {
	ctx := context.Background()
	accountRepo := mock.NewMockAccountRepository()
	tenantRepo := mock.NewMockTenantRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	triggerRepo := mock.NewMockTriggerRepository()

	owner := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(ctx, owner))
	tenant := factory.ValidTenant(owner.ID)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))

	first := factory.TenantTrigger(tenant.ID, owner.ID)
	second := factory.TenantTrigger(tenant.ID, owner.ID)
	require.NoError(t, triggerRepo.Create(ctx, first))
	require.NoError(t, triggerRepo.Create(ctx, second))

	streams := mock.NewMockStreamRegistry()
	deleting := &orderedTenantRepo{MockTenantRepository: tenantRepo, streams: streams}
	svc := NewTenantService(deleting, memberRepo, mock.NewMockTenantInvitationRepository(), accountRepo).
		WithTriggerRepo(triggerRepo).WithStreamRegistry(streams)

	require.NoError(t, svc.Delete(ctx, owner.ID, tenant.ID, true))

	assert.Equal(t, 2, deleting.revokedAtDelete,
		"every revocation must be emitted once the triggers are transferred, before the tenant row is deleted")

	revocations := streams.Revocations()
	require.Len(t, revocations, 2)
	for _, r := range revocations {
		assert.Equal(t, domain.OwnerTypeAccount, r.OwnerType)
		assert.Equal(t, owner.ID, r.OwnerID)
	}
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID},
		[]uuid.UUID{revocations[0].TriggerID, revocations[1].TriggerID})
}

// orderedTenantRepo records how many revocations were emitted when the tenant
// was deleted.
type orderedTenantRepo struct {
	*mock.MockTenantRepository
	streams         *mock.MockStreamRegistry
	revokedAtDelete int
}

func (r *orderedTenantRepo) Delete(ctx context.Context, id uuid.UUID) error {
	r.revokedAtDelete = len(r.streams.Revocations())
	return r.MockTenantRepository.Delete(ctx, id)
}
