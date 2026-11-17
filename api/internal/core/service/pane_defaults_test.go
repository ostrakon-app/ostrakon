package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
)

func setupDefaultPaneService(schema []port.MetadataField) (*PaneService, *mock.MockPaneRepository, *mock.MockTriggerRepository, *mock.MockGroupRepository) {
	svc, paneRepo, triggerRepo, groupRepo := setupPaneService()
	eventRepo := mock.NewMockEventRepository()
	eventRepo.MetadataSchema = schema
	svc.WithDefaultPanes(eventRepo, triggerRepo)
	return svc, paneRepo, triggerRepo, groupRepo
}

func paneShape(panes []*domain.Pane) []string {
	shape := make([]string, 0, len(panes))
	for _, pane := range panes {
		entry := string(pane.Config.Viz) + ":" + pane.Config.Dimension
		if pane.Config.Cross != "" {
			entry += "x" + pane.Config.Cross
		}
		shape = append(shape, entry)
	}
	return shape
}

func TestPaneService_DefaultPanes(t *testing.T) {
	ctx := context.Background()
	schema := []port.MetadataField{
		{Key: "_geo_country", Type: "string"},
		{Key: "plan", Type: "string"},
		{Key: "browser", Type: "string"},
		{Key: "tags", Type: "array"},
	}

	t.Run("a trigger without metadata gets the map and the punch card", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupDefaultPaneService(nil)
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour"}, paneShape(panes))
		for _, pane := range panes {
			assert.True(t, pane.Pinned)
			assert.Equal(t, account.ID, pane.AccountID)
			assert.Equal(t, domain.PaneRangeFollowPage, pane.Config.Range, "default panes follow the page")
		}
	})

	t.Run("user fields add the bars and the heatmap, system and array keys skipped", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupDefaultPaneService(schema)
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour", "bars:browser", "heatmap:browserxplan"}, paneShape(panes))
	})

	t.Run("a single field adds only the bars", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupDefaultPaneService([]port.MetadataField{{Key: "plan", Type: "string"}})
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour", "bars:plan"}, paneShape(panes))
	})

	t.Run("applied once: listing again does not duplicate", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupDefaultPaneService(schema)
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		_, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Len(t, panes, 4)
	})

	t.Run("deleting every pane does not bring them back", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupDefaultPaneService(schema)
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		for _, pane := range panes {
			require.NoError(t, svc.Delete(ctx, account.ID, pane.ID))
		}

		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Empty(t, panes)
	})

	t.Run("an unreadable trigger gets no panes and no trace", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupDefaultPaneService(schema)
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)

		_, err := svc.ListByScope(ctx, intruder.ID, domain.PaneScopeTrigger, trigger.ID)

		assert.ErrorIs(t, err, ErrPaneForbidden)
		applied, err := paneRepo.HasDefaultsApplied(ctx, intruder.ID, "trigger", trigger.ID)
		require.NoError(t, err)
		assert.False(t, applied)
		pinned, err := paneRepo.ListPinnedByAccount(ctx, intruder.ID)
		require.NoError(t, err)
		assert.Empty(t, pinned)
	})

	t.Run("a group gets its own defaults from the fields of its triggers", func(t *testing.T) {
		svc, _, triggerRepo, groupRepo := setupDefaultPaneService(schema)
		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(ctx, group))
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		trigger.GroupID = &group.ID
		require.NoError(t, triggerRepo.Update(ctx, trigger))

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeGroup, group.ID)

		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour", "bars:browser", "heatmap:browserxplan"}, paneShape(panes))
		for _, pane := range panes {
			assert.Equal(t, domain.PaneScopeGroup, pane.ScopeType)
			assert.Equal(t, group.ID, pane.ScopeID)
		}
	})

	t.Run("a group of someone else gets nothing", func(t *testing.T) {
		svc, paneRepo, _, groupRepo := setupDefaultPaneService(schema)
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		group := domain.NewGroup(owner.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(ctx, group))

		_, err := svc.ListByScope(ctx, intruder.ID, domain.PaneScopeGroup, group.ID)

		assert.ErrorIs(t, err, ErrPaneForbidden)
		applied, _ := paneRepo.HasDefaultsApplied(ctx, intruder.ID, "group", group.ID)
		assert.False(t, applied)
	})


	t.Run("an org viewer gets own defaults on a readable org trigger, a stranger none", func(t *testing.T) {
		paneRepo := mock.NewMockPaneRepository()
		triggerRepo := mock.NewMockTriggerRepository()
		memberRepo := mock.NewMockTenantMemberRepository()
		authz := NewAuthorizationService(triggerRepo, mock.NewMockTriggerAccessRepository()).WithTenantMemberRepo(memberRepo)
		svc := NewPaneService(paneRepo, authz, mock.NewMockGroupRepository()).
			WithDefaultPanes(mock.NewMockEventRepository(), triggerRepo)

		tenantID := uuid.New()
		owner := uuid.New()
		viewer := uuid.New()
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, owner, domain.TenantRoleOwner)))
		require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenantID, viewer, domain.TenantRoleViewer)))
		trigger := factory.ValidTrigger(owner)
		trigger.OwnerType = domain.OwnerTypeTenant
		trigger.OwnerID = tenantID
		require.NoError(t, triggerRepo.Create(ctx, trigger))

		panes, err := svc.ListByScope(ctx, viewer, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour"}, paneShape(panes))
		assert.Equal(t, viewer, panes[0].AccountID)

		ownerPanes, err := svc.ListByScope(ctx, owner, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Len(t, ownerPanes, 2, "the owner gets a separate set")

		stranger := uuid.New()
		_, err = svc.ListByScope(ctx, stranger, domain.PaneScopeTrigger, trigger.ID)
		assert.ErrorIs(t, err, ErrPaneForbidden)
		applied, _ := paneRepo.HasDefaultsApplied(ctx, stranger, "trigger", trigger.ID)
		assert.False(t, applied)
	})
}

