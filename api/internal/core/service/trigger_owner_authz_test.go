package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

type triggerAuthzFixture struct {
	triggers *mock.MockTriggerRepository
	access   *mock.MockTriggerAccessRepository
	members  *mock.MockTenantMemberRepository
	svc      *TriggerService
}

func newTriggerAuthzFixture() *triggerAuthzFixture {
	f := &triggerAuthzFixture{
		triggers: mock.NewMockTriggerRepository(),
		access:   mock.NewMockTriggerAccessRepository(),
		members:  mock.NewMockTenantMemberRepository(),
	}
	authz := NewAuthorizationService(f.triggers, f.access).WithTenantMemberRepo(f.members)
	f.svc = NewTriggerService(f.triggers, mock.NewMockAccountRepository()).WithAuthorizationService(authz)
	return f
}

func (f *triggerAuthzFixture) rename(ctx context.Context, caller, triggerID uuid.UUID, name string) (*domain.Trigger, error) {
	return f.svc.Update(ctx, caller, triggerID, &name, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}

// The name uniqueness check must run against the trigger's owner
// (uq_triggers_owner_name), not against the caller's personal triggers.
func TestTriggerService_Update_NameUniquenessUsesOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("org member renaming to a name taken in the org conflicts", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		tenantID, member := uuid.New(), uuid.New()
		require.NoError(t, f.members.Create(ctx, factory.ValidTenantMember(tenantID, member, domain.TenantRoleAdmin)))
		taken := factory.NewTriggerBuilder().AsTenantOwned(tenantID, member).WithName("taken").Build()
		target := factory.NewTriggerBuilder().AsTenantOwned(tenantID, member).WithName("target").Build()
		require.NoError(t, f.triggers.Create(ctx, taken))
		require.NoError(t, f.triggers.Create(ctx, target))

		got, err := f.rename(ctx, member, target.ID, "taken")
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
	})

	t.Run("org member renaming to a name only used in their personal triggers succeeds", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		tenantID, member := uuid.New(), uuid.New()
		require.NoError(t, f.members.Create(ctx, factory.ValidTenantMember(tenantID, member, domain.TenantRoleAdmin)))
		personal := factory.ValidTrigger(member)
		personal.Name = "mine"
		target := factory.NewTriggerBuilder().AsTenantOwned(tenantID, member).WithName("target").Build()
		require.NoError(t, f.triggers.Create(ctx, personal))
		require.NoError(t, f.triggers.Create(ctx, target))

		got, err := f.rename(ctx, member, target.ID, "mine")
		require.NoError(t, err)
		assert.Equal(t, "mine", got.Name)
	})

	t.Run("manage grantee renaming checks the owner's names", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		owner, grantee := uuid.New(), uuid.New()
		taken := factory.ValidTrigger(owner)
		taken.Name = "taken"
		target := factory.ValidTrigger(owner)
		target.Name = "target"
		own := factory.ValidTrigger(grantee)
		own.Name = "grantee-own"
		require.NoError(t, f.triggers.Create(ctx, taken))
		require.NoError(t, f.triggers.Create(ctx, target))
		require.NoError(t, f.triggers.Create(ctx, own))
		require.NoError(t, f.access.Grant(ctx, factory.ValidTriggerAccess(target.ID, grantee, owner, []string{domain.PermissionManage})))

		_, err := f.rename(ctx, grantee, target.ID, "taken")
		assert.ErrorIs(t, err, ErrTriggerNameExists, "name taken in the owner's namespace")

		got, err := f.rename(ctx, grantee, target.ID, "grantee-own")
		require.NoError(t, err, "name only used by the grantee's own triggers is free for the owner")
		assert.Equal(t, "grantee-own", got.Name)
	})
}

