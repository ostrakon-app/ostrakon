//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestPaneDefaults(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	authz := service.NewAuthorizationService(triggerRepo, postgres.NewTriggerAccessRepository(db.DB)).
		WithTenantMemberRepo(memberRepo)
	svc := service.NewPaneService(paneRepo, authz, groupRepo).
		WithTenantMemberRepo(memberRepo).
		WithDefaultPanes(eventRepo, triggerRepo)

	traces := func(t *testing.T, scopeID uuid.UUID) int {
		t.Helper()
		return countRows(t, db.Pool, `SELECT COUNT(*) FROM pane_defaults_applied WHERE scope_id = $1`, scopeID)
	}
	paneCount := func(t *testing.T, accountID, scopeID uuid.UUID) int {
		t.Helper()
		return countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE account_id = $1 AND scope_id = $2`, accountID, scopeID)
	}

	t.Run("two concurrent GETs create a single set of panes", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-race")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "race", domain.VisibilityPrivate)

		const callers = 8
		start := make(chan struct{})
		results := make([][]*domain.Pane, callers)
		errs := make([]error, callers)
		var wg sync.WaitGroup
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				results[i], errs[i] = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
			}(i)
		}
		close(start)
		wg.Wait()

		for i := 0; i < callers; i++ {
			require.NoError(t, errs[i])
		}
		assert.Equal(t, 2, paneCount(t, account.ID, trigger.ID), "map + punch card, once")
		assert.Equal(t, 1, traces(t, trigger.ID))
	})

	t.Run("ApplyDefaults called concurrently has a single winner", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-apply")
		scopeID := uuid.New()

		const callers = 8
		start := make(chan struct{})
		won := make([]bool, callers)
		errs := make([]error, callers)
		var wg sync.WaitGroup
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				panes := []*domain.Pane{domain.NewPane(account.ID, domain.PaneScopeTrigger, scopeID, "p", domain.PaneConfig{
					Viz: domain.PaneVizMap, Dimension: "@country", Range: domain.PaneRange24h, Interval: domain.PaneInterval1h,
				})}
				<-start
				won[i], errs[i] = paneRepo.ApplyDefaults(ctx, account.ID, "trigger", scopeID, panes)
			}(i)
		}
		close(start)
		wg.Wait()

		winners := 0
		for i := 0; i < callers; i++ {
			require.NoError(t, errs[i])
			if won[i] {
				winners++
			}
		}
		assert.Equal(t, 1, winners)
		assert.Equal(t, 1, paneCount(t, account.ID, scopeID))
	})

	t.Run("deleting every pane does not bring them back", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-delete")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "del", domain.VisibilityPrivate)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		require.Len(t, panes, 2)
		for _, pane := range panes {
			require.NoError(t, svc.Delete(ctx, account.ID, pane.ID))
		}

		panes, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		assert.Empty(t, panes)
	})

	t.Run("a deleted default pane does not come back", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-delete-one")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "del-one", domain.VisibilityPrivate)

		panes, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		require.Len(t, panes, 2)
		require.NoError(t, svc.Delete(ctx, account.ID, panes[0].ID))

		for i := 0; i < 2; i++ {
			left, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
			require.NoError(t, err)
			require.Len(t, left, 1, "the deleted default is not recreated")
			assert.Equal(t, panes[1].ID, left[0].ID)
		}
		assert.Equal(t, 1, traces(t, trigger.ID))
	})

	t.Run("an account that cannot read the trigger gets no panes and no trace", func(t *testing.T) {
		owner := newIntegrationAccount(t, accountRepo, "defaults-owner")
		stranger := newIntegrationAccount(t, accountRepo, "defaults-stranger")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "priv", domain.VisibilityPrivate)

		_, err := svc.ListByScope(ctx, stranger.ID, domain.PaneScopeTrigger, trigger.ID)

		assert.ErrorIs(t, err, service.ErrPaneForbidden)
		assert.Equal(t, 0, traces(t, trigger.ID))
		assert.Equal(t, 0, paneCount(t, stranger.ID, trigger.ID))
	})

	newOrgTrigger := func(t *testing.T, prefix string, role domain.TenantRole) (owner, member *domain.Account, trigger *domain.Trigger) {
		t.Helper()
		owner = newIntegrationAccount(t, accountRepo, prefix+"-owner")
		member = newIntegrationAccount(t, accountRepo, prefix+"-member")
		tenant := domain.NewTenant(owner.ID, "org", "org-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, owner.ID, domain.TenantRoleOwner, nil)))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, member.ID, role, nil)))
		trigger = newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "org-t", domain.VisibilityPrivate)
		return owner, member, trigger
	}

	t.Run("an org viewer reads an org trigger and gets no default panes", func(t *testing.T) {
		_, viewer, trigger := newOrgTrigger(t, "defaults-org-viewer", domain.TenantRoleViewer)

		panes, err := svc.ListByScope(ctx, viewer.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Empty(t, panes)
		assert.Equal(t, 0, paneCount(t, viewer.ID, trigger.ID))
		assert.Equal(t, 0, traces(t, trigger.ID))
	})

	t.Run("an org admin gets own defaults on an org trigger", func(t *testing.T) {
		owner, admin, trigger := newOrgTrigger(t, "defaults-org-admin", domain.TenantRoleAdmin)

		panes, err := svc.ListByScope(ctx, admin.ID, domain.PaneScopeTrigger, trigger.ID)

		require.NoError(t, err)
		assert.Len(t, panes, 2)
		assert.Equal(t, 2, paneCount(t, admin.ID, trigger.ID))
		assert.Equal(t, 0, paneCount(t, owner.ID, trigger.ID), "the owner's set is created at their own first GET")
		assert.Equal(t, 1, traces(t, trigger.ID))
	})

	t.Run("deleting a trigger or a group removes its traces", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-scope")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "scope", domain.VisibilityPrivate)
		group := newIntegrationGroup(t, groupRepo, account.ID, "scope-"+uuid.NewString()[:8])

		_, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		_, err = svc.ListByScope(ctx, account.ID, domain.PaneScopeGroup, group.ID)
		require.NoError(t, err)
		require.Equal(t, 1, traces(t, trigger.ID))
		require.Equal(t, 1, traces(t, group.ID))

		require.NoError(t, triggerRepo.Delete(ctx, trigger.ID))
		require.NoError(t, groupRepo.Delete(ctx, group.ID))

		assert.Equal(t, 0, traces(t, trigger.ID))
		assert.Equal(t, 0, traces(t, group.ID))
	})

	t.Run("deleting a tenant removes the traces of its triggers and groups", func(t *testing.T) {
		owner := newIntegrationAccount(t, accountRepo, "defaults-tenant")
		tenant := domain.NewTenant(owner.ID, "org", "org-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, owner.ID, domain.TenantRoleOwner, nil)))
		group := domain.NewTenantGroup(tenant.ID, "g", "#3B82F6", "folder")
		require.NoError(t, groupRepo.Create(ctx, group))
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "t", domain.VisibilityPrivate)

		_, err := svc.ListByScope(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		_, err = svc.ListByScope(ctx, owner.ID, domain.PaneScopeGroup, group.ID)
		require.NoError(t, err)

		_, err = tenantRepo.DeleteWithTriggers(ctx, tenant.ID, false)
		require.NoError(t, err)

		assert.Equal(t, 0, traces(t, trigger.ID))
		assert.Equal(t, 0, traces(t, group.ID))
	})

	t.Run("deleting an account removes its traces", func(t *testing.T) {
		account := newIntegrationAccount(t, accountRepo, "defaults-account")
		trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "acc", domain.VisibilityPrivate)
		_, err := svc.ListByScope(ctx, account.ID, domain.PaneScopeTrigger, trigger.ID)
		require.NoError(t, err)
		require.Equal(t, 1, traces(t, trigger.ID))

		_, err = db.Pool.Exec(ctx, `DELETE FROM triggers WHERE id = $1`, trigger.ID)
		require.NoError(t, err)
		_, err = db.Pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, account.ID)
		require.NoError(t, err)

		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM pane_defaults_applied WHERE account_id = $1`, account.ID))
	})
}
