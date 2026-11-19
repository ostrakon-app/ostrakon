package service

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

type scopeFixture struct {
	authzFixture
	groups   *mock.MockGroupRepository
	resolver *ScopeResolver
}

func newScopeFixture() *scopeFixture {
	f := &scopeFixture{authzFixture: *newAuthzFixture(), groups: mock.NewMockGroupRepository()}
	f.resolver = NewScopeResolver(f.triggers, f.access, f.members, f.groups)
	return f
}

func (f *scopeFixture) member(t *testing.T, tenantID, account uuid.UUID, role domain.TenantRole) {
	t.Helper()
	require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, account, role)))
}

func (f *scopeFixture) orgTrigger(t *testing.T, tenantID uuid.UUID) *domain.Trigger {
	t.Helper()
	return f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).Build())
}

func (f *scopeFixture) resolve(t *testing.T, subject *AuthSubject, spec ScopeSpec) *ResolvedScope {
	t.Helper()
	res, err := f.resolver.Resolve(context.Background(), subject, spec)
	require.NoError(t, err)
	return res
}

func idsOf(triggers []*domain.Trigger) []uuid.UUID {
	ids := make([]uuid.UUID, len(triggers))
	for i, tr := range triggers {
		ids[i] = tr.ID
	}
	return ids
}

func keySubject(account uuid.UUID, scopes ...string) *AuthSubject {
	return &AuthSubject{Type: "api_key", AccountID: account, Scopes: scopes}
}

