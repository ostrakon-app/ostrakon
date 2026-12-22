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

// paneRightsFixture is a public tenant trigger with a tenant owner (the manager
// who takes panes down) and an admin who publishes panes.
type paneRightsFixture struct {
	panes    *mock.MockPaneRepository
	triggers *mock.MockTriggerRepository
	access   *mock.MockTriggerAccessRepository
	members  *mock.MockTenantMemberRepository
	svc      *PaneService
	public   *PublicPaneService
	meta     *mock.MockScopedMetadataRepository
	trigger  *domain.Trigger
	manager  uuid.UUID
	author   *domain.TenantMember
}

func newPaneRightsFixture(t *testing.T) *paneRightsFixture {
	t.Helper()
	f := &paneRightsFixture{
		panes:    mock.NewMockPaneRepository(),
		triggers: mock.NewMockTriggerRepository(),
		access:   mock.NewMockTriggerAccessRepository(),
		members:  mock.NewMockTenantMemberRepository(),
		meta:     mock.NewMockScopedMetadataRepository(),
		manager:  uuid.New(),
	}
	tenantID := uuid.New()
	f.trigger = factory.TenantTrigger(tenantID, f.manager)
	f.trigger.Visibility = domain.VisibilityPublic
	require.NoError(t, f.triggers.Create(context.Background(), f.trigger))
	require.NoError(t, f.members.Create(context.Background(), domain.NewTenantMember(tenantID, f.manager, domain.TenantRoleOwner, nil)))
	f.author = domain.NewTenantMember(tenantID, uuid.New(), domain.TenantRoleAdmin, nil)
	require.NoError(t, f.members.Create(context.Background(), f.author))

	authz := NewAuthorizationService(f.triggers, f.access).WithTenantMemberRepo(f.members)
	f.svc = NewPaneService(f.panes, authz, mock.NewMockGroupRepository())
	f.public = NewPublicPaneService(f.panes, f.triggers,
		NewScopedMetadataService(nil, f.meta), authz)
	return f
}

func (f *paneRightsFixture) addPane(t *testing.T, owner uuid.UUID, scope domain.PaneScopeType, public bool) *domain.Pane {
	t.Helper()
	pane := domain.NewPane(owner, scope, f.trigger.ID, "P", domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h})
	pane.Public = public
	require.NoError(t, f.panes.Create(context.Background(), pane))
	return pane
}

func (f *paneRightsFixture) isPublic(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	pane, err := f.panes.Get(context.Background(), id)
	require.NoError(t, err)
	return pane.Public
}

func (f *paneRightsFixture) visible(t *testing.T, pane *domain.Pane) bool {
	t.Helper()
	ctx := context.Background()
	panes, err := f.public.ListByTrigger(ctx, f.trigger.ID)
	require.NoError(t, err)
	listed := false
	for _, p := range panes {
		listed = listed || p.ID == pane.ID
	}
	_, err = f.public.GetData(ctx, "c", pane.ID, "", "", "")
	if listed {
		require.NoError(t, err)
	} else {
		require.ErrorIs(t, err, ErrPaneNotFound)
	}
	return listed
}

// stalePaneRepo reads every pane as public: the owner made it private after the read.
type stalePaneRepo struct{ *mock.MockPaneRepository }

func (r stalePaneRepo) Get(ctx context.Context, id uuid.UUID) (*domain.Pane, error) {
	pane, err := r.MockPaneRepository.Get(ctx, id)
	if pane != nil {
		pane.Public = true
	}
	return pane, err
}

