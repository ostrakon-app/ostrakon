package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func setupTriggerService(triggerRepo *mock.MockTriggerRepository, accountRepo *mock.MockAccountRepository) *TriggerService {
	return NewTriggerService(triggerRepo, accountRepo)
}

func seedAccount(accountRepo *mock.MockAccountRepository, plan domain.PlanTier) *domain.Account {
	account := factory.NewAccountBuilder().WithPlan(plan).Build()
	if err := accountRepo.Create(context.Background(), account); err != nil {
		panic(fmt.Sprintf("failed to seed account: %v", err))
	}
	return account
}

// --- Create ---

func TestTriggerService_Create(t *testing.T) {
	t.Run("creates trigger successfully", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "my-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, "my-trigger", trigger.Name)
		assert.Equal(t, account.ID, trigger.OwnerID)
		assert.Equal(t, domain.OwnerTypeAccount, trigger.OwnerType)
		assert.Equal(t, domain.VisibilityPrivate, trigger.Visibility)

		// Verify persisted
		stored, err := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.NotNil(t, stored)
	})

	t.Run("returns error when trigger limit reached", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		// Free plan allows 5 triggers. Pre-create 5.
		for i := 0; i < 5; i++ {
			tr := factory.ValidTrigger(account.ID)
			tr.Name = fmt.Sprintf("trigger-%d", i)
			require.NoError(t, triggerRepo.Create(context.Background(), tr))
		}

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "one-too-many",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTriggerLimitReached)
	})

	t.Run("returns error for duplicate name", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		// Create first trigger
		existing := factory.ValidTrigger(account.ID)
		existing.Name = "unique-name"
		require.NoError(t, triggerRepo.Create(context.Background(), existing))

		// Try to create with same name
		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "unique-name",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
	})

	t.Run("returns error for invalid event mode", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		invalidMode := "invalid-mode"
		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "trigger",
			nil, nil, nil, nil,
			nil, false, nil, &invalidMode, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrInvalidEventMode)
	})

	t.Run("returns error when account not found", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		trigger, err := svc.Create(
			context.Background(), uuid.New(), nil, "trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})

	t.Run("public tag is an ordinary tag", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "tagged-trigger",
			nil, []string{"public"}, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, trigger.Visibility)
		assert.Equal(t, []string{"public"}, trigger.Tags)
	})

	t.Run("creates a public trigger from the visibility field", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		vis := "public"
		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "public-trigger",
			nil, nil, nil, nil,
			&vis, true, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPublic, trigger.Visibility)
		assert.True(t, trigger.AllowPublicEvents)
	})

	t.Run("rejects an unknown visibility", func(t *testing.T) {
		for _, vis := range []string{"tenant", "internal", ""} {
			triggerRepo := mock.NewMockTriggerRepository()
			accountRepo := mock.NewMockAccountRepository()
			svc := setupTriggerService(triggerRepo, accountRepo)

			account := seedAccount(accountRepo, domain.PlanFree)

			trigger, err := svc.Create(
				context.Background(), account.ID, nil, "bad-visibility",
				nil, nil, nil, nil,
				&vis, false, nil, nil, nil, nil,
			)

			assert.Nil(t, trigger, vis)
			assert.ErrorIs(t, err, ErrInvalidVisibility, vis)
		}
	})

	t.Run("rejects public events on a private trigger", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "private-with-events",
			nil, nil, nil, nil,
			nil, true, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrPublicEventsRequiresPublic)
	})

	t.Run("accepts valid event modes", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		for _, mode := range []string{"click", "batch", "both"} {
			m := mode
			trigger, err := svc.Create(
				context.Background(), account.ID, nil, fmt.Sprintf("trigger-%s", mode),
				nil, nil, nil, nil,
				nil, false, nil, &m, nil, nil,
			)

			require.NoError(t, err)
			assert.Equal(t, domain.EventMode(mode), trigger.EventMode)
		}
	})
}

