package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

// tenantFixture seeds a tenant with an owner and a requestor holding the given
// role, then wires the service with in-memory repositories.
type tenantFixture struct {
	svc            *TenantService
	tenant         *domain.Tenant
	owner          *domain.Account
	requestor      *domain.Account
	memberRepo     *mock.MockTenantMemberRepository
	invitationRepo *mock.MockTenantInvitationRepository
}

func newTenantFixture(t *testing.T, requestorRole domain.TenantRole) *tenantFixture {
	t.Helper()
	ctx := context.Background()

	accountRepo := mock.NewMockAccountRepository()
	tenantRepo := mock.NewMockTenantRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	invitationRepo := mock.NewMockTenantInvitationRepository()

	owner := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(ctx, owner))

	tenant := factory.ValidTenant(owner.ID)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))

	requestor := factory.ValidAccount()
	require.NoError(t, accountRepo.Create(ctx, requestor))
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, requestor.ID, requestorRole)))

	svc := NewTenantService(tenantRepo, memberRepo, invitationRepo, accountRepo)
	return &tenantFixture{
		svc:            svc,
		tenant:         tenant,
		owner:          owner,
		requestor:      requestor,
		memberRepo:     memberRepo,
		invitationRepo: invitationRepo,
	}
}

// TestTenantServiceCreateInvitationRoleHierarchy ensures an invitation cannot
// grant a role the requestor cannot manage (an admin cannot invite an admin).
func TestTenantServiceCreateInvitationRoleHierarchy(t *testing.T) {
	cases := []struct {
		name          string
		requestorRole domain.TenantRole
		invitedRole   domain.TenantRole
		wantErr       error
	}{
		{"admin cannot invite admin", domain.TenantRoleAdmin, domain.TenantRoleAdmin, ErrTenantForbidden},
		{"admin can invite member", domain.TenantRoleAdmin, domain.TenantRoleMember, nil},
		{"admin can invite viewer", domain.TenantRoleAdmin, domain.TenantRoleViewer, nil},
		{"owner can invite admin", domain.TenantRoleOwner, domain.TenantRoleAdmin, nil},
		{"owner can invite member", domain.TenantRoleOwner, domain.TenantRoleMember, nil},
		{"member cannot invite member", domain.TenantRoleMember, domain.TenantRoleMember, ErrTenantForbidden},
		{"viewer cannot invite viewer", domain.TenantRoleViewer, domain.TenantRoleViewer, ErrTenantForbidden},
		{"owner cannot invite owner", domain.TenantRoleOwner, domain.TenantRoleOwner, ErrCannotChangeOwnerRole},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newTenantFixture(t, tc.requestorRole)

			invitation, err := f.svc.CreateInvitation(ctx, f.requestor.ID, f.tenant.ID, tc.invitedRole, 0)

			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, invitation)

				stored, repoErr := f.invitationRepo.GetByTenantID(ctx, f.tenant.ID)
				require.NoError(t, repoErr)
				assert.Empty(t, stored, "no invitation must be persisted on rejection")
				return
			}

			require.NoError(t, err)
			require.NotNil(t, invitation)
			assert.Equal(t, tc.invitedRole, invitation.Role)
			assert.Equal(t, f.tenant.ID, invitation.TenantID)
		})
	}
}

