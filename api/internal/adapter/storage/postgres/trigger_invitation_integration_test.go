//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestPermissionService_DeleteInvitation_ScopedByTrigger covers the revoke
// boundary: the owner of T1 must not be able to delete T2's invitation by
// guessing its ID, and a miss must look the same as a nonexistent invitation.
func TestPermissionService_DeleteInvitation_ScopedByTrigger(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	invitationRepo := postgres.NewTriggerInvitationRepository(db.DB)
	svc := service.NewPermissionService(triggerRepo, accessRepo, invitationRepo)

	owner1 := newIntegrationAccount(t, accountRepo, "inv-del-owner1")
	owner2 := newIntegrationAccount(t, accountRepo, "inv-del-owner2")
	t1 := factory.ValidTrigger(owner1.ID)
	t2 := factory.ValidTrigger(owner2.ID)
	require.NoError(t, triggerRepo.Create(ctx, t1))
	require.NoError(t, triggerRepo.Create(ctx, t2))

	newInvitation := func(triggerID, createdBy uuid.UUID) uuid.UUID {
		inv := factory.NewTriggerInvitationBuilder().WithTriggerID(triggerID).WithCreatedBy(createdBy).WithReadPermission().Build()
		require.NoError(t, invitationRepo.Create(ctx, inv))
		return inv.ID
	}
	count := func(id uuid.UUID) int {
		return countRows(t, db.Pool, `SELECT COUNT(*) FROM trigger_invitations WHERE id = $1`, id)
	}

	inv1 := newInvitation(t1.ID, owner1.ID)
	inv2 := newInvitation(t2.ID, owner2.ID)

	t.Run("owner deletes an invitation of their trigger", func(t *testing.T) {
		require.NoError(t, svc.DeleteInvitation(ctx, t1.ID, owner1.ID, inv1))
		assert.Equal(t, 0, count(inv1))
	})

	t.Run("owner of T1 cannot delete an invitation of T2", func(t *testing.T) {
		err := svc.DeleteInvitation(ctx, t1.ID, owner1.ID, inv2)
		assert.ErrorIs(t, err, service.ErrInvitationNotFound)
		assert.Equal(t, 1, count(inv2), "T2's invitation must be intact")
	})

	t.Run("non-owner of T1 is refused", func(t *testing.T) {
		inv := newInvitation(t1.ID, owner1.ID)
		err := svc.DeleteInvitation(ctx, t1.ID, owner2.ID, inv)
		assert.ErrorIs(t, err, service.ErrTriggerForbidden)
		assert.Equal(t, 1, count(inv))
	})

	t.Run("nonexistent invitation is not found", func(t *testing.T) {
		err := svc.DeleteInvitation(ctx, t1.ID, owner1.ID, uuid.New())
		assert.ErrorIs(t, err, service.ErrInvitationNotFound)
	})
}