func TestTriggerService_Create_WithGroup(t *testing.T) {
	t.Run("assigns group when owned by the account", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		groupRepo := mock.NewMockGroupRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "grouped-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, &group.ID,
		)

		require.NoError(t, err)
		require.NotNil(t, trigger.GroupID)
		assert.Equal(t, group.ID, *trigger.GroupID)
	})

	t.Run("rejects group owned by another account", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		groupRepo := mock.NewMockGroupRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		foreignGroup := domain.NewGroup(uuid.New(), "foreign", "#ff0000", "server")
		require.NoError(t, groupRepo.Create(context.Background(), foreignGroup))

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "grouped-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, &foreignGroup.ID,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrGroupOwnerMismatch)
	})

	t.Run("rejects non-existent group", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		groupRepo := mock.NewMockGroupRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		groupID := uuid.New()

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "grouped-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, &groupID,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrGroupNotFound)
	})

	t.Run("creates without group", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		groupRepo := mock.NewMockGroupRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithGroupRepo(groupRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "ungrouped-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Nil(t, trigger.GroupID)
	})

	t.Run("rejects group assignment when group repo is not configured", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		groupID := uuid.New()

		trigger, err := svc.Create(
			context.Background(), account.ID, nil, "grouped-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, &groupID,
		)

		assert.Nil(t, trigger)
		assert.Error(t, err)
	})
}

func TestTriggerService_Create_Tenant(t *testing.T) {
	ctx := context.Background()

	t.Run("creates a tenant-owned trigger for a member", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo).WithTenantRepo(tenantRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenantID := uuid.New()
		require.NoError(t, tenantRepo.Create(ctx, factory.NewTenantBuilder().WithID(tenantID).WithOwnerID(account.ID).Build()))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID}, "tenant-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, domain.OwnerTypeTenant, trigger.OwnerType)
		assert.Equal(t, tenantID, trigger.OwnerID)
		assert.Equal(t, uuid.Nil, trigger.AccountID)
		assert.Equal(t, domain.VisibilityPrivate, trigger.Visibility)
		assert.Equal(t, account.ID, trigger.CreatedBy)
	})

	t.Run("non-member gets forbidden", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: uuid.New()}, "tenant-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})

	t.Run("tenant create fails closed without member repo", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: uuid.New()}, "tenant-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})

	t.Run("duplicate name within tenant is rejected", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo).WithTenantRepo(tenantRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenantID := uuid.New()
		require.NoError(t, tenantRepo.Create(ctx, factory.NewTenantBuilder().WithID(tenantID).WithOwnerID(account.ID).Build()))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, account.ID, domain.TenantRoleMember)))

		existing := factory.TenantTrigger(tenantID, account.ID)
		existing.Name = "taken"
		require.NoError(t, triggerRepo.Create(ctx, existing))

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID}, "taken",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
	})
}

func TestTriggerService_Create_TenantQuota(t *testing.T) {
	ctx := context.Background()

	t.Run("creates tenant trigger under the plan limit", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).
			WithTenantMemberRepo(memberRepo).
			WithTenantRepo(tenantRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, domain.TenantRoleMember)))

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenant.ID}, "tenant-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, domain.OwnerTypeTenant, trigger.OwnerType)
		assert.Equal(t, tenant.ID, trigger.OwnerID)
	})

	t.Run("rejects tenant trigger at the plan limit", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).
			WithTenantMemberRepo(memberRepo).
			WithTenantRepo(tenantRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, domain.TenantRoleMember)))

		// Free plan allows 5 triggers per tenant.
		for i := 0; i < 5; i++ {
			tr := factory.TenantTrigger(tenant.ID, account.ID)
			tr.Name = fmt.Sprintf("tenant-trigger-%d", i)
			require.NoError(t, triggerRepo.Create(ctx, tr))
		}

		trigger, err := svc.Create(
			ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenant.ID}, "one-too-many",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		assert.Nil(t, trigger)
		assert.ErrorIs(t, err, ErrTriggerLimitReached)
	})

	t.Run("personal creation ignores tenant trigger count", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		tenantRepo := mock.NewMockTenantRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).
			WithTenantMemberRepo(memberRepo).
			WithTenantRepo(tenantRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenant := factory.ValidTenant(account.ID)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, domain.TenantRoleMember)))

		// The tenant sits at its free-plan limit.
		for i := 0; i < 5; i++ {
			tr := factory.TenantTrigger(tenant.ID, account.ID)
			tr.Name = fmt.Sprintf("tenant-trigger-%d", i)
			require.NoError(t, triggerRepo.Create(ctx, tr))
		}

		// Personal creation still succeeds: tenant triggers do not count toward
		// the account's trigger quota.
		trigger, err := svc.Create(
			ctx, account.ID, nil, "personal-trigger",
			nil, nil, nil, nil,
			nil, false, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, domain.OwnerTypeAccount, trigger.OwnerType)
		assert.Equal(t, account.ID, trigger.OwnerID)
	})
}

