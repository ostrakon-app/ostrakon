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
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
	"github.com/hokanosekai/becounted/api/migrations"
)

// TestTriggerVisibilityMigration covers 031/032 (BEC-188). The database comes
// up fully migrated, so 032 is rolled back to get the legacy three-value enum,
// legacy rows are written, then 031 is replayed and 032 applied again.
func TestTriggerVisibilityMigration(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "vis-migration")
	tenant := domain.NewTenant(owner.ID, "vis-tenant", "vis-tenant-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	backfill, err := migrations.FS.ReadFile("031_backfill_trigger_visibility.up.sql")
	require.NoError(t, err)

	// Back to the legacy enum (032 down), where 'tenant' exists again. Later
	// migrations sit on top of 032, so step down until version 31.
	for {
		version, dirty, err := db.DB.MigrateStatus()
		require.NoError(t, err)
		require.False(t, dirty)
		if version <= 31 {
			break
		}
		require.NoError(t, db.DB.MigrateDown())
	}

	legacy := func(owned domain.OwnerType, visibility string, tags []string) uuid.UUID {
		var tr *domain.Trigger
		if owned == domain.OwnerTypeTenant {
			tr = newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "legacy", domain.VisibilityPrivate)
		} else {
			tr = newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "legacy", domain.VisibilityPrivate)
		}
		_, err := db.Pool.Exec(ctx, `UPDATE triggers SET visibility = $2::trigger_visibility, tags = $3 WHERE id = $1`, tr.ID, visibility, tags)
		require.NoError(t, err)
		return tr.ID
	}
	state := func(id uuid.UUID) (visibility string, tags []string) {
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT visibility::text, tags FROM triggers WHERE id = $1`, id).Scan(&visibility, &tags))
		return
	}

	tenantTrigger := legacy(domain.OwnerTypeTenant, "tenant", []string{"prod"})
	tenantTaggedPublic := legacy(domain.OwnerTypeTenant, "tenant", []string{"public", "prod"})
	staleTag := legacy(domain.OwnerTypeAccount, "private", []string{"public"})
	publicTagged := legacy(domain.OwnerTypeAccount, "public", []string{"public", "demo"})
	publicUntagged := legacy(domain.OwnerTypeAccount, "public", []string{"demo"})
	plain := legacy(domain.OwnerTypeAccount, "private", []string{"ops"})

	_, err = db.Pool.Exec(ctx, string(backfill))
	require.NoError(t, err)

	for name, c := range map[string]struct {
		id         uuid.UUID
		visibility string
		tags       []string
	}{
		"tenant becomes private":                         {tenantTrigger, "private", []string{"prod"}},
		"tenant with public tag: private, tag removed":   {tenantTaggedPublic, "private", []string{"prod"}},
		"stale public tag is not promoted":               {staleTag, "private", []string{}},
		"public trigger stays public, technical tag out": {publicTagged, "public", []string{"demo"}},
		"public without the tag is untouched":            {publicUntagged, "public", []string{"demo"}},
		"unrelated private trigger is untouched":         {plain, "private", []string{"ops"}},
	} {
		visibility, tags := state(c.id)
		assert.Equal(t, c.visibility, visibility, name)
		assert.Equal(t, c.tags, tags, name)
	}

	// Replaying the data migration is a no-op.
	_, err = db.Pool.Exec(ctx, string(backfill))
	require.NoError(t, err)

	// Schema half: the enum loses 'tenant', the rows and the default survive.
	require.NoError(t, db.DB.MigrateUp())
	assert.Equal(t, []string{"private", "public"},
		queryStrings(t, db, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = 'trigger_visibility' ORDER BY enumsortorder`))
	visibility, _ := state(publicTagged)
	assert.Equal(t, "public", visibility)
	_, err = db.Pool.Exec(ctx, `UPDATE triggers SET visibility = 'tenant'::text::trigger_visibility WHERE id = $1`, plain)
	assert.Error(t, err, "tenant is no longer a valid visibility")
	// The check constraint still ties public events to public visibility.
	_, err = db.Pool.Exec(ctx, `UPDATE triggers SET allow_public_events = TRUE WHERE id = $1`, plain)
	assert.Error(t, err)
	_, err = db.Pool.Exec(ctx, `UPDATE triggers SET allow_public_events = TRUE WHERE id = $1`, publicUntagged)
	assert.NoError(t, err)
}

func queryStrings(t *testing.T, db *testhelpers.TestDB, query string) []string {
	t.Helper()
	rows, err := db.Pool.Query(context.Background(), query)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

// TestPublicTriggerTransferResetsPublicEvents covers BEC-188: moving a public
// trigger that accepts public events (to a tenant, to an account, or out of a
// deleted tenant) used to violate chk_public_events_requires_public_visibility
// and fail with a 500. The reset now happens in the same write.
func TestPublicTriggerTransferResetsPublicEvents(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "xfer-owner")
	tenant := domain.NewTenant(owner.ID, "xfer-tenant", "xfer-tenant-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, owner.ID, domain.TenantRoleOwner, nil)))

	svc := service.NewTenantService(tenantRepo, memberRepo, postgres.NewTenantInvitationRepository(db.DB), accountRepo).
		WithTriggerRepo(triggerRepo)

	publicWithEvents := func(ownerType domain.OwnerType, ownerID, accountID uuid.UUID) *domain.Trigger {
		tr := newIntegrationTrigger(t, triggerRepo, ownerType, ownerID, accountID, owner.ID, "pub", domain.VisibilityPublic)
		tr.AllowPublicEvents = true
		require.NoError(t, triggerRepo.Update(ctx, tr))
		return tr
	}
	assertPrivate := func(id uuid.UUID) {
		t.Helper()
		got, err := triggerRepo.GetByID(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
		assert.False(t, got.AllowPublicEvents)
	}

	t.Run("account to tenant", func(t *testing.T) {
		tr := publicWithEvents(domain.OwnerTypeAccount, owner.ID, owner.ID)
		require.NoError(t, svc.TransferTriggerToTenant(ctx, owner.ID, tr.ID, tenant.ID))
		assertPrivate(tr.ID)
	})

	t.Run("tenant to account", func(t *testing.T) {
		tr := publicWithEvents(domain.OwnerTypeTenant, tenant.ID, uuid.Nil)
		require.NoError(t, svc.TransferTriggerToAccount(ctx, owner.ID, tr.ID, owner.ID))
		assertPrivate(tr.ID)
	})

	t.Run("tenant deletion in transfer mode", func(t *testing.T) {
		other := domain.NewTenant(owner.ID, "xfer-del", "xfer-del-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, other))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(other.ID, owner.ID, domain.TenantRoleOwner, nil)))
		tr := publicWithEvents(domain.OwnerTypeTenant, other.ID, uuid.Nil)

		got, err := tenantRepo.DeleteWithTriggers(ctx, other.ID, true)
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{tr.ID}, got.TransferredTriggerIDs)
		assertPrivate(tr.ID)
	})
}