func TestPaneService_DefaultPanesFailures(t *testing.T) {
	ctx := context.Background()
	schema := []port.MetadataField{{Key: "plan", Type: "string"}, {Key: "browser", Type: "string"}}
	errSchema := errors.New("schema unavailable")

	setup := func() (*PaneService, *mock.MockPaneRepository, *mock.MockEventRepository, *mock.MockTriggerRepository, *mock.MockGroupRepository) {
		svc, paneRepo, triggerRepo, groupRepo := setupPaneService()
		eventRepo := mock.NewMockEventRepository()
		eventRepo.MetadataSchema = schema
		svc.WithDefaultPanes(eventRepo, triggerRepo)
		return svc, paneRepo, eventRepo, triggerRepo, groupRepo
	}

	t.Run("a schema failure lists the existing panes, writes no trace, the next list applies once", func(t *testing.T) {
		svc, paneRepo, eventRepo, triggerRepo, _ := setup()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		existing, err := svc.Create(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID, "Mine",
			domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Range: domain.PaneRange24h, Interval: domain.PaneInterval1h}, false)
		require.NoError(t, err)

		eventRepo.MetadataSchemaErr = errSchema
		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		require.Len(t, panes, 1)
		assert.Equal(t, existing.ID, panes[0].ID)
		applied, err := paneRepo.HasDefaultsApplied(ctx, account.ID, "trigger", trigger.ID)
		require.NoError(t, err)
		assert.False(t, applied, "no trace on failure")

		eventRepo.MetadataSchemaErr = nil
		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Len(t, panes, 5, "existing pane plus the four defaults")

		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Len(t, panes, 5, "applied exactly once")
	})

	t.Run("one failing trigger schema in a group applies nothing", func(t *testing.T) {
		svc, paneRepo, eventRepo, triggerRepo, groupRepo := setup()
		account := factory.ValidAccount()
		group := domain.NewGroup(account.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(ctx, group))
		var failing uuid.UUID
		for i := 0; i < 2; i++ {
			trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
			trigger.GroupID = &group.ID
			require.NoError(t, triggerRepo.Update(ctx, trigger))
			failing = trigger.ID
		}

		eventRepo.MetadataSchemaErrFor = map[uuid.UUID]error{failing: errSchema}
		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeGroup, group.ID)

		require.NoError(t, err)
		assert.Empty(t, panes, "no partial set")
		applied, _ := paneRepo.HasDefaultsApplied(ctx, account.ID, "group", group.ID)
		assert.False(t, applied)

		eventRepo.MetadataSchemaErrFor = nil
		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeGroup, group.ID)
		require.NoError(t, err)
		assert.Len(t, panes, 4)
		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeGroup, group.ID)
		require.NoError(t, err)
		assert.Len(t, panes, 4, "applied exactly once")
	})

	t.Run("an apply failure lists the existing panes and the next list retries", func(t *testing.T) {
		svc, paneRepo, _, triggerRepo, _ := setup()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

		paneRepo.ApplyDefaultsErr = errors.New("db down")
		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Empty(t, panes)

		paneRepo.ApplyDefaultsErr = nil
		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Len(t, panes, 4)
	})

	t.Run("an authorization failure is still returned when the schema fails", func(t *testing.T) {
		svc, paneRepo, eventRepo, triggerRepo, _ := setup()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		eventRepo.MetadataSchemaErr = errSchema

		_, err := svc.ListByScope(ctx, intruder.ID, domain.PaneScopeTrigger, trigger.ID)

		assert.ErrorIs(t, err, ErrPaneForbidden)
		applied, _ := paneRepo.HasDefaultsApplied(ctx, intruder.ID, "trigger", trigger.ID)
		assert.False(t, applied)
	})

	t.Run("a failing trace read is still returned", func(t *testing.T) {
		svc, paneRepo, _, triggerRepo, _ := setup()
		account := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, account.ID)
		paneRepo.HasDefaultsAppliedErr = errors.New("db down")

		_, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)

		assert.Error(t, err)
	})
}

func TestPaneService_DefaultPanesLayout(t *testing.T) {
	svc, _, triggerRepo, _ := setupDefaultPaneService([]port.MetadataField{
		{Key: "plan", Type: "string"},
		{Key: "browser", Type: "string"},
	})
	account := factory.ValidAccount()
	trigger := seedOwnedTrigger(t, triggerRepo, account.ID)

	panes, err := svc.ListByScope(context.Background(), account.ID, domain.PaneScopeTrigger, trigger.ID)

	require.NoError(t, err)
	require.Len(t, panes, 4)
	widths := make([]domain.PaneWidth, len(panes))
	for i, pane := range panes {
		assert.Equal(t, i, pane.Position, "defaults keep their display order as positions")
		widths[i] = pane.Width
	}
	assert.Equal(t, []domain.PaneWidth{domain.PaneWidthFull, domain.PaneWidthHalf, domain.PaneWidthHalf, domain.PaneWidthHalf}, widths,
		"the map spans the row, as it always did")
}
