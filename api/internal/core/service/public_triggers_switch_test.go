package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func TestTriggerService_PublicTriggersDisabled(t *testing.T) {
	public := "public"
	private := "private"
	setup := func(t *testing.T) (*TriggerService, *mock.MockTriggerRepository, *domain.Account) {
		t.Helper()
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo).WithPublicTriggersDisabled()
		return svc, triggerRepo, seedAccount(accountRepo, domain.PlanFree)
	}

	t.Run("create public is refused and nothing is stored", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		_, err := svc.Create(context.Background(), account.ID, nil, "pub",
			nil, nil, nil, nil, &public, false, nil, nil, nil, nil)
		require.ErrorIs(t, err, ErrPublicTriggersDisabled)

		stored, err := triggerRepo.GetByAccountID(context.Background(), account.ID)
		require.NoError(t, err)
		assert.Empty(t, stored)
	})

	t.Run("create private, explicit or by default, still works", func(t *testing.T) {
		svc, _, account := setup(t)
		_, err := svc.Create(context.Background(), account.ID, nil, "explicit",
			nil, nil, nil, nil, &private, false, nil, nil, nil, nil)
		require.NoError(t, err)
		_, err = svc.Create(context.Background(), account.ID, nil, "default",
			nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
		require.NoError(t, err)
	})

	t.Run("an invalid visibility is still invalid, not disabled", func(t *testing.T) {
		svc, _, account := setup(t)
		bad := "secret"
		_, err := svc.Create(context.Background(), account.ID, nil, "bad",
			nil, nil, nil, nil, &bad, false, nil, nil, nil, nil)
		require.ErrorIs(t, err, ErrInvalidVisibility)
	})

	t.Run("update private to public is refused", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		_, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, &public, nil, nil, nil, nil, nil)
		require.ErrorIs(t, err, ErrPublicTriggersDisabled)

		stored, err := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, stored.Visibility)
	})

	t.Run("a trigger already public stays editable and can go private", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.PublicTrigger(account.ID)
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		name := "renamed"
		_, err := svc.Update(context.Background(), account.ID, trigger.ID,
			&name, nil, nil, nil, nil, &public, nil, nil, nil, nil, nil)
		require.NoError(t, err)

		updated, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, &private, nil, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPrivate, updated.Visibility)
	})

	t.Run("create with allow_public_events is refused whatever the visibility", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		for _, vis := range []*string{nil, &private, &public} {
			_, err := svc.Create(context.Background(), account.ID, nil, "ape",
				nil, nil, nil, nil, vis, true, nil, nil, nil, nil)
			require.ErrorIs(t, err, ErrPublicTriggersDisabled)
		}
		stored, err := triggerRepo.GetByAccountID(context.Background(), account.ID)
		require.NoError(t, err)
		assert.Empty(t, stored)
	})

	t.Run("update allow_public_events true is refused even on an already public trigger", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.PublicTrigger(account.ID)
		trigger.AllowPublicEvents = false
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		yes := true
		_, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, nil, &yes, nil, nil, nil, nil)
		require.ErrorIs(t, err, ErrPublicTriggersDisabled)

		stored, err := triggerRepo.GetByID(context.Background(), trigger.ID)
		require.NoError(t, err)
		assert.False(t, stored.AllowPublicEvents)
	})

	t.Run("update keeps allow_public_events true already stored, a rename passes", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.PublicTrigger(account.ID)
		trigger.AllowPublicEvents = true
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		name := "renamed"
		yes := true
		updated, err := svc.Update(context.Background(), account.ID, trigger.ID,
			&name, nil, nil, nil, nil, nil, &yes, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "renamed", updated.Name)
		assert.True(t, updated.AllowPublicEvents)
	})

	t.Run("going private with allow_public_events true resent is a 400, never a private trigger with public events", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.PublicTrigger(account.ID)
		trigger.AllowPublicEvents = true
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		yes := true
		_, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, &private, &yes, nil, nil, nil, nil)
		require.ErrorIs(t, err, ErrPublicEventsRequiresPublic)
	})

	t.Run("update allow_public_events false always passes", func(t *testing.T) {
		svc, triggerRepo, account := setup(t)
		trigger := factory.PublicTrigger(account.ID)
		trigger.AllowPublicEvents = true
		require.NoError(t, triggerRepo.Create(context.Background(), trigger))

		no := false
		updated, err := svc.Update(context.Background(), account.ID, trigger.ID,
			nil, nil, nil, nil, nil, nil, &no, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.False(t, updated.AllowPublicEvents)
	})

	t.Run("enabled by default", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)
		account := seedAccount(accountRepo, domain.PlanFree)
		created, err := svc.Create(context.Background(), account.ID, nil, "pub",
			nil, nil, nil, nil, &public, false, nil, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, domain.VisibilityPublic, created.Visibility)
	})
}

