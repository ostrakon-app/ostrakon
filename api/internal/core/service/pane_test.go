package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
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

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", validPaneConfig())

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

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig())

		require.NoError(t, err)
		assert.Equal(t, group.ID, pane.ScopeID)
	})

	t.Run("rejects a foreign trigger", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		_, err := svc.Create(context.Background(), intruder.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", validPaneConfig())

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects a missing trigger", func(t *testing.T) {
		svc, _, _, _ := setupPaneService()
		account := factory.ValidAccount()

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, uuid.New(), "Hourly", validPaneConfig())

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects a foreign group", func(t *testing.T) {
		svc, _, _, groupRepo := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		group := domain.NewGroup(owner.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(context.Background(), group))

		_, err := svc.Create(context.Background(), intruder.ID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig())

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("rejects an unknown scope type", func(t *testing.T) {
		svc, _, _, _ := setupPaneService()
		account := factory.ValidAccount()

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeType("dashboard"), uuid.New(), "Hourly", validPaneConfig())

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidScopeType)
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "", validPaneConfig())

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidName)
	})

	t.Run("rejects an unknown viz", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Viz = domain.PaneViz("scatter")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("keeps a sum measure and rejects an invalid one (BEC-312)", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		for _, measure := range []string{"", "count", "sum:cost_usd"} {
			config := validPaneConfig()
			config.Measure = measure
			pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Cost", config)
			require.NoError(t, err, measure)
			assert.Equal(t, measure, pane.Config.Measure)
		}
		for _, measure := range []string{"sum:", "avg:cost_usd", "sum:" + strings.Repeat("k", 129), "sum:a\nb"} {
			config := validPaneConfig()
			config.Measure = measure
			_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Cost", config)
			assert.ErrorIs(t, err, ErrPaneInvalidConfig, measure)
		}
	})

	t.Run("rejects a map with a sum measure (BEC-312)", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Viz = domain.PaneVizMap
		config.Dimension = "@country"
		config.Measure = "sum:cost_usd"

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Map", config)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
		assert.Contains(t, err.Error(), "map")

		config.Measure = "count"
		_, err = svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Map", config)
		require.NoError(t, err)
	})

	t.Run("accepts an absent range: the pane follows the page", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Range = domain.PaneRangeFollowPage

		pane, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.NoError(t, err)
		assert.Equal(t, domain.PaneRangeFollowPage, pane.Config.Range)
	})

	t.Run("rejects an unknown range", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Range = domain.PaneRange("2h")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects an unknown interval", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Interval = domain.PaneInterval("2m")

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects an oversized config", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		config := validPaneConfig()
		config.Filters = map[string]any{"big": strings.Repeat("x", domain.PaneMaxConfigBytes)}

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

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

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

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

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})

	t.Run("rejects a name longer than the limit", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, strings.Repeat("a", domain.PaneMaxNameLen+1), validPaneConfig())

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

		_, err := svc.Create(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", config)

		require.NoError(t, err)
	})
}