// --- List ---

func TestTriggerService_List(t *testing.T) {
	t.Run("returns owned triggers", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		t1 := factory.ValidTrigger(account.ID)
		t1.Name = "trigger-1"
		t2 := factory.ValidTrigger(account.ID)
		t2.Name = "trigger-2"
		require.NoError(t, triggerRepo.Create(context.Background(), t1))
		require.NoError(t, triggerRepo.Create(context.Background(), t2))

		triggers, err := svc.List(context.Background(), account.ID)

		require.NoError(t, err)
		assert.Len(t, triggers, 2)
	})

	t.Run("returns empty list for account with no triggers", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		triggers, err := svc.List(context.Background(), uuid.New())

		require.NoError(t, err)
		assert.Empty(t, triggers)
	})
}

// --- ListByOwner ---

func TestTriggerService_ListByOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("personal returns only account-owned triggers", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenantID := uuid.New()

		personal := factory.ValidTrigger(account.ID)
		personal.Name = "personal"
		require.NoError(t, triggerRepo.Create(ctx, personal))

		tenantTrigger := factory.TenantTrigger(tenantID, account.ID)
		tenantTrigger.Name = "tenant"
		require.NoError(t, triggerRepo.Create(ctx, tenantTrigger))

		got, err := svc.ListByOwner(ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: account.ID})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, personal.ID, got[0].ID)
	})

	t.Run("tenant returns only that tenant's triggers", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenantA := uuid.New()
		tenantB := uuid.New()

		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantA, account.ID, domain.TenantRoleMember)))

		personal := factory.ValidTrigger(account.ID)
		personal.Name = "personal"
		require.NoError(t, triggerRepo.Create(ctx, personal))

		tenantA1 := factory.TenantTrigger(tenantA, account.ID)
		tenantA1.Name = "tenant-a-1"
		require.NoError(t, triggerRepo.Create(ctx, tenantA1))
		tenantA2 := factory.TenantTrigger(tenantA, account.ID)
		tenantA2.Name = "tenant-a-2"
		require.NoError(t, triggerRepo.Create(ctx, tenantA2))

		tenantB1 := factory.TenantTrigger(tenantB, account.ID)
		tenantB1.Name = "tenant-b-1"
		require.NoError(t, triggerRepo.Create(ctx, tenantB1))

		got, err := svc.ListByOwner(ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantA})
		require.NoError(t, err)
		require.Len(t, got, 2)
		for _, trigger := range got {
			assert.Equal(t, tenantA, trigger.OwnerID)
		}
	})

	t.Run("non-member gets forbidden", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		tenantID := uuid.New()

		got, err := svc.ListByOwner(ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID})
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})

	t.Run("tenant filter fails closed without member repo", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		got, err := svc.ListByOwner(ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: uuid.New()})
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTenantForbidden)
	})
}

// --- GetByID ---

func TestTriggerService_GetByID(t *testing.T) {
	t.Run("returns trigger when found", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		result, err := svc.GetByID(context.Background(), trigger.ID)

		require.NoError(t, err)
		assert.Equal(t, trigger.ID, result.ID)
		assert.Equal(t, trigger.Name, result.Name)
	})

	t.Run("returns error when trigger not found", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		result, err := svc.GetByID(context.Background(), uuid.New())

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrTriggerNotFound)
	})
}

// --- Update ---

