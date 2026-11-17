package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
)

func validPaneConfig() domain.PaneConfig {
	return domain.PaneConfig{
		Viz:       domain.PaneVizHeatmap,
		Dimension: "metadata.hour",
		Range:     domain.PaneRange24h,
		Interval:  domain.PaneInterval1h,
	}
}

func setupPaneService() (*PaneService, *mock.MockPaneRepository, *mock.MockTriggerRepository, *mock.MockGroupRepository) {
	paneRepo := mock.NewMockPaneRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	accessRepo := mock.NewMockTriggerAccessRepository()
	groupRepo := mock.NewMockGroupRepository()
	authz := NewAuthorizationService(triggerRepo, accessRepo)
	return NewPaneService(paneRepo, authz, groupRepo), paneRepo, triggerRepo, groupRepo
}

func seedOwnedTrigger(t *testing.T, triggerRepo *mock.MockTriggerRepository, accountID uuid.UUID) *domain.Trigger {
	t.Helper()
	trigger := factory.ValidTrigger(accountID)
	require.NoError(t, triggerRepo.Create(context.Background(), trigger))
	return trigger
}

func TestPaneService_Create(t *testing.T) {
	t.Run("creates pane on an owned trigger", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", validPaneConfig(), false)

		require.NoError(t, err)
		require.NotNil(t, pane)
		assert.Equal(t, account.ID, pane.AccountID)
		assert.Equal(t, trigger.ID, pane.ScopeID)
		assert.Equal(t, domain.PaneScopeTrigger, pane.ScopeType)
	})

	t.Run("creates pane on an owned group", func(t *testing.T) {
		svc, _, _, groupRepo := setupPaneService()
		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig(), false)

		require.NoError(t, err)
		assert.Equal(t, group.ID, pane.ScopeID)
	})

	t.Run("rejects a foreign trigger", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		_, err := svc.Create(context.Background(), intruder.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects a missing trigger", func(t *testing.T) {
		svc, _, _, _ := setupPaneService()
		account := factory.ValidAccount()

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, uuid.New(), "Hourly", validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects a foreign group", func(t *testing.T) {
		svc, _, _, groupRepo := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		group := domain.NewGroup(owner.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		_, err := svc.Create(context.Background(), intruder.ID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects an unknown scope type", func(t *testing.T) {
		svc, _, _, _ := setupPaneService()
		account := factory.ValidAccount()

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeType("dashboard"), uuid.New(), "Hourly", validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidScopeType)
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "", validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidName)
	})

	t.Run("rejects an unknown viz", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Viz = domain.PaneViz("scatter")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("accepts an absent range: the pane follows the page", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Range = domain.PaneRangeFollowPage

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.NoError(t, err)
		assert.Equal(t, domain.PaneRangeFollowPage, pane.Config.Range)
	})

	t.Run("rejects an unknown range", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Range = domain.PaneRange("2h")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects an unknown interval", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Interval = domain.PaneInterval("2m")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects an oversized config", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Filters = map[string]any{"big": strings.Repeat("x", domain.PaneMaxConfigBytes)}

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects filters deeper than three levels", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Filters = map[string]any{
			"a": map[string]any{
				"b": map[string]any{
					"c": map[string]any{"d": 1},
				},
			},
		}

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects deeply nested arrays in filters", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Filters = map[string]any{
			"a": []any{[]any{[]any{1}}},
		}

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects a name longer than the limit", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, strings.Repeat("a", domain.PaneMaxNameLen+1), validPaneConfig(), false)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidName)
	})

	t.Run("accepts filters exactly three levels deep", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Filters = map[string]any{
			"a": map[string]any{
				"b": map[string]any{"c": 1},
			},
		}

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config, false)

		require.NoError(t, err)
	})
}