// The resolver and AuthorizationService must give the same answer trigger by
// trigger, for every kind of subject, on a mixed set. The only rule the resolver
// adds is the API key tenant:read on organization triggers, applied here to the
// expectation.
func TestScopeResolver_EquivalentToAuthorizationService(t *testing.T) {
	f := newScopeFixture()
	ctx := context.Background()
	me, stranger := uuid.New(), uuid.New()
	orgOwner, orgAdmin, orgMember, orgViewer, orgOther := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()

	own := f.seed(t, factory.ValidTrigger(me))
	ownPublic := f.seed(t, factory.PublicTrigger(me))
	f.member(t, orgOwner, me, domain.TenantRoleOwner)
	f.member(t, orgAdmin, me, domain.TenantRoleAdmin)
	f.member(t, orgMember, me, domain.TenantRoleMember)
	f.member(t, orgViewer, me, domain.TenantRoleViewer)
	byOrg := map[uuid.UUID]*domain.Trigger{}
	for _, org := range []uuid.UUID{orgOwner, orgAdmin, orgMember, orgViewer, orgOther} {
		byOrg[org] = f.orgTrigger(t, org)
	}

	grantedStats := f.seed(t, factory.ValidTrigger(stranger))
	grantedRead := f.seed(t, factory.ValidTrigger(stranger))
	grantedManage := f.seed(t, factory.ValidTrigger(stranger))
	revoked := f.seed(t, factory.ValidTrigger(stranger))
	for tr, perms := range map[*domain.Trigger][]string{
		grantedStats:  {domain.PermissionStats},
		grantedRead:   {domain.PermissionRead},
		grantedManage: {domain.PermissionManage},
		revoked:       {domain.PermissionStats},
	} {
		require.NoError(t, f.access.Grant(ctx, factory.ValidTriggerAccess(tr.ID, me, stranger, perms)))
	}
	require.NoError(t, f.access.Revoke(ctx, revoked.ID, domain.SubjectTypeAccount, me))

	thirdParty := f.seed(t, factory.ValidTrigger(stranger))
	thirdPartyPublic := f.seed(t, factory.PublicTrigger(stranger))
	missing := uuid.New()

	all := []*domain.Trigger{own, ownPublic, grantedStats, grantedRead, grantedManage, revoked, thirdParty, thirdPartyPublic}
	for _, tr := range byOrg {
		all = append(all, tr)
	}
	requested := append(idsOf(all), missing)

	tenantRead := func(org uuid.UUID) string { return domain.ScopeTenantRead(org.String()) }
	subjects := map[string]*AuthSubject{
		"jwt":                     accountSubject(me),
		"stranger jwt":            accountSubject(stranger),
		"key stats on everything": keySubject(me, "trigger:stats:*"),
		"key stats and every org": keySubject(me, "trigger:stats:*", tenantRead(orgOwner), tenantRead(orgAdmin), tenantRead(orgMember), tenantRead(orgViewer), tenantRead(orgOther)),
		"key limited to one":      keySubject(me, "trigger:stats:"+own.ID.String()),
		"key limited to one org":  keySubject(me, "trigger:stats:"+byOrg[orgMember].ID.String(), tenantRead(orgMember)),
		"key limited, no tenant":  keySubject(me, "trigger:stats:"+byOrg[orgMember].ID.String()),
		"key read only":           keySubject(me, "trigger:read:*"),
		"key manage everything":   keySubject(me, "trigger:manage:*", tenantRead(orgViewer)),
	}

	for name, subject := range subjects {
		t.Run(name, func(t *testing.T) {
			var want []uuid.UUID
			var wantAll []uuid.UUID
			for _, tr := range all {
				ok, err := f.authz.CanAccessTrigger(ctx, subject, tr.ID, domain.ActionStats)
				require.NoError(t, err)
				if ok && tr.OwnerType == domain.OwnerTypeTenant && subject.Type == "api_key" &&
					!domain.MatchScope(subject.Scopes, tenantRead(tr.OwnerID)) {
					ok = false // the one rule the resolver adds
				}
				if !ok {
					continue
				}
				want = append(want, tr.ID)
				// scope=all only reaches personal, member-organization and granted triggers.
				_, grant := f.grantOf(ctx, tr.ID, subject.AccountID)
				member, _ := f.members.GetMembership(ctx, tr.OwnerID, subject.AccountID)
				if tr.OwnerID == subject.AccountID || member != nil || grant {
					wantAll = append(wantAll, tr.ID)
				}
			}

			byIDs := f.resolve(t, subject, ScopeSpec{TriggerIDs: requested})
			assert.ElementsMatch(t, want, idsOf(byIDs.Triggers), "trigger_ids")
			assert.ElementsMatch(t, subtract(requested, want), byIDs.SkippedTriggerIDs, "skipped")

			everything := f.resolve(t, subject, ScopeSpec{All: true})
			// Triggers owned by the subject account but invisible to scope=all do not exist
			// in this fixture, and strangers' public triggers are never candidates.
			assert.ElementsMatch(t, wantAll, idsOf(everything.Triggers), "scope=all")
		})
	}
}

func (f *scopeFixture) grantOf(ctx context.Context, triggerID, account uuid.UUID) (*domain.TriggerAccess, bool) {
	a, _ := f.access.GetAccess(ctx, triggerID, domain.SubjectTypeAccount, account)
	return a, a != nil
}

func subtract(all []uuid.UUID, remove []uuid.UUID) []uuid.UUID {
	gone := map[uuid.UUID]bool{}
	for _, id := range remove {
		gone[id] = true
	}
	out := []uuid.UUID{}
	for _, id := range all {
		if !gone[id] {
			out = append(out, id)
		}
	}
	return out
}

func TestScopeResolver_SpecMustBeExactlyOneForm(t *testing.T) {
	f := newScopeFixture()
	me := uuid.New()
	group := uuid.New()
	id := uuid.New()
	owner := &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: me}
	cases := map[string]ScopeSpec{
		"none":            {},
		"all + owner":     {All: true, Owner: owner},
		"owner + group":   {Owner: owner, GroupID: &group},
		"ids + all":       {TriggerIDs: []uuid.UUID{id}, All: true},
		"empty id list":   {TriggerIDs: []uuid.UUID{}},
		"too many ids":    {TriggerIDs: make([]uuid.UUID, MaxScopeTriggerIDs+1)},
		"all four":        {All: true, Owner: owner, GroupID: &group, TriggerIDs: []uuid.UUID{id}},
		"group + ids":     {GroupID: &group, TriggerIDs: []uuid.UUID{id}},
		"empty ids + all": {All: true, TriggerIDs: []uuid.UUID{}},
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.resolver.Resolve(context.Background(), accountSubject(me), spec)
			assert.ErrorIs(t, err, ErrInvalidScope)
		})
	}

	_, err := f.resolver.Resolve(context.Background(), NewPublicSubject(), ScopeSpec{All: true})
	assert.ErrorIs(t, err, ErrUnauthorized, "anonymous is never resolved")
}

