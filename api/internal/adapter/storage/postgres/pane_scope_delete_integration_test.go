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
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-296: deleting a trigger or a group, personal or tenant-owned, removes the
// panes that target it, and only those.
func TestPaneScopeDeletion(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)

	account := newIntegrationAccount(t, accountRepo, "pane-scope-delete")
	tenant := domain.NewTenant(account.ID, "pane tenant", "pane-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	panesOf := func(scopeType domain.PaneScopeType, scopeID uuid.UUID) int {
		return countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE scope_type = $1 AND scope_id = $2`, string(scopeType), scopeID)
	}
	addPane := func(scopeType domain.PaneScopeType, scopeID uuid.UUID, name string) {
		t.Helper()
		pane := domain.NewPane(account.ID, scopeType, scopeID, name, domain.PaneConfig{
			Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h,
		})
		require.NoError(t, paneRepo.Create(ctx, pane))
	}
	survivor := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "survivor", domain.VisibilityPrivate)
	addPane(domain.PaneScopeTrigger, survivor.ID, "survivor pane")

	t.Run("personal trigger", func(t *testing.T) {
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "personal", domain.VisibilityPrivate)
		addPane(domain.PaneScopeTrigger, trigger.ID, "a")
		addPane(domain.PaneScopeTrigger, trigger.ID, "b")
		require.Equal(t, 2, panesOf(domain.PaneScopeTrigger, trigger.ID))

		require.NoError(t, triggerRepo.Delete(ctx, trigger.ID))
		assert.Zero(t, panesOf(domain.PaneScopeTrigger, trigger.ID))
		assert.Equal(t, 1, panesOf(domain.PaneScopeTrigger, survivor.ID), "other scopes keep their panes")
	})

	t.Run("group", func(t *testing.T) {
		group := newIntegrationGroup(t, groupRepo, account.ID, "pane-group-"+uuid.NewString()[:8])
		addPane(domain.PaneScopeGroup, group.ID, "g")
		require.Equal(t, 1, panesOf(domain.PaneScopeGroup, group.ID))

		require.NoError(t, groupRepo.Delete(ctx, group.ID))
		assert.Zero(t, panesOf(domain.PaneScopeGroup, group.ID))
		assert.Equal(t, 1, panesOf(domain.PaneScopeTrigger, survivor.ID))
	})

	t.Run("tenant trigger", func(t *testing.T) {
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, account.ID, "tenant", domain.VisibilityPrivate)
		addPane(domain.PaneScopeTrigger, trigger.ID, "t")
		require.Equal(t, 1, panesOf(domain.PaneScopeTrigger, trigger.ID))

		require.NoError(t, triggerRepo.Delete(ctx, trigger.ID))
		assert.Zero(t, panesOf(domain.PaneScopeTrigger, trigger.ID))
		assert.Equal(t, 1, panesOf(domain.PaneScopeTrigger, survivor.ID))
	})
}

// BEC-296: migration 045 removes the panes whose trigger or group is gone and
// keeps the others.
func TestMigration045_PaneOrphanCleanup(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	account := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "pane-orphan")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)

	for {
		version, dirty, err := db.DB.MigrateStatus()
		require.NoError(t, err)
		require.False(t, dirty)
		if version <= 44 {
			break
		}
		require.NoError(t, db.DB.MigrateDown())
	}

	trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "live", domain.VisibilityPrivate)
	group := newIntegrationGroup(t, groupRepo, account.ID, "live-"+uuid.NewString()[:8])
	insert := func(scopeType string, scopeID uuid.UUID, name string) uuid.UUID {
		id := uuid.New()
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO panes (id, account_id, scope_type, scope_id, name, config)
			VALUES ($1, $2, $3, $4, $5, '{"viz":"bars"}'::jsonb)`,
			id, account.ID, scopeType, scopeID, name)
		require.NoError(t, err)
		return id
	}
	liveTrigger := insert("trigger", trigger.ID, "live trigger")
	liveGroup := insert("group", group.ID, "live group")
	goneTrigger := insert("trigger", uuid.New(), "gone trigger")
	goneGroup := insert("group", uuid.New(), "gone group")

	require.NoError(t, db.DB.MigrateUp())

	exists := func(id uuid.UUID) bool {
		return countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE id = $1`, id) == 1
	}
	assert.True(t, exists(liveTrigger))
	assert.True(t, exists(liveGroup))
	assert.False(t, exists(goneTrigger))
	assert.False(t, exists(goneGroup))
}