func TestTriggerService_Update(t *testing.T) {
	t.Run("updates trigger name successfully", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(account.ID)
		trigger.Name = "old-name"
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		newName := "new-name"
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			&newName, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, "new-name", updated.Name)
	})

	t.Run("returns error on name conflict", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)

		t1 := factory.ValidTrigger(account.ID)
		t1.Name = "taken-name"
		require.NoError(t, triggerRepo.Create(context.Background(), t1))

		t2 := factory.ValidTrigger(account.ID)
		t2.Name = "other-name"
		require.NoError(t, triggerRepo.Create(context.Background(), t2))

		conflictName := "taken-name"
		updated, err := svc.Update(
			context.Background(), account.ID, t2.ID,
			&conflictName, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)

		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
	})

	t.Run("returns error when trigger belongs to another account", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		owner := seedAccount(accountRepo, domain.PlanFree)
		other := seedAccount(accountRepo, domain.PlanFree)

		trigger := factory.ValidTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		newName := "should-not-work"
		updated, err := svc.Update(
			context.Background(), other.ID, trigger.ID,
			&newName, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)

		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("updates tags successfully", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(account.ID)
		trigger.Tags = []string{"old-tag"}
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		newTags := []string{"new-tag", "another"}
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, &newTags, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)

		require.NoError(t, err)
		assert.Equal(t, []string{"new-tag", "another"}, updated.Tags)
	})

	t.Run("disables public events when visibility changed to private", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		// Create a trigger that starts private
		trigger := factory.NewTriggerBuilder().
			WithAccountID(account.ID).
			WithName("my-trigger").
			Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		// Try to enable public events on a private trigger
		allowPublic := true
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			nil, &allowPublic, nil, nil, nil, nil,
		)

		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrPublicEventsRequiresPublic)
	})

	t.Run("visibility round trip resets public events and cuts public streams", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		streams := mock.NewMockStreamRegistry()
		svc := setupTriggerService(triggerRepo, accountRepo).WithStreamRegistry(streams)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.NewTriggerBuilder().WithAccountID(account.ID).WithName("round-trip").Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		public, private, allow := "public", "private", true

		// private -> public, with public events in the same request
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			&public, &allow, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPublic, updated.Visibility)
		assert.True(t, updated.AllowPublicEvents)
		assert.Empty(t, streams.Revocations(), "going public touches no stream")

		// public -> private: public events reset in the same write
		updated, err = svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			&private, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, updated.Visibility)
		assert.False(t, updated.AllowPublicEvents)
		stored, err := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, stored.Visibility)
		assert.False(t, stored.AllowPublicEvents)
		assert.Equal(t, []mock.TriggerRevocation{{TriggerID: trigger.ID, OwnerType: domain.OwnerTypeAccount, OwnerID: account.ID}}, streams.Revocations())

		// and back to public: public events stay off until asked for
		updated, err = svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			&public, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPublic, updated.Visibility)
		assert.False(t, updated.AllowPublicEvents)
		assert.Len(t, streams.Revocations(), 1)
	})

	t.Run("private with public events in the same request is refused", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.NewTriggerBuilder().WithAccountID(account.ID).WithName("conflict").AsPublic().Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		private, allow := "private", true
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			&private, &allow, nil, nil, nil, nil,
		)

		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrPublicEventsRequiresPublic)
	})

	t.Run("rejects an unknown visibility", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		tenant := "tenant"
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil,
			&tenant, nil, nil, nil, nil, nil,
		)

		assert.Nil(t, updated)
		assert.ErrorIs(t, err, ErrInvalidVisibility)
	})

	t.Run("changing tags never changes visibility", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.NewTriggerBuilder().WithAccountID(account.ID).WithName("kept-public").AsPublic().WithAllowPublicEvents(true).Build()
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		tags := []string{"production"}
		updated, err := svc.Update(
			context.Background(), account.ID, trigger.ID,
			nil, nil, &tags, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPublic, updated.Visibility)
		assert.True(t, updated.AllowPublicEvents)

		// A private trigger is not made public by a "public" tag either.
		private := factory.NewTriggerBuilder().WithAccountID(account.ID).WithName("kept-private").Build()
		require.NoError(t, triggerRepo.Create(context.Background(), private))
		publicTag := []string{"public"}
		updated, err = svc.Update(
			context.Background(), account.ID, private.ID,
			nil, nil, &publicTag, nil, nil,
			nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, updated.Visibility)
	})
}

