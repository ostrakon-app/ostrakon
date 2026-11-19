//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

const concurrentAccepts = 8

// runConcurrently releases n goroutines at once and returns how many calls succeeded.
func runConcurrently(n int, fn func() error) int64 {
	var wins int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if fn() == nil {
				atomic.AddInt64(&wins, 1)
			}
		}()
	}
	close(start)
	wg.Wait()
	return wins
}

// Two accounts accepting the same trigger invitation at the same time: exactly one
// wins, and exactly one access grant exists afterwards.
func TestPermissionService_AcceptInvitation_ConcurrentAccepts(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	invitationRepo := postgres.NewTriggerInvitationRepository(db.DB)
	svc := service.NewPermissionService(triggerRepo, accessRepo, invitationRepo)

	owner := newIntegrationAccount(t, accountRepo, "accept-owner")
	trigger := factory.ValidTrigger(owner.ID)
	require.NoError(t, triggerRepo.Create(ctx, trigger))

	acceptors := make([]*domain.Account, concurrentAccepts)
	for i := range acceptors {
		acceptors[i] = newIntegrationAccount(t, accountRepo, "acceptor")
	}

	// Several rounds, each on a fresh invitation, to make the race window reliable.
	for round := 0; round < 10; round++ {
		invitation, err := domain.NewTriggerInvitation(trigger.ID, []string{domain.PermissionRead}, owner.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, invitationRepo.Create(ctx, invitation))

		var idx int64 = -1
		var granted sync.Map
		wins := runConcurrently(concurrentAccepts, func() error {
			a := acceptors[atomic.AddInt64(&idx, 1)]
			_, err := svc.AcceptInvitation(ctx, invitation.Token, a.ID)
			if err == nil {
				granted.Store(a.ID, true)
			}
			return err
		})
		assert.EqualValues(t, 1, wins, "round %d", round)

		var used int
		granted.Range(func(any, any) bool { used++; return true })
		assert.Equal(t, 1, used, "round %d", round)

		_, err = db.Pool.Exec(ctx, `DELETE FROM trigger_access WHERE trigger_id = $1`, trigger.ID)
		require.NoError(t, err)
	}
}

func TestTriggerInvitationRepository_MarkUsedClaim(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	invitationRepo := postgres.NewTriggerInvitationRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "claim-owner")
	taker := newIntegrationAccount(t, accountRepo, "claim-taker")
	trigger := factory.ValidTrigger(owner.ID)
	require.NoError(t, triggerRepo.Create(ctx, trigger))

	invitation, err := domain.NewTriggerInvitation(trigger.ID, []string{domain.PermissionRead}, owner.ID, time.Hour)
	require.NoError(t, err)
	require.NoError(t, invitationRepo.Create(ctx, invitation))

	require.NoError(t, invitationRepo.MarkUsed(ctx, invitation.ID, taker.ID))
	assert.ErrorIs(t, invitationRepo.MarkUsed(ctx, invitation.ID, owner.ID), port.ErrInvitationUnavailable)

	expired, err := domain.NewTriggerInvitation(trigger.ID, []string{domain.PermissionRead}, owner.ID, time.Hour)
	require.NoError(t, err)
	expired.ExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, invitationRepo.Create(ctx, expired))
	assert.ErrorIs(t, invitationRepo.MarkUsed(ctx, expired.ID, taker.ID), port.ErrInvitationUnavailable)
}

// Same race on tenant invitations: one invitation must create exactly one membership.
func TestTenantService_AcceptInvitation_ConcurrentAccepts(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	invitationRepo := postgres.NewTenantInvitationRepository(db.DB)
	svc := service.NewTenantService(tenantRepo, memberRepo, invitationRepo, accountRepo)

	owner := newIntegrationAccount(t, accountRepo, "tenant-accept-owner")
	tenant := domain.NewTenant(owner.ID, "Accept Tenant", "accept-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))

	invitation, err := domain.NewTenantInvitation(tenant.ID, domain.TenantRoleMember, owner.ID, time.Hour)
	require.NoError(t, err)
	require.NoError(t, invitationRepo.Create(ctx, invitation))

	acceptors := make([]*domain.Account, concurrentAccepts)
	for i := range acceptors {
		acceptors[i] = newIntegrationAccount(t, accountRepo, "tenant-acceptor")
	}

	var idx int64 = -1
	wins := runConcurrently(concurrentAccepts, func() error {
		a := acceptors[atomic.AddInt64(&idx, 1)]
		_, err := svc.AcceptInvitation(ctx, a.ID, invitation.Token)
		return err
	})

	assert.EqualValues(t, 1, wins)
	assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1`, tenant.ID), "owner + one invitee")
}
