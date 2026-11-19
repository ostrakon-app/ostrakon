package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

func setupGroupService(groupRepo *mock.MockGroupRepository, triggerRepo *mock.MockTriggerRepository, eventRepo *mock.MockEventRepository) *GroupService {
	return NewGroupService(groupRepo, triggerRepo, eventRepo)
}

func TestGroupService_ListByOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("personal returns only account-owned groups", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo)

		accountID := uuid.New()
		tenantID := uuid.New()

		personal := domain.NewGroup(accountID, "personal", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(ctx, personal))
		require.NoError(t, groupRepo.Create(ctx, domain.NewTenantGroup(tenantID, "tenant", "#00ff00", "folder")))

		got, err := svc.ListByOwner(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: accountID})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, personal.ID, got[0].ID)
	})

	t.Run("tenant returns only that tenant's groups", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		accountID := uuid.New()
		tenantA := uuid.New()
		tenantB := uuid.New()

		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantA, accountID, domain.TenantRoleMember)))

		require.NoError(t, groupRepo.Create(ctx, domain.NewGroup(accountID, "personal", "#ff0000", "server")))
		tenantAGroup := domain.NewTenantGroup(tenantA, "tenant-a", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(ctx, tenantAGroup))
		require.NoError(t, groupRepo.Create(ctx, domain.NewTenantGroup(tenantB, "tenant-b", "#0000ff", "folder")))

		got, err := svc.ListByOwner(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantA})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, tenantAGroup.ID, got[0].ID)
	})

	t.Run("non-member gets forbidden", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		accountID := uuid.New()
		tenantID := uuid.New()

		got, err := svc.ListByOwner(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID})
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})
}

func TestGroupService_Create(t *testing.T) {
	ctx := context.Background()

	t.Run("creates a personal group by default", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo)

		accountID := uuid.New()

		group, err := svc.Create(ctx, accountID, nil, "personal", "#ff0000", "server")
		require.NoError(t, err)
		assert.Equal(t, domain.OwnerTypeAccount, group.OwnerType)
		assert.Equal(t, accountID, group.OwnerID)
	})

	t.Run("creates a tenant-owned group for a member", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		accountID := uuid.New()
		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, accountID, domain.TenantRoleMember)))

		group, err := svc.Create(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID}, "tenant", "#00ff00", "folder")
		require.NoError(t, err)
		assert.Equal(t, domain.OwnerTypeTenant, group.OwnerType)
		assert.Equal(t, tenantID, group.OwnerID)
	})

	t.Run("non-member gets forbidden", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		accountID := uuid.New()

		group, err := svc.Create(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: uuid.New()}, "tenant", "#00ff00", "folder")
		assert.Nil(t, group)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})

	t.Run("duplicate name within tenant is rejected", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo).WithTenantMemberRepo(memberRepo)

		accountID := uuid.New()
		tenantID := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, accountID, domain.TenantRoleMember)))
		require.NoError(t, groupRepo.Create(ctx, domain.NewTenantGroup(tenantID, "taken", "#00ff00", "folder")))

		group, err := svc.Create(ctx, accountID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID}, "taken", "#00ff00", "folder")
		assert.Nil(t, group)
		assert.ErrorIs(t, err, ErrGroupNameExists)
	})
}

func TestGroupService_GetTriggersForOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("returns triggers of a tenant-owned group", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo)

		accountID := uuid.New()
		tenantID := uuid.New()

		group := domain.NewTenantGroup(tenantID, "tenant-group", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(ctx, group))

		trigger := factory.TenantTrigger(tenantID, accountID)
		trigger.GroupID = &group.ID
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		got, err := svc.GetTriggersForOwner(ctx, group.ID, domain.OwnerTypeTenant, tenantID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, trigger.ID, got[0].ID)
	})

	t.Run("returns not found for a mismatched owner", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		eventRepo := mock.NewMockEventRepository()
		svc := setupGroupService(groupRepo, triggerRepo, eventRepo)

		accountID := uuid.New()
		tenantID := uuid.New()

		group := domain.NewTenantGroup(tenantID, "tenant-group", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(ctx, group))

		got, err := svc.GetTriggersForOwner(ctx, group.ID, domain.OwnerTypeAccount, accountID)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrGroupNotFound)
	})
}

