package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

type invitationFixture struct {
	svc         *PermissionService
	access      *mock.MockTriggerAccessRepository
	invitations *mock.MockTriggerInvitationRepository
	invitation  *domain.TriggerInvitation
}

func newInvitationFixture(t *testing.T) *invitationFixture {
	t.Helper()
	ctx := context.Background()
	triggers := mock.NewMockTriggerRepository()
	access := mock.NewMockTriggerAccessRepository()
	invitations := mock.NewMockTriggerInvitationRepository()

	owner := uuid.New()
	tr := factory.ValidTrigger(owner)
	require.NoError(t, triggers.Create(ctx, tr))
	inv := factory.NewTriggerInvitationBuilder().WithTriggerID(tr.ID).WithCreatedBy(owner).WithReadPermission().Build()
	require.NoError(t, invitations.Create(ctx, inv))

	return &invitationFixture{
		svc:         NewPermissionService(triggers, access, invitations),
		access:      access,
		invitations: invitations,
		invitation:  inv,
	}
}

func TestPermissionService_AcceptInvitation_MarkUsedFailureFailsAcceptance(t *testing.T) {
	f := newInvitationFixture(t)
	f.invitations.MarkUsedErr = errors.New("db down")
	acceptor := uuid.New()

	got, err := f.svc.AcceptInvitation(context.Background(), f.invitation.Token, acceptor)
	require.Error(t, err)
	assert.Nil(t, got)

	grant, _ := f.access.GetAccess(context.Background(), f.invitation.TriggerID, domain.SubjectTypeAccount, acceptor)
	assert.Nil(t, grant, "no access may be granted when the invitation could not be claimed")
}

func TestPermissionService_AcceptInvitation_SecondAcceptFails(t *testing.T) {
	f := newInvitationFixture(t)
	ctx := context.Background()

	_, err := f.svc.AcceptInvitation(ctx, f.invitation.Token, uuid.New())
	require.NoError(t, err)

	second := uuid.New()
	_, err = f.svc.AcceptInvitation(ctx, f.invitation.Token, second)
	assert.ErrorIs(t, err, ErrInvitationAlreadyUsed)
}

// Both callers pass the stale IsUsed pre-check; the claim in MarkUsed decides.
func TestPermissionService_AcceptInvitation_ConcurrentAcceptsOneWinner(t *testing.T) {
	f := newInvitationFixture(t)
	const n = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := f.svc.AcceptInvitation(context.Background(), f.invitation.Token, uuid.New()); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	assert.Equal(t, 1, wins)
}

func TestPermissionService_DeleteInvitation_ScopedByTrigger(t *testing.T) {
	ctx := context.Background()
	triggers := mock.NewMockTriggerRepository()
	invitations := mock.NewMockTriggerInvitationRepository()
	svc := NewPermissionService(triggers, mock.NewMockTriggerAccessRepository(), invitations)

	owner1, owner2 := uuid.New(), uuid.New()
	t1, t2 := factory.ValidTrigger(owner1), factory.ValidTrigger(owner2)
	require.NoError(t, triggers.Create(ctx, t1))
	require.NoError(t, triggers.Create(ctx, t2))
	build := func(triggerID, by uuid.UUID) *domain.TriggerInvitation {
		inv := factory.NewTriggerInvitationBuilder().WithTriggerID(triggerID).WithCreatedBy(by).WithReadPermission().Build()
		require.NoError(t, invitations.Create(ctx, inv))
		return inv
	}
	inv1, inv2 := build(t1.ID, owner1), build(t2.ID, owner2)

	t.Run("owner of T1 cannot delete an invitation of T2", func(t *testing.T) {
		err := svc.DeleteInvitation(ctx, t1.ID, owner1, inv2.ID)
		assert.ErrorIs(t, err, ErrInvitationNotFound)
		got, _ := invitations.GetByToken(ctx, inv2.Token)
		assert.NotNil(t, got, "T2's invitation must be intact")
	})

	t.Run("non-owner is refused", func(t *testing.T) {
		err := svc.DeleteInvitation(ctx, t1.ID, owner2, inv1.ID)
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("nonexistent invitation is not found", func(t *testing.T) {
		err := svc.DeleteInvitation(ctx, t1.ID, owner1, uuid.New())
		assert.ErrorIs(t, err, ErrInvitationNotFound)
	})

	t.Run("owner deletes an invitation of their trigger", func(t *testing.T) {
		require.NoError(t, svc.DeleteInvitation(ctx, t1.ID, owner1, inv1.ID))
		got, _ := invitations.GetByToken(ctx, inv1.Token)
		assert.Nil(t, got)
	})
}