// With public triggers disabled a public trigger reads as a private one: only
// its owner, tenant members and grantees keep their access.
func TestAuthorizationService_PublicTriggersDisabled(t *testing.T) {
	newFixture := func(disabled bool) *authzFixture {
		f := newAuthzFixture()
		if disabled {
			f.authz.WithPublicTriggersDisabled()
		}
		return f
	}

	t.Run("a stranger and an anonymous lose the public read", func(t *testing.T) {
		f := newFixture(true)
		tr := factory.PublicTrigger(uuid.New())
		tr.AllowPublicEvents = true
		f.seed(t, tr)

		for name, s := range map[string]*AuthSubject{
			"authenticated stranger": accountSubject(uuid.New()),
			"anonymous":              NewPublicSubject(),
		} {
			for _, action := range allTriggerActions {
				assert.False(t, f.can(t, s, tr, action), "%s %s", name, action)
			}
		}
		assert.False(t, f.authz.IsPublicOnlyAccess(context.Background(), accountSubject(uuid.New()), tr, domain.ActionRead))
	})

	t.Run("the owner keeps every action, not through visibility", func(t *testing.T) {
		f := newFixture(true)
		owner := uuid.New()
		tr := f.seed(t, factory.PublicTrigger(owner))
		for _, action := range allTriggerActions {
			assert.True(t, f.can(t, accountSubject(owner), tr, action), "owner %s", action)
		}
		assert.True(t, f.authz.HasPrivilegedAccess(context.Background(), accountSubject(owner), tr, domain.ActionRead))
	})

	t.Run("a tenant member keeps the read", func(t *testing.T) {
		f := newFixture(true)
		tenantID, member := uuid.New(), uuid.New()
		require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, member, domain.TenantRoleViewer)))
		tr := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().Build())
		assert.True(t, f.can(t, accountSubject(member), tr, domain.ActionRead))
		assert.False(t, f.can(t, accountSubject(uuid.New()), tr, domain.ActionRead))
	})

	t.Run("a grantee keeps the granted access", func(t *testing.T) {
		f := newFixture(true)
		owner, grantee := uuid.New(), uuid.New()
		tr := f.seed(t, factory.PublicTrigger(owner))
		require.NoError(t, f.access.Grant(context.Background(),
			factory.ValidTriggerAccess(tr.ID, grantee, owner, []string{domain.PermissionStats})))
		assert.True(t, f.can(t, accountSubject(grantee), tr, domain.ActionStats))
	})

	t.Run("the effective permissions of a stranger are empty", func(t *testing.T) {
		f := newFixture(true)
		tr := f.seed(t, factory.PublicTrigger(uuid.New()))
		actions, err := f.authz.GetEffectivePermissions(context.Background(), accountSubject(uuid.New()), tr.ID)
		require.NoError(t, err)
		assert.Empty(t, actions)
	})

	t.Run("enabled: the public read is unchanged", func(t *testing.T) {
		f := newFixture(false)
		tr := f.seed(t, factory.PublicTrigger(uuid.New()))
		assert.True(t, f.can(t, accountSubject(uuid.New()), tr, domain.ActionRead))
		assert.True(t, f.can(t, NewPublicSubject(), tr, domain.ActionRead))
	})
}

// The resolver behind the scoped routes applies the same switch.
func TestScopeResolver_PublicTriggersDisabled(t *testing.T) {
	f := newScopeFixture()
	f.resolver.WithPublicTriggersDisabled()
	me, stranger := uuid.New(), uuid.New()

	mine := f.seed(t, factory.PublicTrigger(me))
	foreign := f.seed(t, factory.PublicTrigger(stranger))

	res := f.resolve(t, accountSubject(me), ScopeSpec{TriggerIDs: []uuid.UUID{mine.ID, foreign.ID}})
	assert.Equal(t, []uuid.UUID{mine.ID}, idsOf(res.Triggers))
	assert.Empty(t, res.PublicOnly)
	assert.Equal(t, []uuid.UUID{foreign.ID}, res.SkippedTriggerIDs)
}
