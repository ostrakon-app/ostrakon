//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// seedAccountEvents creates an account with one trigger holding n events, each
// at a distinct timestamp.
func seedAccountEvents(t *testing.T, db *testhelpers.TestDB, n int) (*domain.Account, *domain.Trigger) {
	t.Helper()
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	account := newIntegrationAccount(t, accountRepo, "purge")
	trigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, account.ID, account.ID, account.ID, "purge-trigger", domain.VisibilityPrivate)

	base := time.Now().UTC().Add(-time.Hour)
	events := make([]*domain.Event, 0, n)
	for i := 0; i < n; i++ {
		event := domain.NewEvent(trigger.ID, json.RawMessage(`{}`), domain.PlanFree, &account.ID, domain.AuthTypeJWT)
		event.Time = base.Add(time.Duration(i) * time.Second)
		events = append(events, event)
	}
	require.NoError(t, eventRepo.BulkInsert(ctx, events))
	require.Equal(t, n, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID))
	return account, trigger
}

func TestAccountRepository_RequestDeletion_CutsAccess(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)

	account := newIntegrationAccount(t, accountRepo, "cut")
	suffix := uuid.NewString()[:8]
	require.NoError(t, postgres.NewAPIKeyRepository(db.DB).Create(ctx,
		domain.NewAPIKey(account.ID, "key", []string{"trigger:read:*"}, "sk_cut_"+suffix, "cut-key-hash-"+suffix)))
	require.NoError(t, postgres.NewRefreshTokenRepository(db.DB).Create(ctx,
		domain.NewRefreshToken(account.ID, "cut-refresh-"+suffix, time.Now().Add(time.Hour))))

	require.NoError(t, accountRepo.RequestDeletion(ctx, account.ID))

	stored, err := accountRepo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.NotNil(t, stored, "the row stays until the purge")
	require.True(t, stored.IsPendingDeletion())
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM api_keys WHERE account_id = $1`, account.ID))
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM refresh_tokens WHERE account_id = $1`, account.ID))

	// A retry is harmless and keeps the original request time.
	first := *stored.DeletionRequestedAt
	require.NoError(t, accountRepo.RequestDeletion(ctx, account.ID))
	again, err := accountRepo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	assert.True(t, first.Equal(*again.DeletionRequestedAt))
}

func TestAccountRepository_PurgeAccount(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	t.Run("purges the events in several short chunks", func(t *testing.T) {
		account, trigger := seedAccountEvents(t, db, 10)

		var chunks []int64
		repo := postgres.NewAccountRepository(db.DB).
			WithEventChunkSize(3).
			WithAfterEventChunk(func(n int64) { chunks = append(chunks, n) })
		require.NoError(t, repo.RequestDeletion(ctx, account.ID))

		purged, err := repo.PurgeAccount(ctx, account.ID)
		require.NoError(t, err)
		assert.True(t, purged)

		assert.Equal(t, []int64{3, 3, 3, 1}, chunks, "10 events with a chunk of 3")
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, trigger.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, account.ID))
	})

	t.Run("resumes after an interruption", func(t *testing.T) {
		account, trigger := seedAccountEvents(t, db, 7)

		// First run: the context is cancelled after the second chunk, as a
		// shutdown in the middle of a purge would.
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var seen int
		interrupted := postgres.NewAccountRepository(db.DB).
			WithEventChunkSize(2).
			WithAfterEventChunk(func(int64) {
				seen++
				if seen == 2 {
					cancel()
				}
			})
		require.NoError(t, interrupted.RequestDeletion(ctx, account.ID))

		purged, err := interrupted.PurgeAccount(runCtx, account.ID)
		require.Error(t, err)
		assert.False(t, purged)
		assert.Equal(t, 3, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID),
			"two committed chunks of 2 are gone, the rest waits")

		// The state lives in the database: the account is still listed.
		restarted := postgres.NewAccountRepository(db.DB).WithEventChunkSize(2)
		pending, err := restarted.ListPendingDeletion(ctx, 100)
		require.NoError(t, err)
		assert.Contains(t, pending, account.ID)

		// A fresh repository (a restarted instance) finishes the job.
		purged, err = restarted.PurgeAccount(ctx, account.ID)
		require.NoError(t, err)
		assert.True(t, purged)
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, account.ID))
		pending, err = restarted.ListPendingDeletion(ctx, 100)
		require.NoError(t, err)
		assert.NotContains(t, pending, account.ID)
	})

	t.Run("two workers in parallel purge once", func(t *testing.T) {
		account, trigger := seedAccountEvents(t, db, 6)

		var mu sync.Mutex
		var deleted int64
		started := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once

		first := postgres.NewAccountRepository(db.DB).
			WithEventChunkSize(2).
			WithAfterEventChunk(func(n int64) {
				mu.Lock()
				deleted += n
				mu.Unlock()
				// Hold the purge after its first chunk so the second worker
				// provably overlaps with it.
				once.Do(func() {
					close(started)
					<-release
				})
			})
		second := postgres.NewAccountRepository(db.DB).
			WithEventChunkSize(2).
			WithAfterEventChunk(func(n int64) {
				mu.Lock()
				deleted += n
				mu.Unlock()
			})
		require.NoError(t, first.RequestDeletion(ctx, account.ID))

		type result struct {
			purged bool
			err    error
		}
		firstDone := make(chan result, 1)
		go func() {
			purged, err := first.PurgeAccount(ctx, account.ID)
			firstDone <- result{purged, err}
		}()
		<-started

		purged, err := second.PurgeAccount(ctx, account.ID)
		require.NoError(t, err)
		assert.False(t, purged, "the account is being purged by the other worker")
		assert.Equal(t, 4, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID),
			"the second worker must not touch the events")

		close(release)
		res := <-firstDone
		require.NoError(t, res.err)
		assert.True(t, res.purged)

		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, int64(6), deleted, "each event deleted exactly once")
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, account.ID))
	})

	t.Run("never purges an account that is not pending deletion", func(t *testing.T) {
		account, trigger := seedAccountEvents(t, db, 2)
		repo := postgres.NewAccountRepository(db.DB)

		purged, err := repo.PurgeAccount(ctx, account.ID)
		require.NoError(t, err)
		assert.False(t, purged)
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, account.ID))
		assert.Equal(t, 2, countRows(t, db.Pool, `SELECT COUNT(*) FROM events WHERE trigger_id = $1`, trigger.ID))
	})
}