func TestPaneService_ListByScope(t *testing.T) {
	t.Run("returns only the account's panes on a shared scope", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		other := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		ownPane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, trigger.ID, "Mine", validPaneConfig())
		otherPane := domain.NewPane(other.ID, domain.PaneScopeTrigger, trigger.ID, "Theirs", validPaneConfig())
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
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		_, err := svc.Get(context.Background(), intruder.ID, pane.ID)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("update hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		name := "Hijacked"

		_, err := svc.Update(context.Background(), intruder.ID, pane.ID, &name, nil, nil, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("delete hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))

		err := svc.Delete(context.Background(), intruder.ID, pane.ID)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("update validates the new config", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		bad := validPaneConfig()
		bad.Viz = domain.PaneViz("scatter")

		_, err := svc.Update(context.Background(), owner.ID, pane.ID, nil, &bad, nil, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrPaneInvalidConfig)
	})
}

func TestPaneService_UpdatePersists(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Old", validPaneConfig())
	require.NoError(t, paneRepo.Create(context.Background(), pane))
	name := "New"

	_, err := svc.Update(context.Background(), owner.ID, pane.ID, &name, nil, nil, nil)
	require.NoError(t, err)

	stored, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	assert.Equal(t, "New", stored.Name, "update must be persisted")
}

func TestPaneService_GetReturnsIsolatedCopy(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	pane := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Original", validPaneConfig())
	require.NoError(t, paneRepo.Create(context.Background(), pane))

	fetched, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	fetched.Name = "Mutated"

	again, err := svc.Get(context.Background(), owner.ID, pane.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original", again.Name, "mutating a returned pane must not change storage")
}

func TestPaneService_ListByAccount(t *testing.T) {
	svc, paneRepo, _, _ := setupPaneService()
	owner := factory.ValidAccount()
	mine := domain.NewPane(owner.ID, domain.PaneScopeTrigger, uuid.New(), "Mine", validPaneConfig())
	theirs := domain.NewPane(factory.ValidAccount().ID, domain.PaneScopeTrigger, uuid.New(), "Theirs", validPaneConfig())
	require.NoError(t, paneRepo.Create(context.Background(), mine))
	require.NoError(t, paneRepo.Create(context.Background(), theirs))

	panes, err := svc.ListByAccount(context.Background(), owner.ID)

	require.NoError(t, err)
	require.Len(t, panes, 1)
	assert.Equal(t, mine.ID, panes[0].ID)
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

		_, err := svc.Create(ctx, accountID, domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig())
		assert.NoError(t, err, "%s may attach a pane to a tenant group", role)
	}

	_, err := svc.Create(ctx, uuid.New(), domain.PaneScopeGroup, group.ID, "Hourly", validPaneConfig())
	assert.ErrorIs(t, err, ErrPaneForbidden, "a non-member is refused")
}

func seedOrderedPanes(t *testing.T, paneRepo *mock.MockPaneRepository, accountID, scopeID uuid.UUID, names ...string) []*domain.Pane {
	t.Helper()
	panes := make([]*domain.Pane, 0, len(names))
	for _, name := range names {
		pane := domain.NewPane(accountID, domain.PaneScopeTrigger, scopeID, name, validPaneConfig())
		require.NoError(t, paneRepo.Create(context.Background(), pane))
		panes = append(panes, pane)
	}
	return panes
}

func paneIDs(panes []*domain.Pane) []uuid.UUID {
	ids := make([]uuid.UUID, len(panes))
	for i, pane := range panes {
		ids[i] = pane.ID
	}
	return ids
}

func TestPaneService_Reorder(t *testing.T) {
	ctx := context.Background()

	t.Run("persists the new order and returns it", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a", "b", "c")

		reordered, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{panes[2].ID, panes[0].ID, panes[1].ID})

		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{panes[2].ID, panes[0].ID, panes[1].ID}, paneIDs(reordered))
		listed, err := svc.ListByScope(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, paneIDs(reordered), paneIDs(listed), "the order survives a re-read")
	})

	t.Run("rejects duplicate ids and writes nothing", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a", "b")

		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{panes[1].ID, panes[1].ID})

		assert.ErrorIs(t, err, ErrPaneInvalidOrder)
		listed, _ := svc.ListByScope(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID)
		assert.Equal(t, paneIDs(panes), paneIDs(listed))
	})

	t.Run("rejects an empty list", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, nil)

		assert.ErrorIs(t, err, ErrPaneInvalidOrder)
	})

	t.Run("rejects an unknown id", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a", "b")

		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{panes[1].ID, uuid.New()})

		assert.ErrorIs(t, err, ErrPaneNotFound)
		listed, _ := svc.ListByScope(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID)
		assert.Equal(t, paneIDs(panes), paneIDs(listed), "a rejected request leaves the order alone")
	})

	t.Run("rejects a pane of another scope", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		other := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a")
		foreign := seedOrderedPanes(t, paneRepo, owner.ID, other.ID, "x")

		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{panes[0].ID, foreign[0].ID})

		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("rejects a pane owned by another account on a shared scope", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		other := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		mine := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a")
		theirs := seedOrderedPanes(t, paneRepo, other.ID, trigger.ID, "x")

		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{mine[0].ID, theirs[0].ID})

		assert.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("rejects a scope the account cannot read", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a")

		_, err := svc.Reorder(ctx, intruder.ID, domain.PaneScopeTrigger, trigger.ID, paneIDs(panes))

		assert.ErrorIs(t, err, ErrPaneForbidden)
	})

	t.Run("new panes go to the end of the order", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a", "b")
		_, err := svc.Reorder(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, []uuid.UUID{panes[1].ID, panes[0].ID})
		require.NoError(t, err)

		created, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "c", validPaneConfig())
		require.NoError(t, err)

		listed, _ := svc.ListByScope(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID)
		assert.Equal(t, []uuid.UUID{panes[1].ID, panes[0].ID, created.ID}, paneIDs(listed))
	})
}

func TestPaneService_Width(t *testing.T) {
	ctx := context.Background()
	full, half, bad := domain.PaneWidthFull, domain.PaneWidthHalf, domain.PaneWidth("wide")

	t.Run("a new pane is half width, a map is full width", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		mapConfig := validPaneConfig()
		mapConfig.Viz = domain.PaneVizMap

		bars, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "bars", validPaneConfig())
		require.NoError(t, err)
		world, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "map", mapConfig)
		require.NoError(t, err)

		assert.Equal(t, half, bars.Width)
		assert.Equal(t, full, world.Width)
	})

	t.Run("update changes the width", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a")

		updated, err := svc.Update(ctx, owner.ID, panes[0].ID, nil, nil, &full, nil)

		require.NoError(t, err)
		assert.Equal(t, full, updated.Width)
		stored, _ := svc.Get(ctx, owner.ID, panes[0].ID)
		assert.Equal(t, full, stored.Width)
	})

	t.Run("update rejects an unknown width", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		panes := seedOrderedPanes(t, paneRepo, owner.ID, trigger.ID, "a")

		_, err := svc.Update(ctx, owner.ID, panes[0].ID, nil, nil, &bad, nil)

		assert.ErrorIs(t, err, ErrPaneInvalidWidth)
	})

	t.Run("update hides panes owned by another account", func(t *testing.T) {
		svc, paneRepo, _, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		panes := seedOrderedPanes(t, paneRepo, owner.ID, uuid.New(), "a")

		_, err := svc.Update(ctx, intruder.ID, panes[0].ID, nil, nil, &full, nil)

		assert.ErrorIs(t, err, ErrPaneNotFound)
	})
}