// TestTenantServiceUpdateMemberRoleHierarchy ensures a requestor can only
// change the role of members it can manage (an admin cannot demote a peer admin).
func TestTenantServiceUpdateMemberRoleHierarchy(t *testing.T) {
	t.Run("admin cannot demote peer admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		peer := factory.AdminMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, peer))

		_, err := f.svc.UpdateMemberRole(ctx, f.requestor.ID, f.tenant.ID, peer.ID, domain.TenantRoleMember)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		stored, repoErr := f.memberRepo.GetByID(ctx, peer.ID)
		require.NoError(t, repoErr)
		require.NotNil(t, stored)
		assert.Equal(t, domain.TenantRoleAdmin, stored.Role, "peer admin role must be unchanged")
	})

	t.Run("admin can demote member", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		target := factory.ValidTenantMember(f.tenant.ID, uuid.New(), domain.TenantRoleMember)
		require.NoError(t, f.memberRepo.Create(ctx, target))

		updated, err := f.svc.UpdateMemberRole(ctx, f.requestor.ID, f.tenant.ID, target.ID, domain.TenantRoleViewer)
		require.NoError(t, err)
		assert.Equal(t, domain.TenantRoleViewer, updated.Role)

		stored, repoErr := f.memberRepo.GetByID(ctx, target.ID)
		require.NoError(t, repoErr)
		require.NotNil(t, stored)
		assert.Equal(t, domain.TenantRoleViewer, stored.Role, "role must be persisted")
	})

	t.Run("owner can demote admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleOwner)

		target := factory.AdminMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, target))

		updated, err := f.svc.UpdateMemberRole(ctx, f.requestor.ID, f.tenant.ID, target.ID, domain.TenantRoleMember)
		require.NoError(t, err)
		assert.Equal(t, domain.TenantRoleMember, updated.Role)

		stored, repoErr := f.memberRepo.GetByID(ctx, target.ID)
		require.NoError(t, repoErr)
		require.NotNil(t, stored)
		assert.Equal(t, domain.TenantRoleMember, stored.Role, "role must be persisted")
	})

	t.Run("admin cannot promote member to owner", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		target := factory.ValidTenantMember(f.tenant.ID, uuid.New(), domain.TenantRoleMember)
		require.NoError(t, f.memberRepo.Create(ctx, target))

		_, err := f.svc.UpdateMemberRole(ctx, f.requestor.ID, f.tenant.ID, target.ID, domain.TenantRoleOwner)
		assert.ErrorIs(t, err, ErrCannotChangeOwnerRole)
	})

	t.Run("admin cannot change owner role", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		target := factory.OwnerMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, target))

		_, err := f.svc.UpdateMemberRole(ctx, f.requestor.ID, f.tenant.ID, target.ID, domain.TenantRoleMember)
		assert.ErrorIs(t, err, ErrCannotChangeOwnerRole)
	})
}

// TestTenantServiceRemoveMemberHierarchy ensures a requestor can only remove
// members it can manage (an admin cannot remove a peer admin).
func TestTenantServiceRemoveMemberHierarchy(t *testing.T) {
	t.Run("admin cannot remove peer admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		peer := factory.AdminMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, peer))

		err := f.svc.RemoveMember(ctx, f.requestor.ID, f.tenant.ID, peer.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		stored, repoErr := f.memberRepo.GetByID(ctx, peer.ID)
		require.NoError(t, repoErr)
		assert.NotNil(t, stored, "peer admin must still be a member")
	})

	t.Run("admin can remove member", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		target := factory.ValidTenantMember(f.tenant.ID, uuid.New(), domain.TenantRoleMember)
		require.NoError(t, f.memberRepo.Create(ctx, target))

		require.NoError(t, f.svc.RemoveMember(ctx, f.requestor.ID, f.tenant.ID, target.ID))

		stored, repoErr := f.memberRepo.GetByID(ctx, target.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored)
	})

	t.Run("owner can remove admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleOwner)

		target := factory.AdminMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, target))

		require.NoError(t, f.svc.RemoveMember(ctx, f.requestor.ID, f.tenant.ID, target.ID))

		stored, repoErr := f.memberRepo.GetByID(ctx, target.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored)
	})

	t.Run("admin cannot remove owner", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		target := factory.OwnerMember(f.tenant.ID, uuid.New())
		require.NoError(t, f.memberRepo.Create(ctx, target))

		err := f.svc.RemoveMember(ctx, f.requestor.ID, f.tenant.ID, target.ID)
		assert.ErrorIs(t, err, ErrCannotRemoveOwner)
	})
}