func TestScopeResolver_TriggerIDs_SkippedHasNoOracle(t *testing.T) {
	f := newScopeFixture()
	me, stranger := uuid.New(), uuid.New()
	mine := f.seed(t, factory.ValidTrigger(me))
	theirs := f.seed(t, factory.ValidTrigger(stranger))
	missing := uuid.New()

	res := f.resolve(t, accountSubject(me), ScopeSpec{TriggerIDs: []uuid.UUID{theirs.ID, mine.ID, missing, mine.ID}})
	assert.Equal(t, []uuid.UUID{mine.ID}, idsOf(res.Triggers))
	// Request order, duplicates folded, nonexistent and denied are the same answer.
	assert.Equal(t, []uuid.UUID{theirs.ID, missing}, res.SkippedTriggerIDs)
	assert.False(t, res.Truncated)
}

func TestScopeResolver_Owner(t *testing.T) {
	f := newScopeFixture()
	me, stranger, org := uuid.New(), uuid.New(), uuid.New()
	mine := f.seed(t, factory.ValidTrigger(me))
	shared := f.seed(t, factory.ValidTrigger(stranger))
	require.NoError(t, f.access.Grant(context.Background(), factory.ValidTriggerAccess(shared.ID, me, stranger, []string{domain.PermissionStats})))
	orgTrigger := f.orgTrigger(t, org)
	personal := &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: me}
	tenant := &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: org}

	t.Run("personal excludes grants, like GET /triggers?owner=", func(t *testing.T) {
		res := f.resolve(t, accountSubject(me), ScopeSpec{Owner: personal})
		assert.Equal(t, []uuid.UUID{mine.ID}, idsOf(res.Triggers))
	})

	t.Run("tenant member reads every trigger, viewer included", func(t *testing.T) {
		for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
			caller := uuid.New()
			f.member(t, org, caller, role)
			res := f.resolve(t, accountSubject(caller), ScopeSpec{Owner: tenant})
			assert.Equal(t, []uuid.UUID{orgTrigger.ID}, idsOf(res.Triggers), role)
		}
	})

	t.Run("non-member gets 404", func(t *testing.T) {
		_, err := f.resolver.Resolve(context.Background(), accountSubject(uuid.New()), ScopeSpec{Owner: tenant})
		assert.ErrorIs(t, err, ErrScopeNotFound)
	})

	t.Run("someone else's personal workspace is 404", func(t *testing.T) {
		_, err := f.resolver.Resolve(context.Background(), accountSubject(stranger), ScopeSpec{Owner: personal})
		assert.ErrorIs(t, err, ErrScopeNotFound)
	})

	t.Run("API key needs tenant:read on the organization", func(t *testing.T) {
		caller := uuid.New()
		f.member(t, org, caller, domain.TenantRoleMember)
		_, err := f.resolver.Resolve(context.Background(), keySubject(caller, "trigger:stats:*"), ScopeSpec{Owner: tenant})
		assert.ErrorIs(t, err, ErrScopeNotFound)

		res := f.resolve(t, keySubject(caller, "trigger:stats:*", domain.ScopeTenantRead(org.String())), ScopeSpec{Owner: tenant})
		assert.Equal(t, []uuid.UUID{orgTrigger.ID}, idsOf(res.Triggers))

		res = f.resolve(t, keySubject(caller, domain.ScopeTenantRead(org.String())), ScopeSpec{Owner: tenant})
		assert.Empty(t, res.Triggers, "tenant:read alone does not give the data of a trigger")
	})

	t.Run("API key limited to one personal trigger", func(t *testing.T) {
		other := f.seed(t, factory.ValidTrigger(me))
		res := f.resolve(t, keySubject(me, "trigger:stats:"+other.ID.String()), ScopeSpec{Owner: personal})
		assert.Equal(t, []uuid.UUID{other.ID}, idsOf(res.Triggers))
	})
}