// An API key scoped to one trigger must be refused on any other trigger by the
// service itself, even when it owns that trigger (the middleware is not in play).
func TestTriggerService_Update_APIKeyScopeEnforcedInService(t *testing.T) {
	f := newTriggerAuthzFixture()
	owner := uuid.New()
	own := factory.ValidTrigger(owner)
	own.Name = "scoped"
	other := factory.ValidTrigger(owner)
	other.Name = "other"
	require.NoError(t, f.triggers.Create(context.Background(), own))
	require.NoError(t, f.triggers.Create(context.Background(), other))

	auth := &domain.AuthContext{
		AccountID: owner,
		AuthType:  domain.AuthTypeAPIKey,
		Scopes:    []string{"trigger:read:" + own.ID.String()},
	}
	ctx := WithAuthSubject(context.Background(), auth)

	t.Run("read-only scope cannot PATCH its own trigger", func(t *testing.T) {
		_, err := f.rename(ctx, owner, own.ID, "renamed")
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("scope on another trigger does not reach this one", func(t *testing.T) {
		_, err := f.rename(ctx, owner, other.ID, "renamed")
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("read of the scoped trigger still works", func(t *testing.T) {
		got, err := f.svc.GetByIDForAccount(ctx, own.ID, owner)
		require.NoError(t, err)
		assert.Equal(t, own.ID, got.ID)
	})

	t.Run("manage scope on the trigger allows the update", func(t *testing.T) {
		manage := &domain.AuthContext{
			AccountID: owner,
			AuthType:  domain.AuthTypeAPIKey,
			Scopes:    []string{"trigger:manage:" + own.ID.String()},
		}
		got, err := f.rename(WithAuthSubject(context.Background(), manage), owner, own.ID, "renamed")
		require.NoError(t, err)
		assert.Equal(t, "renamed", got.Name)
	})

	t.Run("JWT context is unaffected", func(t *testing.T) {
		jwt := &domain.AuthContext{AccountID: owner, AuthType: domain.AuthTypeJWT}
		_, err := f.rename(WithAuthSubject(context.Background(), jwt), owner, other.ID, "renamed-jwt")
		require.NoError(t, err)
	})
}

// Managing an org-owned trigger with an API key needs tenant:write:<tenant_id>
// on top of trigger:manage:<id>, enforced by the service itself.
func TestTriggerService_APIKeyOrgTriggerNeedsTenantWrite(t *testing.T) {
	f := newTriggerAuthzFixture()
	tenantID, member := uuid.New(), uuid.New()
	require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, member, domain.TenantRoleAdmin)))
	orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(tenantID, member).WithName("org").Build()
	require.NoError(t, f.triggers.Create(context.Background(), orgTrigger))

	keyCtx := func(scopes ...string) context.Context {
		return WithAuthSubject(context.Background(), &domain.AuthContext{
			AccountID: member,
			AuthType:  domain.AuthTypeAPIKey,
			Scopes:    scopes,
		})
	}
	manage := "trigger:manage:" + orgTrigger.ID.String()
	tenantWrite := "tenant:write:" + tenantID.String()

	t.Run("manage scope alone cannot PATCH", func(t *testing.T) {
		_, err := f.rename(keyCtx(manage), member, orgTrigger.ID, "renamed")
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("manage scope alone cannot DELETE", func(t *testing.T) {
		err := f.svc.Delete(keyCtx(manage), member, orgTrigger.ID)
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("tenant write for another tenant is not enough", func(t *testing.T) {
		_, err := f.rename(keyCtx(manage, "tenant:write:"+uuid.New().String()), member, orgTrigger.ID, "renamed")
		assert.ErrorIs(t, err, ErrTriggerForbidden)
	})

	t.Run("both scopes allow PATCH", func(t *testing.T) {
		got, err := f.rename(keyCtx(manage, tenantWrite), member, orgTrigger.ID, "renamed")
		require.NoError(t, err)
		assert.Equal(t, "renamed", got.Name)
	})

	t.Run("both scopes allow DELETE", func(t *testing.T) {
		require.NoError(t, f.svc.Delete(keyCtx(manage, tenantWrite), member, orgTrigger.ID))
	})

	t.Run("JWT is unaffected", func(t *testing.T) {
		other := factory.NewTriggerBuilder().AsTenantOwned(tenantID, member).WithName("org2").Build()
		require.NoError(t, f.triggers.Create(context.Background(), other))
		jwt := WithAuthSubject(context.Background(), &domain.AuthContext{AccountID: member, AuthType: domain.AuthTypeJWT})
		_, err := f.rename(jwt, member, other.ID, "renamed-jwt")
		require.NoError(t, err)
	})
}

// The slug index is global but the pre-check is owner-scoped: a slug held by
// another owner only shows up as the repository's unique violation, which must
// become ErrSlugExists. Other repository errors stay untouched.
func TestTriggerService_SlugTakenByAnotherOwner(t *testing.T) {
	ctx := context.Background()
	slug := "taken-slug"
	slugPtr := &slug

	t.Run("create maps the repository slug violation", func(t *testing.T) {
		triggers, svc, accountID := newCreateFixture(t)
		triggers.CreateErr = port.ErrTriggerSlugTaken
		got, err := svc.Create(ctx, accountID, nil, "t", slugPtr, nil, nil, nil, nil, false, nil, nil, nil, nil)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrSlugExists)
	})

	t.Run("create keeps other repository errors", func(t *testing.T) {
		triggers, svc, accountID := newCreateFixture(t)
		boom := errors.New("boom")
		triggers.CreateErr = boom
		_, err := svc.Create(ctx, accountID, nil, "t", slugPtr, nil, nil, nil, nil, false, nil, nil, nil, nil)
		assert.ErrorIs(t, err, boom)
		assert.NotErrorIs(t, err, ErrSlugExists)
	})

	t.Run("update maps the repository slug violation", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		owner := uuid.New()
		tr := factory.ValidTrigger(owner)
		require.NoError(t, f.triggers.Create(ctx, tr))
		f.triggers.UpdateErr = port.ErrTriggerSlugTaken
		got, err := f.svc.Update(ctx, owner, tr.ID, nil, &slugPtr, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrSlugExists)
	})

	t.Run("same owner conflict still caught by the pre-check", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		owner := uuid.New()
		held := factory.ValidTrigger(owner)
		held.Slug = slugPtr
		tr := factory.ValidTrigger(owner)
		require.NoError(t, f.triggers.Create(ctx, held))
		require.NoError(t, f.triggers.Create(ctx, tr))
		_, err := f.svc.Update(ctx, owner, tr.ID, nil, &slugPtr, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.ErrorIs(t, err, ErrSlugExists)
	})
}

func newCreateFixture(t *testing.T) (*mock.MockTriggerRepository, *TriggerService, uuid.UUID) {
	t.Helper()
	triggers := mock.NewMockTriggerRepository()
	accounts := mock.NewMockAccountRepository()
	account := factory.ValidAccount()
	require.NoError(t, accounts.Create(context.Background(), account))
	return triggers, NewTriggerService(triggers, accounts), account.ID
}

// The name index is per owner and a concurrent create or rename can lose the race
// against the pre-check: the repository violation must become ErrTriggerNameExists
// (the pre-check's error), not a wrapped 500.
func TestTriggerService_NameTakenRaceMapping(t *testing.T) {
	ctx := context.Background()

	t.Run("create maps the repository name violation", func(t *testing.T) {
		triggers, svc, accountID := newCreateFixture(t)
		triggers.CreateErr = port.ErrTriggerNameTaken
		got, err := svc.Create(ctx, accountID, nil, "t", nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
		assert.NotErrorIs(t, err, ErrSlugExists)
	})

	t.Run("update maps the repository name violation", func(t *testing.T) {
		f := newTriggerAuthzFixture()
		owner := uuid.New()
		tr := factory.ValidTrigger(owner)
		require.NoError(t, f.triggers.Create(ctx, tr))
		f.triggers.UpdateErr = port.ErrTriggerNameTaken
		got, err := f.svc.Update(ctx, owner, tr.ID, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, ErrTriggerNameExists)
	})
}