// TestTenantServiceRemoveMemberClosesTenantStreams covers BEC-157: a removed
// member's tenant-scoped SSE streams must be closed so they stop receiving the
// tenant's events without a reconnect.
func TestTenantServiceRemoveMemberClosesTenantStreams(t *testing.T) {
	ctx := context.Background()
	f := newTenantFixture(t, domain.TenantRoleAdmin)

	target := factory.ValidTenantMember(f.tenant.ID, uuid.New(), domain.TenantRoleMember)
	require.NoError(t, f.memberRepo.Create(ctx, target))

	streams := mock.NewMockStreamRegistry()
	f.svc.WithStreamRegistry(streams)

	require.NoError(t, f.svc.RemoveMember(ctx, f.requestor.ID, f.tenant.ID, target.ID))

	assert.Equal(t, []mock.TenantStreamClose{
		{AccountID: target.AccountID, TenantID: f.tenant.ID},
	}, streams.ClosedTenants())
}

// TestTenantServiceLeaveTenantClosesTenantStreams covers the same guarantee on
// the self-serve leave path.
func TestTenantServiceLeaveTenantClosesTenantStreams(t *testing.T) {
	ctx := context.Background()
	f := newTenantFixture(t, domain.TenantRoleMember)

	streams := mock.NewMockStreamRegistry()
	f.svc.WithStreamRegistry(streams)

	require.NoError(t, f.svc.LeaveTenant(ctx, f.requestor.ID, f.tenant.ID))

	assert.Equal(t, []mock.TenantStreamClose{
		{AccountID: f.requestor.ID, TenantID: f.tenant.ID},
	}, streams.ClosedTenants())
}

// TestTenantServiceRevokeInvitationTenantScope ensures an invitation can only
// be revoked through its own tenant (no cross-tenant IDOR).
func TestTenantServiceRevokeInvitationTenantScope(t *testing.T) {
	t.Run("admin revokes own tenant invitation", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.ValidTenantInvitation(f.tenant.ID, f.requestor.ID)
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		require.NoError(t, f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, invitation.ID))

		stored, repoErr := f.invitationRepo.GetByID(ctx, invitation.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored)
	})

	t.Run("admin cannot revoke foreign tenant invitation", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		foreign := factory.ValidTenantInvitation(uuid.New(), uuid.New())
		require.NoError(t, f.invitationRepo.Create(ctx, foreign))

		err := f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, foreign.ID)
		assert.ErrorIs(t, err, ErrInvitationNotFound)

		stored, repoErr := f.invitationRepo.GetByID(ctx, foreign.ID)
		require.NoError(t, repoErr)
		assert.NotNil(t, stored, "foreign invitation must not be deleted")
	})

	t.Run("unknown invitation id is not found", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		err := f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, uuid.New())
		assert.ErrorIs(t, err, ErrInvitationNotFound)
	})

	t.Run("member cannot revoke invitation", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleMember)

		invitation := factory.ValidTenantInvitation(f.tenant.ID, f.requestor.ID)
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		err := f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, invitation.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		stored, repoErr := f.invitationRepo.GetByID(ctx, invitation.ID)
		require.NoError(t, repoErr)
		assert.NotNil(t, stored)
	})

	t.Run("admin cannot revoke owner admin invitation", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.NewTenantInvitationBuilder().
			WithTenantID(f.tenant.ID).
			WithCreatedBy(f.owner.ID).
			WithRole(domain.TenantRoleAdmin).
			Build()
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		err := f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, invitation.ID)
		assert.ErrorIs(t, err, ErrTenantForbidden)

		stored, repoErr := f.invitationRepo.GetByID(ctx, invitation.ID)
		require.NoError(t, repoErr)
		assert.NotNil(t, stored, "admin invitation must not be revoked by an admin")
	})

	t.Run("owner can revoke admin invitation", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleOwner)

		invitation := factory.NewTenantInvitationBuilder().
			WithTenantID(f.tenant.ID).
			WithCreatedBy(f.requestor.ID).
			WithRole(domain.TenantRoleAdmin).
			Build()
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		require.NoError(t, f.svc.RevokeInvitation(ctx, f.requestor.ID, f.tenant.ID, invitation.ID))

		stored, repoErr := f.invitationRepo.GetByID(ctx, invitation.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored)
	})
}

