//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/sse"
	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestTenantDeletion covers BEC-178 against a real database: the tenant, its
// triggers and their dependencies go (or move) in one transaction, a failure
// part-way rolls everything back, and the members' streams close on every
// instance once it has committed.
func TestTenantDeletion(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	paneRepo := postgres.NewPaneRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	// fixture builds a tenant with an owner, a plain member, two triggers (one
	// in a tenant group, with events and a pane each), a group pane, and a
	// bystander account-owned trigger of the owner that must never be touched.
	type fixture struct {
		owner, member *domain.Account
		tenant        *domain.Tenant
		triggers      []*domain.Trigger
		group         *domain.Group
		bystander     *domain.Trigger
	}
	newFixture := func(t *testing.T, name string) *fixture {
		t.Helper()
		f := &fixture{
			owner:  newIntegrationAccount(t, accountRepo, name+"-owner"),
			member: newIntegrationAccount(t, accountRepo, name+"-member"),
		}
		f.tenant = domain.NewTenant(f.owner.ID, name, name+"-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, f.tenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(f.tenant.ID, f.owner.ID, domain.TenantRoleOwner, nil)))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(f.tenant.ID, f.member.ID, domain.TenantRoleMember, nil)))

		f.group = domain.NewTenantGroup(f.tenant.ID, name+"-group", "#3B82F6", "folder")
		require.NoError(t, groupRepo.Create(ctx, f.group))

		for i := 0; i < 2; i++ {
			tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, f.tenant.ID, uuid.Nil, f.owner.ID, name+"-t", domain.VisibilityPrivate)
			if i == 0 {
				tr.GroupID = &f.group.ID
				require.NoError(t, triggerRepo.Update(ctx, tr))
			}
			f.triggers = append(f.triggers, tr)
			require.NoError(t, eventRepo.BulkInsert(ctx, []*domain.Event{
				domain.NewEvent(tr.ID, json.RawMessage(`{}`), domain.PlanFree, &f.owner.ID, domain.AuthTypeJWT),
				domain.NewEvent(tr.ID, json.RawMessage(`{}`), domain.PlanFree, &f.owner.ID, domain.AuthTypeJWT),
			}))
			newIntegrationPane(t, paneRepo, f.owner.ID, tr.ID, name+"-pane")
		}
		groupPane := domain.NewPane(f.owner.ID, domain.PaneScopeGroup, f.group.ID, name+"-gpane", domain.PaneConfig{
			Viz: domain.PaneVizBars, Dimension: "metadata.hour", Range: domain.PaneRange24h, Interval: domain.PaneInterval1h,
		})
		require.NoError(t, paneRepo.Create(ctx, groupPane))

		f.bystander = newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, f.owner.ID, f.owner.ID, f.owner.ID, name+"-mine", domain.VisibilityPrivate)
		return f
	}

	triggerIDs := func(f *fixture) []uuid.UUID {
		ids := make([]uuid.UUID, 0, len(f.triggers))
		for _, tr := range f.triggers {
			ids = append(ids, tr.ID)
		}
		return ids
	}
	scopeIDs := func(f *fixture) []uuid.UUID {
		return append(triggerIDs(f), f.group.ID)
	}

	assertNoOrphans := func(t *testing.T, f *fixture, wantPanes int) {
		t.Helper()
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, f.tenant.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM groups WHERE owner_type = 'tenant' AND owner_id = $1`, f.tenant.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, f.tenant.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1`, f.tenant.ID))
		assert.Equal(t, wantPanes, countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE scope_id = ANY($1)`, scopeIDs(f)),
			"group panes always go; trigger panes go with their trigger, stay with a transferred one")
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, f.bystander.ID),
			"the owner's personal trigger must survive")
	}

	t.Run("delete mode removes triggers, events, panes and groups", func(t *testing.T) {
		f := newFixture(t, "del")
		other := newFixture(t, "keep")

		got, err := tenantRepo.DeleteWithTriggers(ctx, f.tenant.ID, false)
		require.NoError(t, err)

		assertNoOrphans(t, f, 0)
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`, triggerIDs(f)),
			"no orphan event")
		assert.Empty(t, got.TransferredTriggerIDs)
		assert.ElementsMatch(t, []uuid.UUID{f.owner.ID, f.member.ID}, got.MemberIDs)
		assert.Len(t, got.DeletedTriggerIDs, 2)

		// Another tenant is untouched.
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, other.tenant.ID))
		assert.Equal(t, 4, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`, triggerIDs(other)))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM groups WHERE id = $1`, other.group.ID))
	})

	t.Run("transfer mode moves triggers to the owner", func(t *testing.T) {
		f := newFixture(t, "xfer")

		got, err := tenantRepo.DeleteWithTriggers(ctx, f.tenant.ID, true)
		require.NoError(t, err)

		assertNoOrphans(t, f, 2)
		assert.ElementsMatch(t, triggerIDs(f), got.TransferredTriggerIDs)
		assert.Equal(t, f.owner.ID, got.OwnerID)
		for _, tr := range f.triggers {
			moved, err := triggerRepo.GetByID(ctx, tr.ID)
			require.NoError(t, err)
			require.NotNil(t, moved)
			assert.Equal(t, domain.OwnerTypeAccount, moved.OwnerType)
			assert.Equal(t, f.owner.ID, moved.OwnerID)
			assert.Equal(t, f.owner.ID, moved.AccountID)
			assert.Equal(t, domain.VisibilityPrivate, moved.Visibility)
			assert.Nil(t, moved.GroupID)
		}
		assert.Equal(t, 4, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`, triggerIDs(f)),
			"events follow their trigger")
	})

	t.Run("unknown tenant is a no-op", func(t *testing.T) {
		got, err := tenantRepo.DeleteWithTriggers(ctx, uuid.New(), true)
		require.NoError(t, err)
		assert.Empty(t, got.MemberIDs)
		assert.Empty(t, got.TransferredTriggerIDs)
	})

	// A transfer whose names collide with the owner's personal triggers fails
	// with the conflicting names and rolls everything back (BEC-184).
	t.Run("transfer name conflict reports the names and rolls back", func(t *testing.T) {
		f := newFixture(t, "clash")
		personal := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, f.owner.ID, f.owner.ID, f.owner.ID, "clash-personal", domain.VisibilityPrivate)
		clashing := f.triggers[1]
		clashing.Name = personal.Name
		require.NoError(t, triggerRepo.Update(ctx, clashing))

		got, err := tenantRepo.DeleteWithTriggers(ctx, f.tenant.ID, true)

		require.Error(t, err)
		assert.Nil(t, got)
		var conflict *port.TransferNameConflictError
		require.ErrorAs(t, err, &conflict)
		assert.Equal(t, []string{personal.Name}, conflict.Names)

		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, f.tenant.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1`, f.tenant.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, f.tenant.ID),
			"no trigger may have moved")
		assert.Equal(t, 4, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`, triggerIDs(f)))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM groups WHERE id = $1`, f.group.ID))
		first, err := triggerRepo.GetByID(ctx, f.triggers[0].ID)
		require.NoError(t, err)
		require.NotNil(t, first.GroupID, "group_id must not be reset by a rolled-back transfer")
	})

	// A trigger committed for the tenant while the deletion runs has no foreign
	// key to stop it. The injected row trigger inserts one the moment the
	// transfer moves a trigger, standing in for that concurrent creation: it
	// must go with the tenant instead of keeping a dead owner_id, and it must be
	// reported so its streams are cleaned up. The transferred ones stay.
	t.Run("transfer mode sweeps triggers created during the deletion", func(t *testing.T) {
		f := newFixture(t, "race")
		_, err := db.Pool.Exec(ctx, `
			CREATE OR REPLACE FUNCTION spawn_tenant_straggler() RETURNS trigger AS $$
			DECLARE r triggers;
			BEGIN
				r := NEW;
				r.id := gen_random_uuid();
				r.owner_type := 'tenant';
				r.owner_id := OLD.owner_id;
				r.visibility := 'private';
				r.account_id := '00000000-0000-0000-0000-000000000000';
				r.name := 'straggler-' || r.id;
				INSERT INTO triggers SELECT r.*;
				RETURN NULL;
			END; $$ LANGUAGE plpgsql;
			CREATE TRIGGER spawn_tenant_straggler AFTER UPDATE ON triggers
			FOR EACH ROW WHEN (OLD.owner_type = 'tenant' AND NEW.owner_type = 'account')
			EXECUTE FUNCTION spawn_tenant_straggler();`)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, `DROP TRIGGER IF EXISTS spawn_tenant_straggler ON triggers`) })

		got, err := tenantRepo.DeleteWithTriggers(ctx, f.tenant.ID, true)
		require.NoError(t, err)

		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, f.tenant.ID),
			"no trigger may outlive the tenant with a dead owner_id")
		assert.ElementsMatch(t, triggerIDs(f), got.TransferredTriggerIDs)
		assert.Len(t, got.DeletedTriggerIDs, 2, "the stragglers are reported as deleted")
		for _, id := range triggerIDs(f) {
			assert.NotContains(t, got.DeletedTriggerIDs, id, "a transferred trigger must not be swept")
		}
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = ANY($1) AND owner_type = 'account'`, triggerIDs(f)))
	})

	// A failure after the transfer (here the final tenant DELETE) must undo the
	// transfer too: tenant, members and triggers exactly as before.
	rollback := func(t *testing.T, transfer bool) {
		f := newFixture(t, "rb")
		_, err := db.Pool.Exec(ctx, `
			CREATE OR REPLACE FUNCTION fail_tenant_delete() RETURNS trigger AS $$
			BEGIN RAISE EXCEPTION 'injected failure'; END;
			$$ LANGUAGE plpgsql;
			CREATE TRIGGER fail_tenant_delete BEFORE DELETE ON tenants
			FOR EACH ROW EXECUTE FUNCTION fail_tenant_delete();`)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, `DROP TRIGGER IF EXISTS fail_tenant_delete ON tenants`) })

		_, err = tenantRepo.DeleteWithTriggers(ctx, f.tenant.ID, transfer)
		require.Error(t, err)

		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, f.tenant.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1`, f.tenant.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE owner_type = 'tenant' AND owner_id = $1`, f.tenant.ID),
			"triggers must still belong to the tenant")
		assert.Equal(t, 4, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = ANY($1)`, triggerIDs(f)))
		assert.Equal(t, 3, countRows(t, db.Pool, `SELECT COUNT(*) FROM panes WHERE scope_id = ANY($1)`, scopeIDs(f)))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM groups WHERE id = $1`, f.group.ID))
		first, err := triggerRepo.GetByID(ctx, f.triggers[0].ID)
		require.NoError(t, err)
		require.NotNil(t, first.GroupID, "group_id must not be reset by a rolled-back transfer")
	}
	t.Run("failure after transfer rolls back", func(t *testing.T) { rollback(t, true) })
	t.Run("failure after delete rolls back", func(t *testing.T) { rollback(t, false) })

	// Service level: the member's streams on another instance close through
	// the Redis control channel once the deletion has committed.
	for _, transfer := range []bool{true, false} {
		name := "streams of every member close cross-instance, delete"
		if transfer {
			name = "streams of every member close cross-instance, transfer"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "sse")

			mr := miniredis.RunT(t)
			redisClient := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = redisClient.Close() })
			sseCfg := config.SSEConfig{MaxClients: 100, MaxClientsPerUser: 100, ClientBufferSize: 4}

			// Instance A handles the request; instance B only listens.
			managerA := sse.NewManager(sseCfg)
			publisher := sse.NewPublisher(redisClient, sseCfg)
			t.Cleanup(publisher.Shutdown)
			managerB := sse.NewManager(sseCfg)
			subscriber := sse.NewSubscriber(redisClient, managerB)
			require.NoError(t, subscriber.Start())
			t.Cleanup(func() { _ = subscriber.Stop() })

			trigger := f.triggers[0].ID
			ownerOnA := sse.NewClient(&f.owner.ID, []uuid.UUID{trigger}, 4)
			memberOnB := sse.NewClient(&f.member.ID, []uuid.UUID{trigger}, 4)
			require.NoError(t, managerA.RegisterClient(ownerOnA))
			require.NoError(t, managerB.RegisterClient(memberOnB))

			svc := service.NewTenantService(tenantRepo, memberRepo, postgres.NewTenantInvitationRepository(db.DB), accountRepo).
				WithStreamRegistry(sse.NewClusterStreams(managerA, publisher))

			require.NoError(t, svc.Delete(ctx, f.owner.ID, f.tenant.ID, transfer))

			for label, c := range map[string]*sse.Client{"owner (local)": ownerOnA, "member (other instance)": memberOnB} {
				select {
				case <-c.Done():
				case <-time.After(3 * time.Second):
					t.Fatalf("the stream of the %s was not closed", label)
				}
			}
		})
	}
}
