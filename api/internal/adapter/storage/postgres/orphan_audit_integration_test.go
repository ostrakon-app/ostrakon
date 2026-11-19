//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestOrphanAudit covers BEC-185: tenant-owned triggers and groups whose tenant
// no longer exists are listed without side effects, and deleted with their
// events and panes only on Purge. Valid and personal rows are never touched.
func TestOrphanAudit(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	repo := postgres.NewOrphanAuditRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "orphan-owner")
	tenant := domain.NewTenant(owner.ID, "live", "live-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	addEvents := func(tr *domain.Trigger, n int) {
		t.Helper()
		events := make([]*domain.Event, 0, n)
		for i := 0; i < n; i++ {
			events = append(events, domain.NewEvent(tr.ID, json.RawMessage(`{}`), domain.PlanFree, &owner.ID, domain.AuthTypeJWT))
		}
		require.NoError(t, eventRepo.BulkInsert(ctx, events))
	}

	deadTenant := uuid.New()
	orphanTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, deadTenant, uuid.Nil, owner.ID, "orphan-t", domain.VisibilityPrivate)
	addEvents(orphanTrigger, 3)
	orphanPane := newIntegrationPane(t, paneRepo, owner.ID, orphanTrigger.ID, "orphan-pane")

	orphanGroup := domain.NewTenantGroup(deadTenant, "orphan-g", "#3B82F6", "folder")
	require.NoError(t, groupRepo.Create(ctx, orphanGroup))

	validTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "valid-t", domain.VisibilityPrivate)
	addEvents(validTrigger, 2)
	validGroup := domain.NewTenantGroup(tenant.ID, "valid-g", "#3B82F6", "folder")
	require.NoError(t, groupRepo.Create(ctx, validGroup))
	// Personal rows are never orphans, whatever their owner_id points to.
	personal := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "personal-t", domain.VisibilityPrivate)
	addEvents(personal, 1)

	count := func(query string, args ...any) int { return countRows(t, db.Pool, query, args...) }

	t.Run("List reports exactly the orphans and deletes nothing", func(t *testing.T) {
		report, err := repo.List(ctx)
		require.NoError(t, err)

		require.Len(t, report.Triggers, 1)
		assert.Equal(t, orphanTrigger.ID, report.Triggers[0].ID)
		assert.Equal(t, orphanTrigger.Name, report.Triggers[0].Name)
		assert.Equal(t, deadTenant, report.Triggers[0].OwnerID)
		assert.EqualValues(t, 3, report.Triggers[0].EventCount)
		assert.False(t, report.Triggers[0].CreatedAt.IsZero())
		require.Len(t, report.Groups, 1)
		assert.Equal(t, orphanGroup.ID, report.Groups[0].ID)
		assert.Equal(t, deadTenant, report.Groups[0].OwnerID)

		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM triggers WHERE id = $1`, orphanTrigger.ID))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM groups WHERE id = $1`, orphanGroup.ID))
		assert.Equal(t, 3, count(`SELECT COUNT(*) FROM events WHERE trigger_id = $1`, orphanTrigger.ID))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM panes WHERE id = $1`, orphanPane.ID))
	})

	t.Run("Purge deletes the orphans and their dependencies only", func(t *testing.T) {
		report, err := repo.Purge(ctx)
		require.NoError(t, err)
		require.Len(t, report.Triggers, 1)
		require.Len(t, report.Groups, 1)

		assert.Equal(t, 0, count(`SELECT COUNT(*) FROM triggers WHERE id = $1`, orphanTrigger.ID))
		assert.Equal(t, 0, count(`SELECT COUNT(*) FROM groups WHERE id = $1`, orphanGroup.ID))
		assert.Equal(t, 0, count(`SELECT COUNT(*) FROM events WHERE trigger_id = $1`, orphanTrigger.ID))
		assert.Equal(t, 0, count(`SELECT COUNT(*) FROM panes WHERE id = $1`, orphanPane.ID))

		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM triggers WHERE id = $1`, validTrigger.ID))
		assert.Equal(t, 2, count(`SELECT COUNT(*) FROM events WHERE trigger_id = $1`, validTrigger.ID))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM groups WHERE id = $1`, validGroup.ID))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM triggers WHERE id = $1`, personal.ID))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM events WHERE trigger_id = $1`, personal.ID))

		again, err := repo.List(ctx)
		require.NoError(t, err)
		assert.Empty(t, again.Triggers)
		assert.Empty(t, again.Groups)
	})
}