func TestScopeResolver_Group(t *testing.T) {
	f := newScopeFixture()
	ctx := context.Background()
	me, stranger, org, otherOrg := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	f.member(t, org, me, domain.TenantRoleViewer)

	personal := domain.NewGroup(me, "mine", "#ffffff", "i")
	orgGroup := domain.NewTenantGroup(org, "org", "#ffffff", "i")
	foreignOrgGroup := domain.NewTenantGroup(otherOrg, "foreign", "#ffffff", "i")
	strangerGroup := domain.NewGroup(stranger, "theirs", "#ffffff", "i")
	for _, g := range []*domain.Group{personal, orgGroup, foreignOrgGroup, strangerGroup} {
		require.NoError(t, f.groups.Create(ctx, g))
	}
	inGroup := func(tr *domain.Trigger, g *domain.Group) *domain.Trigger {
		tr.GroupID = &g.ID
		return tr
	}
	mine := f.seed(t, inGroup(factory.ValidTrigger(me), personal))
	f.seed(t, factory.ValidTrigger(me)) // not in the group
	orgOne := f.seed(t, inGroup(factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build(), orgGroup))
	orgTwo := f.seed(t, inGroup(factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build(), orgGroup))
	f.seed(t, inGroup(factory.NewTriggerBuilder().AsTenantOwned(otherOrg, uuid.New()).Build(), foreignOrgGroup))

	res := f.resolve(t, accountSubject(me), ScopeSpec{GroupID: &personal.ID})
	assert.Equal(t, []uuid.UUID{mine.ID}, idsOf(res.Triggers))

	res = f.resolve(t, accountSubject(me), ScopeSpec{GroupID: &orgGroup.ID})
	assert.ElementsMatch(t, []uuid.UUID{orgOne.ID, orgTwo.ID}, idsOf(res.Triggers), "a viewer reads the group of its organization")

	missing := uuid.New()
	for name, id := range map[string]uuid.UUID{
		"someone else's personal group": strangerGroup.ID,
		"organization I am not in":      foreignOrgGroup.ID,
		"nonexistent":                   missing,
	} {
		_, err := f.resolver.Resolve(ctx, accountSubject(me), ScopeSpec{GroupID: &id})
		assert.ErrorIs(t, err, ErrScopeNotFound, name)
	}

	t.Run("API key: tenant:read and trigger:stats per organization trigger", func(t *testing.T) {
		scopes := []string{"trigger:stats:" + orgOne.ID.String()}
		_, err := f.resolver.Resolve(ctx, keySubject(me, scopes...), ScopeSpec{GroupID: &orgGroup.ID})
		assert.ErrorIs(t, err, ErrScopeNotFound, "no tenant:read on the group's organization")

		scopes = append(scopes, domain.ScopeTenantRead(org.String()))
		res := f.resolve(t, keySubject(me, scopes...), ScopeSpec{GroupID: &orgGroup.ID})
		assert.Equal(t, []uuid.UUID{orgOne.ID}, idsOf(res.Triggers), "only the trigger the key may read")
	})
}