func TestPaneService_ListByScope(t *testing.T) {
	t.Run("returns only the account's panes on a shared scope", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		other := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		ownPane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, trigger.ID, "Mine", validPaneConfig(), false)
		otherPane := domain.NewPane(other.ID, domain.PaneScopeTrigger, trigger.ID, "Theirs", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), ownPane))
		require.NoError(t, paneRepo.Create(context.Background(), otherPane))

		panes, err := svc.ListByScope(context.Background(), owner.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		require.Len(t, panes, 1)
		assert.Equal(t, ownPane.ID, panes[0].ID)
	})

	t.Run("rejects a foreign trigger", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		_, err := svc.ListByScope(context.Background(), intruder.ID, domain.PaneScopeTrigger, trigger.ID)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})
}

func TestPaneService_Ownership(t *testing.T) {
	t.Run("get hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		_, err := svc.Get(context.Background(), intruder.ID, pane.ID)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("update hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		name := "Hijacked"

		_, err := svc.Update(context.Background(), intruder.ID, pane.ID, &name, nil, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("delete hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		err := svc.Delete(context.Background(), intruder.ID, pane.ID)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("update validates the new config", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		bad := validPaneConfig()
		bad.Viz = domain.PaneViz("scatter")

		_, err := svc.Update(context.Background(), owner.ID, pane.ID, nil, &bad, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})
}

func TestPaneService_SetPinned(t *testing.T) {
	t.Run("toggles when pinned is nil", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), false)
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		updated, err := svc.SetPinned(context.Background(), owner.ID, pane.ID, nil)

		require.NoError(t, err)
		assert.True(t, updated.Pinned)

		stored, err := svc.Get(context.Background(), owner.ID, pane.ID)
		require.NoError(t, err)
		assert.True(t, stored.Pinned, "toggle must be persisted")
	})

	t.Run("sets an explicit pinned state", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig(), true)
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		unpinned := false

		updated, err := svc.SetPinned(context.Background(), owner.ID, pane.ID, &unpinned)

		require.NoError(t, err)
		assert.False(t, updated.Pinned)

		stored, err := svc.Get(context.Background(), owner.ID, pane.ID)
		require.NoError(t, err)
		assert.False(t, stored.Pinned, "explicit state must be persisted")
	})
}

func TestPaneService_UpdatePersists(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Old", validPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pane))
	name := "New"

	_, err := svc.Update(context.Background(), owner.ID, pane.ID, &name, nil, nil)
	require.NoError(t, err)

	stored, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	assert.Equal(t, "New", stored.Name, "update must be persisted")
}

func TestPaneService_GetReturnsIsolatedCopy(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Original", validPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pane))

	fetched, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	fetched.Name = "Mutated"

	again, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original", again.Name, "mutating a returned pane must not change storage")
}

func TestPaneService_ListPinned(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	pinned := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Pinned", validPaneConfig(), true)
	unpinned := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Unpinned", validPaneConfig(), false)
	require.NoError(t, paneRepo.Create(context.Background(), pinned))
	require.NoError(t, paneRepo.Create(context.Background(), unpinned))

	panes, err := svc.ListPinned(context.Background(), owner.ID)

	require.NoError(t, err)
	require.Len(t, panes, 1)
	assert.Equal(t, pinned.ID, panes[0].ID)
}

func TestPaneService_TenantGroupScope(t *testing.T) {
	ctx := context.Background()

	svc, _, _, groupRepo := setupPaneService()
	memberRepo := mock.NewMockTenantMemberRepository()
	svc.WithTenantMemberRepo(memberRepo)

	tenantID := uuid.New()
	group := domain.NewTenantGroup(tenantID, "org", "#00ff00", "folder")
	require.NoError(t, groupRepo.Create(ctx, group))

	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		accountID := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, accountID, role)))

		_, err := svc.Create(ctx, accountID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig(), false)
		assert.NoError(t, err, "%s may attach a pane to a tenant group", role)
	}

	_, err := svc.Create(ctx, uuid.New(), domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig(), false)
	assert.ErrorIs(t, err, ErrPaneForbidden, "a non-member is refused")
}