func TestPaneService_TakeDown(t *testing.T) {
	ctx := context.Background()
	off, on := false, true
	name := "renamed"
	width := domain.PaneWidthFull
	takeDown := func(svc *PaneService, account, id uuid.UUID) (*domain.Pane, error) {
		return svc.Update(ctx, account, id, nil, nil, nil, &off)
	}

	t.Run("a manager takes down the public pane of another account", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)

		got, err := takeDown(f.svc, f.manager, pane.ID)

		require.NoError(t, err)
		assert.False(t, got.Public)
		assert.Equal(t, f.author.AccountID, got.AccountID)
		assert.False(t, f.isPublic(t, pane.ID))
	})

	t.Run("a manage grant is enough", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		grantee := uuid.New()
		require.NoError(t, f.access.Grant(ctx, &domain.TriggerAccess{ID: uuid.New(), TriggerID: f.trigger.ID, SubjectType: "account", SubjectID: grantee, Permissions: []string{string(domain.PermissionManage)}}))

		_, err := takeDown(f.svc, grantee, pane.ID)

		require.NoError(t, err)
		assert.False(t, f.isPublic(t, pane.ID))
	})

	config := domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h}
	for _, tt := range []struct {
		name   string
		pname  *string
		config *domain.PaneConfig
		width  *domain.PaneWidth
		public *bool
	}{
		{name: "public false with a name", pname: &name, public: &off},
		{name: "public false with a config", config: &config, public: &off},
		{name: "public false with a width", width: &width, public: &off},
		{name: "public true", public: &on},
		{name: "name only", pname: &name},
		{name: "empty update"},
	} {
		t.Run("not found for "+tt.name, func(t *testing.T) {
			f := newPaneRightsFixture(t)
			pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)

			got, err := f.svc.Update(ctx, f.manager, pane.ID, tt.pname, tt.config, tt.width, tt.public)

			assert.ErrorIs(t, err, ErrPaneNotFound)
			assert.Nil(t, got)
			assert.True(t, f.isPublic(t, pane.ID))
		})
	}

	t.Run("not found for a private pane, a group pane, an unknown id", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		private := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, false)
		group := f.addPane(t, f.author.AccountID, domain.PaneScopeGroup, true)
		for _, id := range []uuid.UUID{private.ID, group.ID, uuid.New()} {
			got, err := takeDown(f.svc, f.manager, id)
			assert.ErrorIs(t, err, ErrPaneNotFound)
			assert.Nil(t, got)
		}
		assert.True(t, f.isPublic(t, group.ID))
	})

	t.Run("not found without the manage right", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)

		_, err := takeDown(f.svc, uuid.New(), pane.ID)

		assert.ErrorIs(t, err, ErrPaneNotFound)
		assert.True(t, f.isPublic(t, pane.ID))
	})

	t.Run("a pane made private between the read and the write is not returned", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, false)
		svc := NewPaneService(stalePaneRepo{f.panes}, f.svc.authz, mock.NewMockGroupRepository())

		got, err := takeDown(svc, f.manager, pane.ID)

		assert.ErrorIs(t, err, ErrPaneNotFound)
		assert.Nil(t, got)
	})

	t.Run("a failed trigger lookup is returned", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		boom := errors.New("boom")
		f.triggers.GetByIDErr = boom

		_, err := takeDown(f.svc, f.manager, pane.ID)

		assert.ErrorIs(t, err, boom)
		assert.NotErrorIs(t, err, ErrPaneNotFound)
		assert.True(t, f.isPublic(t, pane.ID))
	})

	t.Run("not found when the trigger of the pane is gone", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		require.NoError(t, f.triggers.Delete(ctx, f.trigger.ID))

		got, err := takeDown(f.svc, f.manager, pane.ID)

		assert.ErrorIs(t, err, ErrPaneNotFound)
		assert.Nil(t, got)
		assert.True(t, f.isPublic(t, pane.ID))
	})
}

func TestPublicPaneService_OwnerRight(t *testing.T) {
	ctx := context.Background()

	t.Run("a demoted member loses the pane, and gets it back with the role", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		assert.True(t, f.visible(t, pane))

		require.NoError(t, f.members.UpdateRole(ctx, f.author.ID, domain.TenantRoleViewer))
		assert.False(t, f.visible(t, pane))
		assert.True(t, f.isPublic(t, pane.ID), "nothing is written")

		require.NoError(t, f.members.UpdateRole(ctx, f.author.ID, domain.TenantRoleAdmin))
		assert.True(t, f.visible(t, pane))
	})

	t.Run("a removed member loses the pane", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		require.NoError(t, f.members.Delete(ctx, f.author.ID))
		assert.False(t, f.visible(t, pane))
	})

	t.Run("a revoked grant hides the pane", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		grantee := uuid.New()
		pane := f.addPane(t, grantee, domain.PaneScopeTrigger, true)
		require.NoError(t, f.access.Grant(ctx, &domain.TriggerAccess{ID: uuid.New(), TriggerID: f.trigger.ID, SubjectType: "account", SubjectID: grantee, Permissions: []string{string(domain.PermissionManage)}}))
		assert.True(t, f.visible(t, pane))

		require.NoError(t, f.access.Revoke(ctx, f.trigger.ID, "account", grantee))
		assert.False(t, f.visible(t, pane))
	})

	t.Run("each owner is evaluated once", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		for range 3 {
			f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		}
		f.members.GetMembershipCalls = 0

		panes, err := f.public.ListByTrigger(ctx, f.trigger.ID)

		require.NoError(t, err)
		assert.Len(t, panes, 3)
		assert.Equal(t, 1, f.members.GetMembershipCalls)
	})

	t.Run("no breakdown query runs for a hidden pane", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, uuid.New(), domain.PaneScopeTrigger, true)

		_, err := f.public.GetData(ctx, "c", pane.ID, "", "", "")

		assert.ErrorIs(t, err, ErrPaneNotFound)
		assert.Zero(t, f.meta.BreakdownCalls)
	})

	t.Run("a lookup cut by a canceled context is returned, never allowed", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		f.members.GetMembershipErr = errors.New("boom")
		canceled, cancel := context.WithCancel(ctx)
		cancel()

		panes, err := f.public.ListByTrigger(canceled, f.trigger.ID)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Nil(t, panes)

		_, err = f.public.GetData(canceled, "c", pane.ID, "", "", "")
		assert.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, f.meta.BreakdownCalls)
	})

	t.Run("a failed membership lookup hides the pane", func(t *testing.T) {
		f := newPaneRightsFixture(t)
		pane := f.addPane(t, f.author.AccountID, domain.PaneScopeTrigger, true)
		f.members.GetMembershipErr = errors.New("boom")
		assert.False(t, f.visible(t, pane))
	})
}