// TestTenantServiceAcceptInvitationRoleRecheck ensures an invitation is only
// accepted if its creator can still grant the role it carries. This closes the
// window left by invitations minted before the hierarchy fix.
func TestTenantServiceAcceptInvitationRoleRecheck(t *testing.T) {
	t.Run("accepts admin invitation created by owner", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.NewTenantInvitationBuilder().
			WithTenantID(f.tenant.ID).
			WithCreatedBy(f.owner.ID).
			WithRole(domain.TenantRoleAdmin).
			Build()
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		invitee := factory.ValidAccount()
		member, err := f.svc.AcceptInvitation(ctx, invitee.ID, invitation.Token)
		require.NoError(t, err)
		assert.Equal(t, domain.TenantRoleAdmin, member.Role)
	})

	t.Run("rejects admin invitation created by admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.NewTenantInvitationBuilder().
			WithTenantID(f.tenant.ID).
			WithCreatedBy(f.requestor.ID).
			WithRole(domain.TenantRoleAdmin).
			Build()
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		invitee := factory.ValidAccount()
		_, err := f.svc.AcceptInvitation(ctx, invitee.ID, invitation.Token)
		assert.ErrorIs(t, err, ErrInvitationNotFound)

		stored, repoErr := f.memberRepo.GetMembership(ctx, f.tenant.ID, invitee.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored, "no membership must be created")
	})

	t.Run("rejects invitation from inviter no longer a member", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.ValidTenantInvitation(f.tenant.ID, uuid.New())
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		invitee := factory.ValidAccount()
		_, err := f.svc.AcceptInvitation(ctx, invitee.ID, invitation.Token)
		assert.ErrorIs(t, err, ErrInvitationNotFound)

		stored, repoErr := f.memberRepo.GetMembership(ctx, f.tenant.ID, invitee.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored, "no membership must be created")
	})

	t.Run("accepts member invitation created by admin", func(t *testing.T) {
		ctx := context.Background()
		f := newTenantFixture(t, domain.TenantRoleAdmin)

		invitation := factory.NewTenantInvitationBuilder().
			WithTenantID(f.tenant.ID).
			WithCreatedBy(f.requestor.ID).
			WithRole(domain.TenantRoleMember).
			Build()
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		invitee := factory.ValidAccount()
		member, err := f.svc.AcceptInvitation(ctx, invitee.ID, invitation.Token)
		require.NoError(t, err)
		assert.Equal(t, domain.TenantRoleMember, member.Role)
	})
}

// MarkUsed failing must fail the acceptance: no membership, and a used invitation
// cannot be accepted a second time.
func TestTenantServiceAcceptInvitationClaim(t *testing.T) {
	ctx := context.Background()

	t.Run("claim failure creates no membership", func(t *testing.T) {
		f := newTenantFixture(t, domain.TenantRoleAdmin)
		invitation := factory.ValidTenantInvitation(f.tenant.ID, f.owner.ID)
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))
		f.invitationRepo.MarkUsedErr = errors.New("db down")

		invitee := factory.ValidAccount()
		_, err := f.svc.AcceptInvitation(ctx, invitee.ID, invitation.Token)
		require.Error(t, err)

		stored, repoErr := f.memberRepo.GetMembership(ctx, f.tenant.ID, invitee.ID)
		require.NoError(t, repoErr)
		assert.Nil(t, stored)
	})

	t.Run("lost claim race is reported as already used", func(t *testing.T) {
		f := newTenantFixture(t, domain.TenantRoleAdmin)
		invitation := factory.ValidTenantInvitation(f.tenant.ID, f.owner.ID)
		require.NoError(t, f.invitationRepo.Create(ctx, invitation))

		_, err := f.svc.AcceptInvitation(ctx, factory.ValidAccount().ID, invitation.Token)
		require.NoError(t, err)

		// Simulate a concurrent accept that passed the IsUsed pre-check before the first claim.
		loser := factory.ValidAccount()
		err = f.invitationRepo.MarkUsed(ctx, invitation.ID, loser.ID)
		assert.ErrorIs(t, err, port.ErrInvitationUnavailable)
	})
}
