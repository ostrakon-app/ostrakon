//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// TestTenantInvitationRepository_DeleteScopedByTenant covers the revoke
// boundary: Delete is scoped by tenant_id, so an admin of one tenant cannot
// revoke another tenant's invitation by guessing its ID.
func TestTenantInvitationRepository_DeleteScopedByTenant(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	invitationRepo := postgres.NewTenantInvitationRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "inv-scoping-owner")

	tenantA := domain.NewTenant(owner.ID, "Tenant A", "inv-a-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantA))
	tenantB := domain.NewTenant(owner.ID, "Tenant B", "inv-b-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenantB))

	invitation, err := domain.NewTenantInvitation(tenantA.ID, domain.TenantRoleMember, owner.ID, time.Hour)
	require.NoError(t, err)
	require.NoError(t, invitationRepo.Create(ctx, invitation))

	t.Run("delete with the wrong tenant leaves the invitation intact", func(t *testing.T) {
		require.NoError(t, invitationRepo.Delete(ctx, tenantB.ID, invitation.ID))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_invitations WHERE id = $1`, invitation.ID))
	})

	t.Run("delete with the owning tenant removes the invitation", func(t *testing.T) {
		require.NoError(t, invitationRepo.Delete(ctx, tenantA.ID, invitation.ID))
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM tenant_invitations WHERE id = $1`, invitation.ID))
	})
}
