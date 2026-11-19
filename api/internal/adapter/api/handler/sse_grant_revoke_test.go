package handler_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/sse"
	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// TestPermissionService_RevokeAccess_ReevaluatesLiveStreams covers BEC-223: a
// revoked grantee must not keep an authorized stream, wired the way serve.go does
// (checkers on the manager, ClusterStreams on the permission service).
func TestPermissionService_RevokeAccess_ReevaluatesLiveStreams(t *testing.T) {
	ctx := context.Background()
	emitter := uuid.New()

	type env struct {
		testApp *testutil.TestApp
		manager *sse.Manager
		perm    *service.PermissionService
		owner   uuid.UUID
	}
	setup := func(t *testing.T) *env {
		t.Helper()
		testApp := testutil.NewTestApp()
		authz := service.NewAuthorizationService(testApp.TriggerRepo, testApp.TriggerAccessRepo).
			WithTenantMemberRepo(testApp.TenantMemberRepo)
		manager := sse.NewManager(config.SSEConfig{MaxClients: 10, MaxClientsPerUser: 10, ClientBufferSize: 4, HeartbeatInterval: time.Hour}).
			WithTriggerAccessChecker(func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error) {
				return authz.CanAccessTrigger(ctx, &service.AuthSubject{Type: "account", AccountID: accountID}, triggerID, domain.ActionStats)
			}).
			WithPublicOnlyChecker(func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error) {
				trigger, err := testApp.TriggerRepo.GetByID(ctx, triggerID)
				if err != nil {
					return false, err
				}
				return !authz.HasPrivilegedAccess(ctx, &service.AuthSubject{Type: "account", AccountID: accountID}, trigger, domain.ActionStats), nil
			})
		perm := service.NewPermissionService(testApp.TriggerRepo, testApp.TriggerAccessRepo, testApp.TriggerInvitationRepo).
			WithAuthorizationService(authz).
			WithStreamRegistry(sse.NewClusterStreams(manager, nil))
		return &env{testApp: testApp, manager: manager, perm: perm, owner: uuid.New()}
	}
	connect := func(t *testing.T, e *env, account uuid.UUID, triggerID uuid.UUID) *sse.Client {
		t.Helper()
		c := sse.NewClient(&account, []uuid.UUID{triggerID}, 4)
		require.NoError(t, e.manager.RegisterClient(c))
		return c
	}
	grant := func(t *testing.T, e *env, triggerID, account uuid.UUID) *domain.TriggerAccess {
		t.Helper()
		g := domain.NewTriggerAccess(triggerID, domain.SubjectTypeAccount, account, []string{domain.PermissionRead, domain.PermissionStats}, e.owner)
		require.NoError(t, e.testApp.TriggerAccessRepo.Grant(ctx, g))
		return g
	}
	got := func(t *testing.T, c *sse.Client) (string, bool) {
		t.Helper()
		select {
		case msg := <-c.Messages():
			return string(msg), true
		case <-time.After(200 * time.Millisecond):
			return "", false
		}
	}

	t.Run("private trigger: the revoked stream drops it, the others keep it", func(t *testing.T) {
		e := setup(t)
		trigger := factory.NewTriggerBuilder().WithAccountID(e.owner).Build()
		require.NoError(t, e.testApp.TriggerRepo.Create(ctx, trigger))
		revokedID, keptID := uuid.New(), uuid.New()
		revokedGrant := grant(t, e, trigger.ID, revokedID)
		grant(t, e, trigger.ID, keptID)
		revoked, kept, owner := connect(t, e, revokedID, trigger.ID), connect(t, e, keptID, trigger.ID), connect(t, e, e.owner, trigger.ID)

		require.NoError(t, e.perm.RevokeAccess(ctx, trigger.ID, e.owner, revokedGrant.ID))

		require.Eventually(t, func() bool { return len(revoked.Triggers()) == 0 }, 2*time.Second, 10*time.Millisecond)
		e.manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
		_, ok := got(t, revoked)
		assert.False(t, ok, "the revoked grantee receives nothing")
		raw, ok := got(t, kept)
		assert.True(t, ok)
		assert.Contains(t, raw, "_source_ip", "another grantee is untouched")
		raw, ok = got(t, owner)
		assert.True(t, ok)
		assert.Contains(t, raw, "_source_ip", "the owner is untouched")
	})

	t.Run("public trigger: the revoked stream becomes sanitized", func(t *testing.T) {
		e := setup(t)
		trigger := factory.NewTriggerBuilder().WithAccountID(e.owner).AsPublic().Build()
		require.NoError(t, e.testApp.TriggerRepo.Create(ctx, trigger))
		revokedID, keptID := uuid.New(), uuid.New()
		revokedGrant := grant(t, e, trigger.ID, revokedID)
		grant(t, e, trigger.ID, keptID)
		revoked, kept := connect(t, e, revokedID, trigger.ID), connect(t, e, keptID, trigger.ID)

		require.NoError(t, e.perm.RevokeAccess(ctx, trigger.ID, e.owner, revokedGrant.ID))

		require.Eventually(t, func() bool {
			e.manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			raw, ok := got(t, revoked)
			_, _ = got(t, kept)
			return ok && !strings.Contains(raw, "_source_ip")
		}, 3*time.Second, 10*time.Millisecond)

		e.manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
		raw, ok := got(t, kept)
		assert.True(t, ok)
		assert.Contains(t, raw, "_source_ip", "another grantee stays raw")
	})
}