func TestScopeResolver_TruncationIsDeterministicAndAfterFiltering(t *testing.T) {
	f := newScopeFixture()
	me := uuid.New()
	base := time.Now().Add(-time.Hour)
	var created []*domain.Trigger
	for i := 0; i < MaxScopeTriggers+7; i++ {
		tr := factory.ValidTrigger(me)
		// Pairs share a timestamp: the id breaks the tie.
		tr.CreatedAt = base.Add(time.Duration(i/2) * time.Second)
		created = append(created, f.seed(t, tr))
	}
	sort.Slice(created, func(i, j int) bool {
		if !created[i].CreatedAt.Equal(created[j].CreatedAt) {
			return created[i].CreatedAt.Before(created[j].CreatedAt)
		}
		return created[i].ID.String() < created[j].ID.String()
	})
	want := idsOf(created[:MaxScopeTriggers])

	owner := &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: me}
	for i := 0; i < 5; i++ { // the mock iterates a map: any instability shows up
		res := f.resolve(t, accountSubject(me), ScopeSpec{Owner: owner})
		assert.True(t, res.Truncated)
		assert.Equal(t, want, idsOf(res.Triggers), "same set, same order on every call")
	}

	t.Run("cap counts readable triggers only", func(t *testing.T) {
		key := keySubject(me, "trigger:stats:"+created[0].ID.String(), "trigger:stats:"+created[1].ID.String())
		res := f.resolve(t, key, ScopeSpec{Owner: owner})
		assert.False(t, res.Truncated, "507 candidates, 2 readable: nothing to truncate")
		assert.Len(t, res.Triggers, 2)
	})
}

func TestScopeResolver_ScopeAllCap(t *testing.T) {
	f := newScopeFixture()
	me, stranger := uuid.New(), uuid.New()
	for i := 0; i < MaxScopeTriggersAll; i++ {
		f.seed(t, factory.ValidTrigger(me))
	}
	// Triggers that exist but are not readable change nothing: no oracle on them.
	for i := 0; i < 20; i++ {
		f.seed(t, factory.ValidTrigger(stranger))
		f.orgTrigger(t, uuid.New())
	}

	res := f.resolve(t, accountSubject(me), ScopeSpec{All: true})
	assert.Len(t, res.Triggers, MaxScopeTriggersAll)
	assert.False(t, res.Truncated, "exactly the cap is not a truncation")

	f.seed(t, factory.ValidTrigger(me))
	res = f.resolve(t, accountSubject(me), ScopeSpec{All: true})
	assert.Len(t, res.Triggers, MaxScopeTriggersAll)
	assert.True(t, res.Truncated)
}

// PublicOnly names the triggers read through their public visibility alone:
// their server-generated metadata must stay hidden.
func TestScopeResolver_PublicOnly(t *testing.T) {
	f := newScopeFixture()
	me, stranger, tenantID := uuid.New(), uuid.New(), uuid.New()
	f.member(t, tenantID, me, domain.TenantRoleViewer)

	public := func(owner uuid.UUID) *domain.Trigger {
		return f.seed(t, factory.NewTriggerBuilder().WithAccountID(owner).WithOwnerID(owner).AsPublic().Build())
	}
	mine := public(me)                                                                                   // owner
	foreign := public(stranger)                                                                          // visibility only
	granted := public(stranger)                                                                          // grantee
	private := f.seed(t, factory.ValidTrigger(stranger))                                                 // not readable
	org := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().Build()) // member
	foreignOrg := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(uuid.New(), uuid.New()).AsPublic().Build())
	require.NoError(t, f.access.Grant(context.Background(),
		factory.ValidTriggerAccess(granted.ID, me, stranger, []string{domain.PermissionStats})))

	res := f.resolve(t, accountSubject(me), ScopeSpec{TriggerIDs: []uuid.UUID{
		mine.ID, foreign.ID, granted.ID, private.ID, org.ID, foreignOrg.ID,
	}})

	assert.ElementsMatch(t, []uuid.UUID{mine.ID, foreign.ID, granted.ID, org.ID, foreignOrg.ID}, idsOf(res.Triggers))
	assert.Equal(t, map[uuid.UUID]bool{foreign.ID: true, foreignOrg.ID: true}, res.PublicOnly)

	t.Run("scope=all holds no public-only trigger of others", func(t *testing.T) {
		all := f.resolve(t, accountSubject(me), ScopeSpec{All: true})
		assert.Empty(t, all.PublicOnly)
	})
}
