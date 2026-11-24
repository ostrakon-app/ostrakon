package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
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

		// A public trigger with public events: the transfer must reset both.
		trigger := factory.NewTriggerBuilder().WithAccountID(account.ID).AsPublic().WithAllowPublicEvents(true).Build()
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
		assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
		assert.False(t, got.AllowPublicEvents)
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
		assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
		assert.False(t, got.AllowPublicEvents)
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

		// A public tenant trigger with public events: the transfer must reset both.
		trigger := factory.TenantTrigger(tenant.ID, account.ID)
		trigger.Visibility = domain.VisibilityPublic
		trigger.AllowPublicEvents = true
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
		assert.False(t, got.AllowPublicEvents)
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
		assert.False(t, got.AllowPublicEvents)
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

// TestTenantServiceDeleteStreams covers BEC-178: the deletion is one repository
// call, and the stream notifications follow the commit only. Every member gets
// close-tenant whatever transfer_triggers says, transferred triggers are
// revoked toward the owner, and a failed deletion tells nobody.
func TestTenantServiceDeleteStreams(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*TenantService, *domain.Account, *domain.Tenant, *mock.MockTenantRepository, *mock.MockStreamRegistry) {
		t.Helper()
		accountRepo := mock.NewMockAccountRepository()
		tenantRepo := mock.NewMockTenantRepository()
		memberRepo := mock.NewMockTenantMemberRepository()

		owner := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(ctx, owner))
		tenant := factory.ValidTenant(owner.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))

		streams := mock.NewMockStreamRegistry()
		svc := NewTenantService(tenantRepo, memberRepo, mock.NewMockTenantInvitationRepository(), accountRepo).
			WithStreamRegistry(streams)
		return svc, owner, tenant, tenantRepo, streams
	}

	for _, transfer := range []bool{true, false} {
		name := "delete triggers"
		if transfer {
			name = "transfer triggers"
		}
		t.Run(name+": closes every member and revokes transferred triggers", func(t *testing.T) {
			svc, owner, tenant, tenantRepo, streams := setup(t)
			member := uuid.New()
			first, second := uuid.New(), uuid.New()
			deletion := &port.TenantDeletion{OwnerID: owner.ID, MemberIDs: []uuid.UUID{owner.ID, member}}
			if transfer {
				deletion.TransferredTriggerIDs = []uuid.UUID{first, second}
			} else {
				deletion.DeletedTriggerIDs = []uuid.UUID{first, second}
			}
			tenantRepo.Deletion = deletion

			require.NoError(t, svc.Delete(ctx, owner.ID, tenant.ID, transfer))

			assert.Equal(t, []mock.DeleteWithTriggersCall{{TenantID: tenant.ID, TransferTriggers: transfer}}, tenantRepo.DeleteWithTriggersCalls)
			assert.ElementsMatch(t, []mock.TenantStreamClose{
				{AccountID: owner.ID, TenantID: tenant.ID},
				{AccountID: member, TenantID: tenant.ID},
			}, streams.ClosedTenants())

			revocations := streams.Revocations()
			require.Len(t, revocations, 2)
			// Transferred triggers now belong to the owner's account; deleted ones
			// are revoked against the tenant that no longer grants access, so they
			// leave the unscoped streams too (BEC-184).
			wantType, wantOwner := domain.OwnerTypeTenant, tenant.ID
			if transfer {
				wantType, wantOwner = domain.OwnerTypeAccount, owner.ID
			}
			for _, r := range revocations {
				assert.Equal(t, wantType, r.OwnerType)
				assert.Equal(t, wantOwner, r.OwnerID)
			}
			assert.ElementsMatch(t, []uuid.UUID{first, second},
				[]uuid.UUID{revocations[0].TriggerID, revocations[1].TriggerID})
		})
	}

	t.Run("failed deletion emits nothing and keeps the tenant", func(t *testing.T) {
		svc, owner, tenant, tenantRepo, streams := setup(t)
		tenantRepo.Deletion = &port.TenantDeletion{OwnerID: owner.ID, MemberIDs: []uuid.UUID{owner.ID}, TransferredTriggerIDs: []uuid.UUID{uuid.New()}}
		tenantRepo.DeleteWithTriggersErr = errors.New("boom")

		err := svc.Delete(ctx, owner.ID, tenant.ID, true)

		require.Error(t, err)
		assert.Empty(t, streams.ClosedTenants())
		assert.Empty(t, streams.Revocations())
		got, getErr := tenantRepo.GetByID(ctx, tenant.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, got)
	})

	t.Run("transfer name conflict surfaces the sentinel with the names and emits nothing", func(t *testing.T) {
		svc, owner, tenant, tenantRepo, streams := setup(t)
		tenantRepo.DeleteWithTriggersErr = fmt.Errorf("wrapped: %w", &port.TransferNameConflictError{Names: []string{"a", "b"}})

		err := svc.Delete(ctx, owner.ID, tenant.ID, true)

		require.ErrorIs(t, err, ErrTransferNameConflict)
		var conflict *TransferNameConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Equal(t, []string{"a", "b"}, conflict.Names)
		assert.Empty(t, streams.ClosedTenants())
		assert.Empty(t, streams.Revocations())
	})

	t.Run("non-owner is refused before anything runs", func(t *testing.T) {
		svc, _, tenant, tenantRepo, streams := setup(t)
		outsider := uuid.New()

		require.Error(t, svc.Delete(ctx, outsider, tenant.ID, false))
		assert.Empty(t, tenantRepo.DeleteWithTriggersCalls)
		assert.Empty(t, streams.ClosedTenants())
	})
}

// TestTenantServiceDeleteEmitsAfterCommit pins the ordering: no notification is
// sent while the repository transaction is still open.
func TestTenantServiceDeleteEmitsAfterCommit(t *testing.T) {
	ctx := context.Background()
	accountRepo := mock.NewMockAccountRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	owner := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(ctx, owner))

	mockRepo := mock.NewMockTenantRepository()
	tenant := factory.ValidTenant(owner.ID)
	require.NoError(t, mockRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))
	mockRepo.Deletion = &port.TenantDeletion{
		OwnerID:               owner.ID,
		MemberIDs:             []uuid.UUID{owner.ID},
		TransferredTriggerIDs: []uuid.UUID{uuid.New()},
	}

	streams := mock.NewMockStreamRegistry()
	repo := &orderedTenantRepo{MockTenantRepository: mockRepo, streams: streams}
	svc := NewTenantService(repo, memberRepo, mock.NewMockTenantInvitationRepository(), accountRepo).
		WithStreamRegistry(streams)

	require.NoError(t, svc.Delete(ctx, owner.ID, tenant.ID, true))

	assert.Equal(t, 0, repo.emittedAtDelete, "nothing may be emitted before the deletion commits")
	assert.Len(t, streams.Revocations(), 1)
	assert.Len(t, streams.ClosedTenants(), 1)
}

// orderedTenantRepo records how many notifications were emitted when the
// deletion ran.
type orderedTenantRepo struct {
	*mock.MockTenantRepository
	streams         *mock.MockStreamRegistry
	emittedAtDelete int
}

func (r *orderedTenantRepo) DeleteWithTriggers(ctx context.Context, id uuid.UUID, transfer bool) (*port.TenantDeletion, error) {
	r.emittedAtDelete = len(r.streams.Revocations()) + len(r.streams.ClosedTenants())
	return r.MockTenantRepository.DeleteWithTriggers(ctx, id, transfer)
}
