package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func TestPermissionService_RevokeAccess_ReevaluatesStreams(t *testing.T) {
	ctx := context.Background()
	owner, grantee := uuid.New(), uuid.New()

	setup := func(t *testing.T) (*PermissionService, *mock.MockStreamRegistry, *mock.MockTriggerAccessRepository, *domain.Trigger, *domain.TriggerAccess) {
		t.Helper()
		triggers := mock.NewMockTriggerRepository()
		access := mock.NewMockTriggerAccessRepository()
		streams := mock.NewMockStreamRegistry()
		tr := factory.ValidTrigger(owner)
		require.NoError(t, triggers.Create(ctx, tr))
		grant := domain.NewTriggerAccess(tr.ID, domain.SubjectTypeAccount, grantee, []string{domain.PermissionStats}, owner)
		require.NoError(t, access.Grant(ctx, grant))
		svc := NewPermissionService(triggers, access, mock.NewMockTriggerInvitationRepository()).WithStreamRegistry(streams)
		return svc, streams, access, tr, grant
	}

	t.Run("a revoked grant notifies the streams with the trigger owner", func(t *testing.T) {
		svc, streams, _, tr, grant := setup(t)

		require.NoError(t, svc.RevokeAccess(ctx, tr.ID, owner, grant.ID))

		revocations := streams.Revocations()
		require.Len(t, revocations, 1)
		assert.Equal(t, tr.ID, revocations[0].TriggerID)
		assert.Equal(t, tr.OwnerType, revocations[0].OwnerType)
		assert.Equal(t, tr.OwnerID, revocations[0].OwnerID)
	})

	t.Run("a failed revocation does not notify", func(t *testing.T) {
		svc, streams, access, tr, grant := setup(t)
		access.RevokeByIDErr = errors.New("db down")

		require.Error(t, svc.RevokeAccess(ctx, tr.ID, owner, grant.ID))
		assert.Empty(t, streams.Revocations())
	})

	t.Run("a refused revocation does not notify", func(t *testing.T) {
		svc, streams, _, tr, grant := setup(t)

		require.ErrorIs(t, svc.RevokeAccess(ctx, tr.ID, grantee, grant.ID), ErrTriggerForbidden)
		assert.Empty(t, streams.Revocations())
	})
}
