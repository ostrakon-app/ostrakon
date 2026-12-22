//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// OST-427: the public flag of a pane (migration 049) and the public listing of a trigger.
func TestPanePublic(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accounts := postgres.NewAccountRepository(db.DB)
	alice := newIntegrationAccount(t, accounts, "pane-public-a")
	bob := newIntegrationAccount(t, accounts, "pane-public-b")
	repo := postgres.NewPaneRepository(db.DB)
	triggerID := uuid.New()

	config := domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h}
	create := func(account *domain.Account, scopeType domain.PaneScopeType, scope uuid.UUID, name string) *domain.Pane {
		t.Helper()
		pane := domain.NewPane(account.ID, scopeType, scope, name, config)
		require.NoError(t, repo.Create(ctx, pane))
		return pane
	}
	setPublic := func(pane *domain.Pane, public bool) {
		t.Helper()
		updated, err := repo.Update(ctx, pane.ID, pane.AccountID, port.PaneUpdate{Public: &public})
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, public, updated.Public)
	}
	listed := func(scope uuid.UUID) []string {
		t.Helper()
		panes, err := repo.ListPublicByTrigger(ctx, scope)
		require.NoError(t, err)
		names := make([]string, len(panes))
		for i, p := range panes {
			names[i] = p.Name
		}
		return names
	}

	a1 := create(alice, domain.PaneScopeTrigger, triggerID, "a1")
	a2 := create(alice, domain.PaneScopeTrigger, triggerID, "a2")
	b1 := create(bob, domain.PaneScopeTrigger, triggerID, "b1")
	other := create(alice, domain.PaneScopeTrigger, uuid.New(), "elsewhere")
	group := create(alice, domain.PaneScopeGroup, triggerID, "group")

	assert.False(t, a1.Public)
	stored, err := repo.Get(ctx, a1.ID)
	require.NoError(t, err)
	assert.False(t, stored.Public, "a new pane is private")
	assert.Empty(t, listed(triggerID))

	t.Run("lists the public panes of the trigger, whatever the account, by position", func(t *testing.T) {
		for _, p := range []*domain.Pane{b1, a2, a1, other, group} {
			setPublic(p, true)
		}
		// a1 and b1 both sit at position 0: creation order breaks the tie; a2 is 1.
		assert.Equal(t, []string{"a1", "b1", "a2"}, listed(triggerID), "other triggers and group scope stay out")

		ok, err := repo.Reorder(ctx, alice.ID, "trigger", triggerID, []uuid.UUID{a2.ID, a1.ID})
		require.NoError(t, err)
		require.True(t, ok)
		// Positions now: a2 0, a1 1, b1 0 (bob's own order): a2 was created before b1.
		assert.Equal(t, []string{"a2", "b1", "a1"}, listed(triggerID))
	})

	t.Run("a private pane drops out and the flag is account scoped", func(t *testing.T) {
		setPublic(a2, false)
		assert.Equal(t, []string{"b1", "a1"}, listed(triggerID))

		public := true
		updated, err := repo.Update(ctx, a1.ID, bob.ID, port.PaneUpdate{Public: &public})
		require.NoError(t, err)
		assert.Nil(t, updated, "another account cannot flip the flag")
	})

	t.Run("an update without public leaves the flag alone", func(t *testing.T) {
		name := "renamed"
		updated, err := repo.Update(ctx, a1.ID, alice.ID, port.PaneUpdate{Name: &name})
		require.NoError(t, err)
		assert.True(t, updated.Public)
	})

	t.Run("make private works on a public trigger pane only, whatever the account", func(t *testing.T) {
		updated, err := repo.MakePrivate(ctx, b1.ID)
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.False(t, updated.Public)
		assert.Equal(t, bob.ID, updated.AccountID)

		for _, id := range []uuid.UUID{b1.ID, group.ID, uuid.New()} {
			updated, err = repo.MakePrivate(ctx, id)
			require.NoError(t, err)
			assert.Nil(t, updated)
		}
		stored, err := repo.Get(ctx, group.ID)
		require.NoError(t, err)
		assert.True(t, stored.Public, "a group pane is not written")
	})
}
