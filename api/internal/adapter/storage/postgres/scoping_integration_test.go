//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/storage/postgres"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/testing/testhelpers"
)

// newIntegrationGroup creates an account-owned group with a unique name.
func newIntegrationGroup(t *testing.T, repo *postgres.GroupRepository, accountID uuid.UUID, name string) *domain.Group {
	t.Helper()
	group := domain.NewGroup(accountID, name, "#3B82F6", "folder")
	require.NoError(t, repo.Create(context.Background(), group))
	return group
}

// newIntegrationPane creates a trigger-scoped pane owned by accountID.
func newIntegrationPane(t *testing.T, repo *postgres.PaneRepository, accountID, scopeID uuid.UUID, name string, pinned bool) *domain.Pane {
	t.Helper()
	pane := domain.NewPane(accountID, domain.PaneScopeTrigger, scopeID, name, domain.PaneConfig{
		Viz:       domain.PaneVizBars,
		Dimension: "metadata.hour",
		Range:     domain.PaneRange24h,
		Interval:  domain.PaneInterval1h,
	}, pinned)
	require.NoError(t, repo.Create(context.Background(), pane))
	return pane
}

// TestTriggerRepository_AccountScoping covers the account-owned trigger list
// boundary: an account's triggers are selected with
// (owner_type = 'account' AND owner_id = $1) only — the deprecated account_id
// mirror is no longer read — so neither another account's triggers nor a
// tenant's triggers leak into the list.
func TestTriggerRepository_AccountScoping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	accountA := newIntegrationAccount(t, accountRepo, "scoping-a")
	accountB := newIntegrationAccount(t, accountRepo, "scoping-b")

	// Tenant owned by B; A is not a member of it.
	tenant := domain.NewTenant(accountB.ID, "B tenant", "b-scoping-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	triggerA := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountA.ID, accountA.ID, accountA.ID, "a-trigger", domain.VisibilityPrivate)
	triggerB := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountB.ID, accountB.ID, accountB.ID, "b-trigger", domain.VisibilityPrivate)
	tenantTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, accountB.ID, "tenant-trigger", domain.VisibilityTenant)

	t.Run("list returns only the account's own triggers", func(t *testing.T) {
		got, err := triggerRepo.GetByAccountID(ctx, accountA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, triggerA.ID, got[0].ID)
	})

	t.Run("count matches the scoped list", func(t *testing.T) {
		n, err := triggerRepo.CountByAccountID(ctx, accountA.ID)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	})

	t.Run("name lookup cannot read another account's trigger", func(t *testing.T) {
		got, err := triggerRepo.GetByAccountIDAndName(ctx, accountA.ID, triggerB.Name)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("tag-filtered list is scoped too", func(t *testing.T) {
		triggerA.Tags = []string{"scoped"}
		require.NoError(t, triggerRepo.Update(ctx, triggerA))
		triggerB.Tags = []string{"scoped"}
		require.NoError(t, triggerRepo.Update(ctx, triggerB))
		tenantTrigger.Tags = []string{"scoped"}
		require.NoError(t, triggerRepo.Update(ctx, tenantTrigger))

		got, err := triggerRepo.GetByAccountIDWithTags(ctx, accountA.ID, []string{"scoped"})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, triggerA.ID, got[0].ID)
	})
}

// TestTriggerRepository_OwnerScoping covers the owner-scoped trigger reads:
// GetByOwner filters on both owner_type and owner_id, so a tenant lookup never
// returns another tenant's triggers and an account lookup never returns another
// account's triggers.
func TestTriggerRepository_OwnerScoping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	accountA := newIntegrationAccount(t, accountRepo, "owner-scoping-a")
	accountB := newIntegrationAccount(t, accountRepo, "owner-scoping-b")

	tenantA := domain.NewTenant(accountA.ID, "A tenant", "a-scoping-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantA))
	tenantB := domain.NewTenant(accountB.ID, "B tenant", "b-scoping-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantB))

	triggerA := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountA.ID, accountA.ID, accountA.ID, "a-account", domain.VisibilityPrivate)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, accountB.ID, accountB.ID, accountB.ID, "b-account", domain.VisibilityPrivate)
	tenantTriggerA := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantA.ID, uuid.Nil, accountA.ID, "a-tenant", domain.VisibilityTenant)
	newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenantB.ID, uuid.Nil, accountB.ID, "b-tenant", domain.VisibilityTenant)

	t.Run("account owner returns only that account's triggers", func(t *testing.T) {
		got, err := triggerRepo.GetByOwner(ctx, string(domain.OwnerTypeAccount), accountA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, triggerA.ID, got[0].ID)
	})

	t.Run("tenant owner returns only that tenant's triggers", func(t *testing.T) {
		got, err := triggerRepo.GetByOwner(ctx, string(domain.OwnerTypeTenant), tenantA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, tenantTriggerA.ID, got[0].ID)
	})
}