// TestAccountRepository_DeletionVsTenantJoin covers the race between an account
// deletion and a third party joining a tenant the account owns: the purge
// destroys owned tenants, so nobody may join one once the request is in.
func TestAccountRepository_DeletionVsTenantJoin(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	invitationRepo := postgres.NewTenantInvitationRepository(db.DB)

	// newOwnedTenant creates a solo tenant owned by a fresh account, with an
	// open invitation on it.
	newOwnedTenant := func(t *testing.T) (*domain.Account, *domain.Tenant, *domain.TenantInvitation) {
		t.Helper()
		owner := newIntegrationAccount(t, accountRepo, "join-owner")
		tenant := domain.NewTenant(owner.ID, "Owned", "owned-"+uuid.NewString()[:8], nil)
		require.NoError(t, tenantRepo.Create(ctx, tenant))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, owner.ID, domain.TenantRoleOwner, nil)))
		invitation, err := domain.NewTenantInvitation(tenant.ID, domain.TenantRoleMember, owner.ID, time.Hour)
		require.NoError(t, err)
		require.NoError(t, invitationRepo.Create(ctx, invitation))
		return owner, tenant, invitation
	}

	t.Run("the request removes the open invitations so they can no longer be accepted", func(t *testing.T) {
		owner, _, invitation := newOwnedTenant(t)

		require.NoError(t, accountRepo.RequestDeletion(ctx, owner.ID))

		found, err := invitationRepo.GetByToken(ctx, invitation.Token)
		require.NoError(t, err)
		assert.Nil(t, found, "an acceptance after the request must find no invitation")
	})

	t.Run("a member who joined before the request makes it refuse and keeps the invitations", func(t *testing.T) {
		owner, tenant, invitation := newOwnedTenant(t)
		joiner := newIntegrationAccount(t, accountRepo, "join-member")
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, joiner.ID, domain.TenantRoleMember, &owner.ID)))

		err := accountRepo.RequestDeletion(ctx, owner.ID)

		require.ErrorIs(t, err, port.ErrSharedTenantOwned)
		found, err := invitationRepo.GetByToken(ctx, invitation.Token)
		require.NoError(t, err)
		assert.NotNil(t, found, "a refused request changes nothing")
	})

	t.Run("the purge aborts when a member joined after the request", func(t *testing.T) {
		owner, tenant, _ := newOwnedTenant(t)
		require.NoError(t, accountRepo.RequestDeletion(ctx, owner.ID))

		// An accept that read its invitation before the request but inserted
		// the membership after it.
		joiner := newIntegrationAccount(t, accountRepo, "late-member")
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(tenant.ID, joiner.ID, domain.TenantRoleMember, &owner.ID)))

		purged, err := accountRepo.PurgeAccount(ctx, owner.ID)

		require.ErrorIs(t, err, port.ErrSharedTenantOwned)
		assert.False(t, purged)
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenants WHERE id = $1`, tenant.ID),
			"the shared workspace survives")
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_members WHERE tenant_id = $1 AND account_id = $2`,
			tenant.ID, joiner.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM accounts WHERE id = $1`, owner.ID))
	})
}