// --- Delete ---

func TestTriggerService_Delete(t *testing.T) {
	t.Run("deletes trigger successfully", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		account := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		err := svc.Delete(context.Background(), account.ID, trigger.ID)

		require.NoError(t, err)

		// Verify gone
		stored, err := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.Nil(t, stored)
	})

	t.Run("returns error when trigger not found", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		err := svc.Delete(context.Background(), uuid.New(), uuid.New())

		assert.ErrorIs(t, err, ErrTriggerNotFound)
	})

	t.Run("returns error when trigger belongs to another account", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)

		owner := seedAccount(accountRepo, domain.PlanFree)
		other := seedAccount(accountRepo, domain.PlanFree)

		trigger := factory.ValidTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		err := svc.Delete(context.Background(), other.ID, trigger.ID)

		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})
}

// Without the authorization service the legacy fallback must also demand manage
// access for mutations: a read grant is not enough.
func TestTriggerService_UpdateDelete_FallbackRequiresManageGrant(t *testing.T) {
	newSvc := func(t *testing.T, perms []string) (*TriggerService, *domain.Trigger, uuid.UUID) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		accessRepo := mock.NewMockTriggerAccessRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithTriggerAccessRepo(accessRepo)

		owner := seedAccount(accountRepo, domain.PlanFree)
		grantee := seedAccount(accountRepo, domain.PlanFree)
		trigger := factory.ValidTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))
		require.NoError(t, accessRepo.Grant(context.Background(), factory.ValidTriggerAccess(trigger.ID, grantee.ID, owner.ID, perms)))
		return svc, trigger, grantee.ID
	}

	t.Run("read grant is refused", func(t *testing.T) {
		svc, trigger, grantee := newSvc(t, []string{domain.PermissionRead})
		name := "renamed"
		_, err := svc.Update(context.Background(), grantee, trigger.ID, &name, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.ErrorIs(t, err, ErrTriggerForbidden)
		assert.ErrorIs(t, svc.Delete(context.Background(), grantee, trigger.ID), ErrTriggerForbidden)
	})

	t.Run("manage grant is accepted", func(t *testing.T) {
		svc, trigger, grantee := newSvc(t, []string{domain.PermissionManage})
		name := "renamed"
		_, err := svc.Update(context.Background(), grantee, trigger.ID, &name, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.NoError(t, err)
		assert.NoError(t, svc.Delete(context.Background(), grantee, trigger.ID))
	})
}

func TestTriggerService_Create_TenantRole(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		role    domain.TenantRole
		allowed bool
	}{
		{domain.TenantRoleViewer, false},
		{domain.TenantRoleMember, true},
		{domain.TenantRoleAdmin, true},
		{domain.TenantRoleOwner, true},
	}
	for _, tc := range cases {
		t.Run(string(tc.role), func(t *testing.T) {
			triggerRepo := mock.NewMockTriggerRepository()
			accountRepo := mock.NewMockAccountRepository()
			memberRepo := mock.NewMockTenantMemberRepository()
			tenantRepo := mock.NewMockTenantRepository()
			svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo).WithTenantRepo(tenantRepo)

			account := seedAccount(accountRepo, domain.PlanFree)
			tenantID := uuid.New()
			require.NoError(t, tenantRepo.Create(ctx, factory.NewTenantBuilder().WithID(tenantID).WithOwnerID(account.ID).Build()))
			require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, account.ID, tc.role)))

			public := "public"
			trigger, err := svc.Create(
				ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenantID}, "org-trigger",
				nil, nil, nil, nil,
				&public, false, nil, nil, nil, nil,
			)

			if tc.allowed {
				require.NoError(t, err)
				assert.Equal(t, tenantID, trigger.OwnerID)
				return
			}
			assert.Nil(t, trigger)
			assert.ErrorIs(t, err, ErrTenantForbidden)
		})
	}
}