// TestGroupRepository_AccountScoping covers the group owner boundary: an
// account's group list and name lookup filter on owner_type and owner_id, so
// another account's groups and tenant-owned groups are never returned.
func TestGroupRepository_AccountScoping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	accountA := newIntegrationAccount(t, accountRepo, "group-scoping-a")
	accountB := newIntegrationAccount(t, accountRepo, "group-scoping-b")

	tenant := domain.NewTenant(accountB.ID, "B tenant", "group-scoping-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	groupA := newIntegrationGroup(t, groupRepo, accountA.ID, "a-group")
	groupB := newIntegrationGroup(t, groupRepo, accountB.ID, "b-group")
	require.NoError(t, groupRepo.Create(ctx, domain.NewTenantGroup(tenant.ID, accountB.ID, "tenant-group", "#6366F1", "folder")))

	t.Run("list returns only the account's own groups", func(t *testing.T) {
		got, err := groupRepo.GetByOwner(ctx, string(domain.OwnerTypeAccount), accountA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, groupA.ID, got[0].ID)
	})

	t.Run("name lookup cannot read another account's group", func(t *testing.T) {
		got, err := groupRepo.GetByOwnerAndName(ctx, string(domain.OwnerTypeAccount), accountA.ID, groupB.Name)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
}

// TestGroupRepository_OwnerScoping covers the tenant-owned group list boundary:
// GetByOwner on a tenant returns only that tenant's groups, so neither another
// tenant's groups nor a personal group leak into the owner-scoped list.
func TestGroupRepository_OwnerScoping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	accountA := newIntegrationAccount(t, accountRepo, "group-owner-a")
	accountB := newIntegrationAccount(t, accountRepo, "group-owner-b")

	tenantA := domain.NewTenant(accountA.ID, "A tenant", "group-owner-a-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantA))
	tenantB := domain.NewTenant(accountB.ID, "B tenant", "group-owner-b-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantB))

	newIntegrationGroup(t, groupRepo, accountA.ID, "a-personal")
	tenantGroupA := domain.NewTenantGroup(tenantA.ID, accountA.ID, "a-tenant", "#6366F1", "folder")
	require.NoError(t, groupRepo.Create(ctx, tenantGroupA))
	require.NoError(t, groupRepo.Create(ctx, domain.NewTenantGroup(tenantB.ID, accountB.ID, "b-tenant", "#6366F1", "folder")))

	t.Run("tenant owner returns only that tenant's groups", func(t *testing.T) {
		got, err := groupRepo.GetByOwner(ctx, string(domain.OwnerTypeTenant), tenantA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, tenantA.ID, got[0].OwnerID)
		assert.Equal(t, domain.OwnerTypeTenant, got[0].OwnerType)
	})
}

// TestPaneRepository_AccountScoping covers the pane account boundary: every
// scoped pane read and write carries account_id in its WHERE clause, so an
// account can neither list nor modify nor delete another account's panes.
func TestPaneRepository_AccountScoping(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)

	accountA := newIntegrationAccount(t, accountRepo, "pane-scoping-a")
	accountB := newIntegrationAccount(t, accountRepo, "pane-scoping-b")

	scopeID := uuid.New()
	paneA := newIntegrationPane(t, paneRepo, accountA.ID, scopeID, "a-pane", false)
	newIntegrationPane(t, paneRepo, accountB.ID, scopeID, "b-pane", false)

	t.Run("list by scope returns only the account's own panes", func(t *testing.T) {
		got, err := paneRepo.ListByScope(ctx, accountA.ID, string(domain.PaneScopeTrigger), scopeID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, paneA.ID, got[0].ID)
	})

	t.Run("pinned list is scoped to the account", func(t *testing.T) {
		_, err := paneRepo.SetPinned(ctx, paneA.ID, accountA.ID, ptr(true))
		require.NoError(t, err)
		pinnedB := newIntegrationPane(t, paneRepo, accountB.ID, uuid.New(), "b-pinned", true)

		got, err := paneRepo.ListPinnedByAccount(ctx, accountA.ID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, paneA.ID, got[0].ID)

		gotB, err := paneRepo.ListPinnedByAccount(ctx, accountB.ID)
		require.NoError(t, err)
		require.Len(t, gotB, 1)
		assert.Equal(t, pinnedB.ID, gotB[0].ID)
	})

	t.Run("update cannot touch another account's pane", func(t *testing.T) {
		name := "hijacked"
		got, err := paneRepo.Update(ctx, paneA.ID, accountB.ID, port.PaneUpdate{Name: &name})
		require.NoError(t, err)
		assert.Nil(t, got)

		still, err := paneRepo.Get(ctx, paneA.ID)
		require.NoError(t, err)
		require.NotNil(t, still)
		assert.Equal(t, "a-pane", still.Name)
	})

	t.Run("set pinned cannot touch another account's pane", func(t *testing.T) {
		got, err := paneRepo.SetPinned(ctx, paneA.ID, accountB.ID, ptr(true))
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("delete cannot remove another account's pane", func(t *testing.T) {
		require.NoError(t, paneRepo.Delete(ctx, paneA.ID, accountB.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE id = $1`, paneA.ID))
	})
}

// ptr returns a pointer to a bool, mirroring service.Ptr without importing the
// service package into a repository test.
func ptr(v bool) *bool {
	return &v
}
