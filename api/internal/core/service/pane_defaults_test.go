package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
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
		owned, err := paneRepo.ListByAccount(ctx, intruder.ID)
		require.NoError(t, err)
		assert.Empty(t, owned)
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
			domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Range: domain.PaneRange24h, Interval: domain.PaneInterval1h})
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

// failingMembers fails every membership lookup after the first okCalls ones, so
// the read is authorized and the manage lookup that follows fails.
type failingMembers struct {
	*mock.MockTenantMemberRepository
	okCalls int
}

func (m *failingMembers) GetMembership(ctx context.Context, tenantID, accountID uuid.UUID) (*domain.TenantMember, error) {
	if m.okCalls == 0 {
		return nil, errors.New("db down")
	}
	m.okCalls--
	return m.MockTenantMemberRepository.GetMembership(ctx, tenantID, accountID)
}

// failingTriggers is failingMembers for the trigger lookup.
type failingTriggers struct {
	*mock.MockTriggerRepository
	okCalls int
}

func (m *failingTriggers) GetByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	if m.okCalls == 0 {
		return nil, errors.New("db down")
	}
	m.okCalls--
	return m.MockTriggerRepository.GetByID(ctx, id)
}

func TestPaneService_DefaultPanesNeedManage(t *testing.T) {
	ctx := context.Background()

	type env struct {
		svc      *PaneService
		panes    *mock.MockPaneRepository
		triggers *mock.MockTriggerRepository
		access   *mock.MockTriggerAccessRepository
		groups   *mock.MockGroupRepository
		members  *mock.MockTenantMemberRepository
		tenantID uuid.UUID
	}
	setup := func() env {
		e := env{
			panes:    mock.NewMockPaneRepository(),
			triggers: mock.NewMockTriggerRepository(),
			access:   mock.NewMockTriggerAccessRepository(),
			groups:   mock.NewMockGroupRepository(),
			members:  mock.NewMockTenantMemberRepository(),
			tenantID: uuid.New(),
		}
		authz := NewAuthorizationService(e.triggers, e.access).WithTenantMemberRepo(e.members)
		e.svc = NewPaneService(e.panes, authz, e.groups).
			WithTenantMemberRepo(e.members).
			WithDefaultPanes(mock.NewMockEventRepository(), e.triggers)
		return e
	}
	member := func(t *testing.T, e env, role domain.TenantRole) uuid.UUID {
		t.Helper()
		id := uuid.New()
		require.NoError(t, e.members.Create(ctx, factory.ValidTenantMember(e.tenantID, id, role)))
		return id
	}
	tenantTrigger := func(t *testing.T, e env) *domain.Trigger {
		t.Helper()
		trigger := factory.ValidTrigger(uuid.New())
		trigger.OwnerType = domain.OwnerTypeTenant
		trigger.OwnerID = e.tenantID
		require.NoError(t, e.triggers.Create(ctx, trigger))
		return trigger
	}
	publicTrigger := func(t *testing.T, e env) *domain.Trigger {
		t.Helper()
		trigger := factory.ValidTrigger(uuid.New())
		trigger.Visibility = domain.VisibilityPublic
		require.NoError(t, e.triggers.Create(ctx, trigger))
		return trigger
	}
	grant := func(t *testing.T, e env, triggerID uuid.UUID, perms ...string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		require.NoError(t, e.access.Grant(ctx, &domain.TriggerAccess{
			ID:          uuid.New(),
			TriggerID:   triggerID,
			SubjectType: domain.SubjectTypeAccount,
			SubjectID:   id,
			Permissions: perms,
		}))
		return id
	}
	tenantGroup := func(t *testing.T, e env) *domain.Group {
		t.Helper()
		group := domain.NewGroup(uuid.New(), "Group", "#a855f7", "bot")
		group.OwnerType = domain.OwnerTypeTenant
		group.OwnerID = e.tenantID
		require.NoError(t, e.groups.Create(ctx, group))
		return group
	}
	// requireDefaults lists the scope and expects the default set.
	requireDefaults := func(t *testing.T, e env, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID) {
		t.Helper()
		panes, err := e.svc.ListByScope(ctx, accountID, scopeType, scopeID)
		require.NoError(t, err)
		assert.Equal(t, []string{"map:@country", "punchcard:hour"}, paneShape(panes))
		for _, pane := range panes {
			assert.Equal(t, accountID, pane.AccountID)
		}
	}
	// requireNoWrite expects an empty list, then the reader's own pane and
	// nothing else, with no row or trace written by the reads.
	requireNoWrite := func(t *testing.T, e env, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID) {
		t.Helper()
		panes, err := e.svc.ListByScope(ctx, accountID, scopeType, scopeID)
		require.NoError(t, err)
		assert.NotNil(t, panes)
		assert.Empty(t, panes)

		own := domain.NewPane(accountID, scopeType, scopeID, "Mine", validPaneConfig())
		require.NoError(t, e.panes.Create(ctx, own))
		panes, err = e.svc.ListByScope(ctx, accountID, scopeType, scopeID)
		require.NoError(t, err)
		require.Len(t, panes, 1)
		assert.Equal(t, own.ID, panes[0].ID)

		stored, err := e.panes.ListByAccount(ctx, accountID)
		require.NoError(t, err)
		assert.Len(t, stored, 1)
		applied, err := e.panes.HasDefaultsApplied(ctx, accountID, string(scopeType), scopeID)
		require.NoError(t, err)
		assert.False(t, applied)
	}

	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember} {
		t.Run("tenant "+string(role)+" gets defaults on a trigger and a group", func(t *testing.T) {
			e := setup()
			account := member(t, e, role)
			requireDefaults(t, e, account, domain.PaneScopeTrigger, tenantTrigger(t, e).ID)
			requireDefaults(t, e, account, domain.PaneScopeGroup, tenantGroup(t, e).ID)
		})
	}

	t.Run("a grantee with manage gets defaults", func(t *testing.T) {
		e := setup()
		trigger := publicTrigger(t, e)
		account := grant(t, e, trigger.ID, string(domain.PermissionManage))
		requireDefaults(t, e, account, domain.PaneScopeTrigger, trigger.ID)
	})

	t.Run("a tenant viewer gets none on a trigger or a group", func(t *testing.T) {
		e := setup()
		viewer := member(t, e, domain.TenantRoleViewer)
		requireNoWrite(t, e, viewer, domain.PaneScopeTrigger, tenantTrigger(t, e).ID)
		requireNoWrite(t, e, member(t, e, domain.TenantRoleViewer), domain.PaneScopeGroup, tenantGroup(t, e).ID)
	})

	t.Run("a grantee without manage gets none", func(t *testing.T) {
		e := setup()
		trigger := factory.ValidTrigger(uuid.New())
		require.NoError(t, e.triggers.Create(ctx, trigger))
		account := grant(t, e, trigger.ID, string(domain.PermissionRead))
		requireNoWrite(t, e, account, domain.PaneScopeTrigger, trigger.ID)
	})

	t.Run("a public-only reader gets none", func(t *testing.T) {
		e := setup()
		requireNoWrite(t, e, uuid.New(), domain.PaneScopeTrigger, publicTrigger(t, e).ID)
	})

	// requireSkipped expects the existing panes, no insert and no trace.
	requireSkipped := func(t *testing.T, e env, accountID uuid.UUID, scopeType domain.PaneScopeType, scopeID uuid.UUID) {
		t.Helper()
		own := domain.NewPane(accountID, scopeType, scopeID, "Mine", validPaneConfig())
		require.NoError(t, e.panes.Create(ctx, own))

		panes, err := e.svc.ListByScope(ctx, accountID, scopeType, scopeID)

		require.NoError(t, err)
		require.Len(t, panes, 1)
		assert.Equal(t, own.ID, panes[0].ID)
		applied, err := e.panes.HasDefaultsApplied(ctx, accountID, string(scopeType), scopeID)
		require.NoError(t, err)
		assert.False(t, applied)
	}

	t.Run("a failed trigger lookup inserts nothing and lists the panes", func(t *testing.T) {
		e := setup()
		account := uuid.New()
		trigger := seedOwnedTrigger(t, e.triggers, account)
		authz := NewAuthorizationService(&failingTriggers{e.triggers, 1}, e.access)
		e.svc = NewPaneService(e.panes, authz, e.groups).WithDefaultPanes(mock.NewMockEventRepository(), e.triggers)
		requireSkipped(t, e, account, domain.PaneScopeTrigger, trigger.ID)
	})

	t.Run("a failed membership lookup inserts nothing on a group", func(t *testing.T) {
		e := setup()
		account := member(t, e, domain.TenantRoleOwner)
		group := tenantGroup(t, e)
		e.svc.WithTenantMemberRepo(&failingMembers{e.members, 1})
		requireSkipped(t, e, account, domain.PaneScopeGroup, group.ID)
	})
}