func TestGroupService_GetTriggers_OwnerAware(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*GroupService, *mock.MockTenantMemberRepository, *domain.Group, uuid.UUID, []*domain.Trigger) {
		t.Helper()
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupGroupService(groupRepo, triggerRepo, mock.NewMockEventRepository()).WithTenantMemberRepo(memberRepo)

		tenantID := uuid.New()
		creator := uuid.New()
		group := domain.NewTenantGroup(tenantID, "org", "#00ff00", "folder")
		require.NoError(t, groupRepo.Create(ctx, group))

		triggers := make([]*domain.Trigger, 0, 2)
		for i := 0; i < 2; i++ {
			trigger := factory.TenantTrigger(tenantID, creator)
			trigger.GroupID = &group.ID
			require.NoError(t, triggerRepo.Create(ctx, trigger))
			triggers = append(triggers, trigger)
		}
		return svc, memberRepo, group, tenantID, triggers
	}

	t.Run("tenant member gets the tenant's triggers", func(t *testing.T) {
		svc, memberRepo, group, tenantID, triggers := setup(t)
		member := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, member, domain.TenantRoleMember)))

		got, err := svc.GetTriggers(ctx, member, group.ID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.ElementsMatch(t, []uuid.UUID{triggers[0].ID, triggers[1].ID}, []uuid.UUID{got[0].ID, got[1].ID})
	})

	t.Run("non-member gets not found", func(t *testing.T) {
		svc, _, group, _, _ := setup(t)

		got, err := svc.GetTriggers(ctx, uuid.New(), group.ID)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrGroupNotFound)
	})

	t.Run("personal group still resolves to the account's triggers", func(t *testing.T) {
		groupRepo := mock.NewMockGroupRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		svc := setupGroupService(groupRepo, triggerRepo, mock.NewMockEventRepository())

		accountID := uuid.New()
		group := domain.NewGroup(accountID, "mine", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(ctx, group))
		trigger := factory.ValidTrigger(accountID)
		trigger.GroupID = &group.ID
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		got, err := svc.GetTriggers(ctx, accountID, group.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)

		got, err = svc.GetTriggers(ctx, uuid.New(), group.ID)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrGroupNotFound)
	})
}

func TestGroupService_GetManageableByID(t *testing.T) {
	ctx := context.Background()

	groupRepo := mock.NewMockGroupRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	svc := setupGroupService(groupRepo, mock.NewMockTriggerRepository(), mock.NewMockEventRepository()).WithTenantMemberRepo(memberRepo)

	tenantID := uuid.New()
	group := domain.NewTenantGroup(tenantID, "org", "#00ff00", "folder")
	require.NoError(t, groupRepo.Create(ctx, group))

	roles := map[domain.TenantRole]bool{
		domain.TenantRoleOwner:  true,
		domain.TenantRoleAdmin:  true,
		domain.TenantRoleMember: true,
		domain.TenantRoleViewer: false,
	}
	for role, canManage := range roles {
		accountID := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, accountID, role)))

		got, err := svc.GetByIDForAccount(ctx, group.ID, accountID)
		require.NoError(t, err, "%s reads", role)
		assert.Equal(t, group.ID, got.ID)

		got, err = svc.GetManageableByID(ctx, group.ID, accountID)
		if canManage {
			require.NoError(t, err, "%s manages", role)
			assert.Equal(t, group.ID, got.ID)
		} else {
			assert.ErrorIs(t, err, ErrGroupNotFound, "%s must not manage", role)
		}
	}

	_, err := svc.GetByIDForAccount(ctx, group.ID, uuid.New())
	assert.ErrorIs(t, err, ErrGroupNotFound)
	_, err = svc.GetManageableByID(ctx, group.ID, uuid.New())
	assert.ErrorIs(t, err, ErrGroupNotFound)

	t.Run("without a member repository a tenant group is refused", func(t *testing.T) {
		bare := setupGroupService(groupRepo, mock.NewMockTriggerRepository(), mock.NewMockEventRepository())
		_, err := bare.GetManageableByID(ctx, group.ID, uuid.New())
		assert.ErrorIs(t, err, ErrGroupNotFound)
	})
}
