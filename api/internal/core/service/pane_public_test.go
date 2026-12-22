package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func boolPtr(b bool) *bool { return &b }

func TestPaneService_UpdatePublic(t *testing.T) {
	ctx := context.Background()

	t.Run("a manager makes a trigger pane public, then private", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "Hourly", validPaneConfig())
		require.NoError(t, err)
		assert.False(t, pane.Public, "a new pane is private")

		updated, err := svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.NoError(t, err)
		assert.True(t, updated.Public)
		stored, err := paneRepo.Get(ctx, pane.ID)
		require.NoError(t, err)
		assert.True(t, stored.Public, "persisted")

		updated, err = svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(false))
		require.NoError(t, err)
		assert.False(t, updated.Public)
	})

	t.Run("an account that only reads the trigger cannot make a pane public", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		reader := factory.ValidAccount()
		trigger := factory.PublicTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(ctx, trigger))
		pane, err := svc.Create(ctx, reader.ID, domain.PaneScopeTrigger, trigger.ID, "Mine", validPaneConfig())
		require.NoError(t, err)

		_, err = svc.Update(ctx, reader.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.ErrorIs(t, err, ErrPaneForbidden)
		stored, err := paneRepo.Get(ctx, pane.ID)
		require.NoError(t, err)
		assert.False(t, stored.Public)
	})

	t.Run("a group pane cannot be public", func(t *testing.T) {
		svc, _, _, groupRepo := setupPaneService()
		owner := factory.ValidAccount()
		group := domain.NewGroup(owner.ID, "Group", "#a855f7", "bot")
		require.NoError(t, groupRepo.Create(ctx, group))
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeGroup, group.ID, "G", validPaneConfig())
		require.NoError(t, err)

		_, err = svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.ErrorIs(t, err, ErrPanePublicScope)
	})

	t.Run("a pane of another account is not found", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		intruder := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "P", validPaneConfig())
		require.NoError(t, err)

		_, err = svc.Update(ctx, intruder.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("a server-generated key is refused", func(t *testing.T) {
		for name, mutate := range map[string]func(c *domain.PaneConfig){
			"axis":    func(c *domain.PaneConfig) { c.Dimension = "_source_ip" },
			"country": func(c *domain.PaneConfig) { c.Dimension = CountryDimension },
			"cross":   func(c *domain.PaneConfig) { c.Cross = "_user_agent" },
			"filter":  func(c *domain.PaneConfig) { c.Filters = map[string]any{"_geo_city": "Paris"} },
			"measure": func(c *domain.PaneConfig) { c.Measure = "sum:_geo_lat" },
		} {
			t.Run(name, func(t *testing.T) {
				svc, paneRepo, triggerRepo, _ := setupPaneService()
				owner := factory.ValidAccount()
				trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
				config := validPaneConfig()
				mutate(&config)
				pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "P", config)
				require.NoError(t, err)

				_, err = svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
				require.ErrorIs(t, err, ErrPanePublicSystemKey)
				stored, err := paneRepo.Get(ctx, pane.ID)
				require.NoError(t, err)
				assert.False(t, stored.Public)
			})
		}
	})

	t.Run("a map pane on @country is allowed", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		config := domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: CountryDimension, Interval: domain.PaneInterval1h}
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "Map", config)
		require.NoError(t, err)

		updated, err := svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.NoError(t, err)
		assert.True(t, updated.Public)
	})

	t.Run("a public pane cannot be edited onto a server-generated key", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "P", validPaneConfig())
		require.NoError(t, err)
		_, err = svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.NoError(t, err)

		bad := validPaneConfig()
		bad.Dimension = "_geo_country"
		_, err = svc.Update(ctx, owner.ID, pane.ID, nil, &bad, nil, nil)
		require.ErrorIs(t, err, ErrPanePublicSystemKey)
		stored, err := paneRepo.Get(ctx, pane.ID)
		require.NoError(t, err)
		assert.Equal(t, "metadata.hour", stored.Config.Dimension, "config untouched")

		// Going private and editing in the same call is fine.
		_, err = svc.Update(ctx, owner.ID, pane.ID, nil, &bad, nil, boolPtr(false))
		require.NoError(t, err)
	})

	t.Run("an owner who lost the manage right cannot edit a public pane but can make it private", func(t *testing.T) {
		svc, paneRepo, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		reader := factory.ValidAccount()
		trigger := factory.PublicTrigger(owner.ID)
		require.NoError(t, triggerRepo.Create(ctx, trigger))
		pane, err := svc.Create(ctx, reader.ID, domain.PaneScopeTrigger, trigger.ID, "Mine", validPaneConfig())
		require.NoError(t, err)
		// The pane was made public while the account could manage the trigger.
		_, err = paneRepo.Update(ctx, pane.ID, reader.ID, port.PaneUpdate{Public: boolPtr(true)})
		require.NoError(t, err)

		edited := validPaneConfig()
		edited.Dimension = "metadata.plan"
		_, err = svc.Update(ctx, reader.ID, pane.ID, nil, &edited, nil, nil)
		require.ErrorIs(t, err, ErrPaneForbidden)
		_, err = svc.Update(ctx, reader.ID, pane.ID, nil, nil, nil, boolPtr(true))
		require.ErrorIs(t, err, ErrPaneForbidden)
		_, err = svc.Update(ctx, reader.ID, pane.ID, ptr("Renamed"), nil, nil, nil)
		require.ErrorIs(t, err, ErrPaneForbidden, "the name is published too")
		_, err = svc.Update(ctx, reader.ID, pane.ID, nil, nil, ptr(domain.PaneWidthFull), nil)
		require.ErrorIs(t, err, ErrPaneForbidden, "the width is published too")
		stored, err := paneRepo.Get(ctx, pane.ID)
		require.NoError(t, err)
		assert.Equal(t, "metadata.hour", stored.Config.Dimension, "config untouched")
		assert.Equal(t, "Mine", stored.Name, "name untouched")

		updated, err := svc.Update(ctx, reader.ID, pane.ID, ptr("Private"), nil, ptr(domain.PaneWidthFull), boolPtr(false))
		require.NoError(t, err)
		assert.False(t, updated.Public)
		assert.Equal(t, "Private", updated.Name)
	})

	t.Run("a map pane is checked like the others", func(t *testing.T) {
		for name, mutate := range map[string]func(c *domain.PaneConfig){
			"axis":   func(c *domain.PaneConfig) { c.Dimension = "_source_ip" },
			"cross":  func(c *domain.PaneConfig) { c.Cross = "_user_agent" },
			"filter": func(c *domain.PaneConfig) { c.Filters = map[string]any{"_geo_city": "Paris"} },
		} {
			t.Run(name, func(t *testing.T) {
				svc, _, triggerRepo, _ := setupPaneService()
				owner := factory.ValidAccount()
				trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
				config := domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: CountryDimension, Interval: domain.PaneInterval1h}
				mutate(&config)
				pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "Map", config)
				require.NoError(t, err)

				_, err = svc.Update(ctx, owner.ID, pane.ID, nil, nil, nil, boolPtr(true))
				require.ErrorIs(t, err, ErrPanePublicSystemKey)
			})
		}
	})

	t.Run("a private pane can use a server-generated key", func(t *testing.T) {
		svc, _, triggerRepo, _ := setupPaneService()
		owner := factory.ValidAccount()
		trigger := seedOwnedTrigger(t, triggerRepo, owner.ID)
		pane, err := svc.Create(ctx, owner.ID, domain.PaneScopeTrigger, trigger.ID, "P", validPaneConfig())
		require.NoError(t, err)

		bad := validPaneConfig()
		bad.Dimension = CountryDimension
		_, err = svc.Update(ctx, owner.ID, pane.ID, nil, &bad, nil, nil)
		require.NoError(t, err)
	})
}

func testPaneAuthz(triggers *mock.MockTriggerRepository) *AuthorizationService {
	return NewAuthorizationService(triggers, mock.NewMockTriggerAccessRepository())
}

// publicPaneFixture is a public trigger with panes, served by a PublicPaneService
// whose breakdown query hits a mock repository.
type publicPaneFixture struct {
	svc      *PublicPaneService
	panes    *mock.MockPaneRepository
	triggers *mock.MockTriggerRepository
	meta     *mock.MockScopedMetadataRepository
	trigger  *domain.Trigger
}

func newPublicPaneFixture(t *testing.T) *publicPaneFixture {
	t.Helper()
	f := &publicPaneFixture{
		panes:    mock.NewMockPaneRepository(),
		triggers: mock.NewMockTriggerRepository(),
		meta:     mock.NewMockScopedMetadataRepository(),
	}
	f.trigger = factory.PublicTrigger(uuid.New())
	require.NoError(t, f.triggers.Create(context.Background(), f.trigger))
	f.svc = NewPublicPaneService(f.panes, f.triggers, NewScopedMetadataService(nil, f.meta), testPaneAuthz(f.triggers))
	return f
}

func (f *publicPaneFixture) addPane(t *testing.T, name string, public bool, config domain.PaneConfig) *domain.Pane {
	t.Helper()
	pane := domain.NewPane(f.trigger.OwnerID, domain.PaneScopeTrigger, f.trigger.ID, name, config)
	pane.Public = public
	require.NoError(t, f.panes.Create(context.Background(), pane))
	stored, err := f.panes.Get(context.Background(), pane.ID)
	require.NoError(t, err)
	return stored
}

func TestPublicPaneService_ListByTrigger(t *testing.T) {
	ctx := context.Background()

	t.Run("lists only the public panes, by position", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		first := f.addPane(t, "first", true, validPaneConfig())
		f.addPane(t, "hidden", false, validPaneConfig())
		third := f.addPane(t, "third", true, validPaneConfig())
		// Another trigger's public pane stays out.
		other := domain.NewPane(uuid.New(), domain.PaneScopeTrigger, uuid.New(), "other", validPaneConfig())
		other.Public = true
		require.NoError(t, f.panes.Create(ctx, other))

		panes, err := f.svc.ListByTrigger(ctx, f.trigger.ID)
		require.NoError(t, err)
		require.Len(t, panes, 2)
		assert.Equal(t, []uuid.UUID{first.ID, third.ID}, []uuid.UUID{panes[0].ID, panes[1].ID})
	})

	t.Run("skips a pane whose stored config reads a server-generated key", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		ok := f.addPane(t, "ok", true, validPaneConfig())
		bad := validPaneConfig()
		bad.Dimension = "_source_ip"
		f.addPane(t, "bad axis", true, bad)
		mapBad := domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: "_source_ip", Interval: domain.PaneInterval1h}
		f.addPane(t, "bad map", true, mapBad)
		filtered := validPaneConfig()
		filtered.Filters = map[string]any{"_geo_city": "Paris"}
		f.addPane(t, "bad filter", true, filtered)

		panes, err := f.svc.ListByTrigger(ctx, f.trigger.ID)
		require.NoError(t, err)
		require.Len(t, panes, 1)
		assert.Equal(t, ok.ID, panes[0].ID)
	})

	t.Run("no public pane is an empty list", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		panes, err := f.svc.ListByTrigger(ctx, f.trigger.ID)
		require.NoError(t, err)
		assert.NotNil(t, panes)
		assert.Empty(t, panes)
	})

	t.Run("a private trigger is not found even with a public pane", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		private := factory.ValidTrigger(uuid.New())
		require.NoError(t, f.triggers.Create(ctx, private))
		pane := domain.NewPane(uuid.New(), domain.PaneScopeTrigger, private.ID, "p", validPaneConfig())
		pane.Public = true
		require.NoError(t, f.panes.Create(ctx, pane))

		_, err := f.svc.ListByTrigger(ctx, private.ID)
		require.ErrorIs(t, err, ErrTriggerNotFound)
	})

	t.Run("an unknown trigger is not found", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		_, err := f.svc.ListByTrigger(ctx, uuid.New())
		require.ErrorIs(t, err, ErrTriggerNotFound)
	})
}

func TestPublicPaneService_GetData(t *testing.T) {
	ctx := context.Background()
	config := domain.PaneConfig{
		Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h,
		Measure: "sum:cost_usd", Filters: map[string]any{"env": "prod"},
	}

	t.Run("computes the breakdown from the stored config", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		f.meta.Breakdown = port.ScopedBreakdownResult{Total: 3, Buckets: []port.BreakdownBucket{{Key: "pro", Count: 3}}}
		pane := f.addPane(t, "plans", true, config)

		out, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, int64(3), out.Result.Total)
		assert.Equal(t, "sum:cost_usd", out.Measure)

		q := f.meta.LastBreakdownQuery
		assert.Equal(t, []uuid.UUID{f.trigger.ID}, q.TriggerIDs)
		assert.Equal(t, "plan", q.Dimension)
		assert.Equal(t, "cost_usd", q.SumKey)
		assert.Equal(t, map[string]interface{}{"env": "prod"}, q.Filter)
	})

	t.Run("the window is capped at 30 days", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)

		out, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "now-365d", "now", "")
		require.NoError(t, err)
		assert.LessOrEqual(t, out.To.Sub(out.From), MaxScopedMetadataLookback)
		assert.Equal(t, MaxScopedMetadataLookback, out.To.Sub(out.From))
	})

	t.Run("the window is clamped to the last 30 days, not only in length", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)

		_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "now-90d", "now-45d", "")
		require.ErrorIs(t, err, ErrInvalidTimeRange, "a window that ends before now-30d is refused")
		assert.Zero(t, f.meta.BreakdownCalls)

		out, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "2020-01-01", "2020-01-30", "")
		require.ErrorIs(t, err, ErrInvalidTimeRange)
		assert.Nil(t, out)

		// A window straddling now-30d keeps only its recent part.
		out, err = f.svc.GetData(ctx, "203.0.113.1", pane.ID, "now-40d", "now-10d", "")
		require.NoError(t, err)
		assert.InDelta(t, (20 * 24 * time.Hour).Seconds(), out.To.Sub(out.From).Seconds(), 5)
		assert.WithinDuration(t, time.Now().Add(-MaxScopedMetadataLookback), out.From, 5*time.Second)
	})

	t.Run("a pane range wins over the visitor window", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		withRange := config
		withRange.Range = domain.PaneRange6h
		pane := f.addPane(t, "plans", true, withRange)

		out, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "now-30d", "now", "")
		require.NoError(t, err)
		assert.InDelta(t, (6 * time.Hour).Seconds(), out.To.Sub(out.From).Seconds(), 2)
	})

	t.Run("without range or window the last 24 hours are read", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)

		out, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
		require.NoError(t, err)
		assert.InDelta(t, (24 * time.Hour).Seconds(), out.To.Sub(out.From).Seconds(), 2)
	})

	t.Run("a bad window or time zone is refused", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)

		_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "yesterday", "", "")
		require.ErrorIs(t, err, ErrInvalidTimeRange)
		_, err = f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "Mars/Base")
		require.ErrorIs(t, err, ErrInvalidTimezone)
	})

	t.Run("a private pane is not found and nothing is queried", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", false, config)

		_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
		require.ErrorIs(t, err, ErrPaneNotFound)
		assert.Zero(t, f.meta.BreakdownCalls)
	})

	t.Run("a public pane of a private trigger is not found", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		private := factory.ValidTrigger(uuid.New())
		require.NoError(t, f.triggers.Create(ctx, private))
		pane := domain.NewPane(uuid.New(), domain.PaneScopeTrigger, private.ID, "p", config)
		pane.Public = true
		require.NoError(t, f.panes.Create(ctx, pane))

		_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
		require.ErrorIs(t, err, ErrPaneNotFound)
		assert.Zero(t, f.meta.BreakdownCalls)
	})

	t.Run("an unknown pane is not found", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		_, err := f.svc.GetData(ctx, "203.0.113.1", uuid.New(), "", "", "")
		require.ErrorIs(t, err, ErrPaneNotFound)
	})

	t.Run("a stored config on a server-generated key is refused", func(t *testing.T) {
		for name, mutate := range map[string]func(c *domain.PaneConfig){
			"axis":    func(c *domain.PaneConfig) { c.Dimension = "_source_ip" },
			"country": func(c *domain.PaneConfig) { c.Dimension = CountryDimension },
			"cross":   func(c *domain.PaneConfig) { c.Cross = "_user_agent" },
			"filter":  func(c *domain.PaneConfig) { c.Filters = map[string]any{"_source_ip": "1.2.3.4"} },
			"measure": func(c *domain.PaneConfig) { c.Measure = "sum:_geo_lat" },
		} {
			t.Run(name, func(t *testing.T) {
				f := newPublicPaneFixture(t)
				bad := config
				mutate(&bad)
				pane := f.addPane(t, "bad", true, bad)

				_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
				require.ErrorIs(t, err, ErrPanePublicSystemKey)
				assert.Zero(t, f.meta.BreakdownCalls)
			})
		}
	})

	t.Run("a map pane has no breakdown", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "map", true, domain.PaneConfig{Viz: domain.PaneVizMap, Dimension: CountryDimension, Interval: domain.PaneInterval1h})

		_, err := f.svc.GetData(ctx, "203.0.113.1", pane.ID, "", "", "")
		require.ErrorIs(t, err, ErrPublicPaneMap)
		assert.Zero(t, f.meta.BreakdownCalls)
	})
}

func TestPublicPaneService_LimiterReleasedOnError(t *testing.T) {
	ctx := context.Background()
	config := domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h}
	const client = "203.0.113.1"

	settled := func(t *testing.T, svc *PublicPaneService) {
		t.Helper()
		svc.public.mu.Lock()
		defer svc.public.mu.Unlock()
		assert.Zero(t, svc.public.total)
		assert.Empty(t, svc.public.perClient)
	}

	t.Run("pane repository error", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)
		f.panes.GetErr = errors.New("db down")
		_, err := f.svc.GetData(ctx, client, pane.ID, "", "", "")
		require.Error(t, err)
		settled(t, f.svc)
	})

	t.Run("private pane", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", false, config)
		_, err := f.svc.GetData(ctx, client, pane.ID, "", "", "")
		require.ErrorIs(t, err, ErrPaneNotFound)
		settled(t, f.svc)
	})

	t.Run("breakdown repository error", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		pane := f.addPane(t, "plans", true, config)
		f.meta.Err = errors.New("db down")
		_, err := f.svc.GetData(ctx, client, pane.ID, "", "", "")
		require.Error(t, err)
		settled(t, f.svc)
	})

	t.Run("concurrent failing calls", func(t *testing.T) {
		f := newPublicPaneFixture(t)
		private := f.addPane(t, "plans", false, config)
		var wg sync.WaitGroup
		for i := 0; i < 32; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				// Some calls are refused by the caps, the others fail on the pane.
				_, _ = f.svc.GetData(ctx, client, private.ID, "", "", "")
			}()
		}
		wg.Wait()
		settled(t, f.svc)
	})
}

// gatedBreakdown blocks every breakdown query until released, to hold concurrency slots.
type gatedBreakdown struct {
	*mock.MockScopedMetadataRepository
	entered chan struct{}
	release chan struct{}
}

func (g *gatedBreakdown) GetScopedBreakdown(ctx context.Context, q port.ScopedBreakdownQuery) (*port.ScopedBreakdownResult, error) {
	g.entered <- struct{}{}
	<-g.release
	return &port.ScopedBreakdownResult{}, nil
}

func TestPublicPaneService_ConcurrencyCaps(t *testing.T) {
	ctx := context.Background()
	f := newPublicPaneFixture(t)
	pane := f.addPane(t, "plans", true, domain.PaneConfig{Viz: domain.PaneVizBars, Dimension: "plan", Interval: domain.PaneInterval1h})

	newSvc := func() (*PublicPaneService, *gatedBreakdown) {
		gate := &gatedBreakdown{
			MockScopedMetadataRepository: f.meta,
			entered:                      make(chan struct{}, 64),
			release:                      make(chan struct{}),
		}
		return NewPublicPaneService(f.panes, f.triggers, NewScopedMetadataService(nil, gate), testPaneAuthz(f.triggers)), gate
	}
	call := func(svc *PublicPaneService, client string) error {
		_, err := svc.GetData(ctx, client, pane.ID, "", "", "")
		return err
	}
	hold := func(svc *PublicPaneService, gate *gatedBreakdown, client string, n int) chan error {
		done := make(chan error, n)
		for i := 0; i < n; i++ {
			go func() { done <- call(svc, client) }()
		}
		for i := 0; i < n; i++ {
			<-gate.entered
		}
		return done
	}

	t.Run("one client is capped, then released", func(t *testing.T) {
		svc, gate := newSvc()
		done := hold(svc, gate, "203.0.113.1", MaxConcurrentPublicStatsPerClient)

		err := call(svc, "203.0.113.1")
		assert.True(t, errors.Is(err, ErrTooManyScopedMetadata))

		close(gate.release)
		for i := 0; i < MaxConcurrentPublicStatsPerClient; i++ {
			require.NoError(t, <-done)
		}
		assert.NoError(t, call(svc, "203.0.113.1"), "slots are released after completion")
	})

	t.Run("distinct clients do not block each other", func(t *testing.T) {
		svc, gate := newSvc()
		done := hold(svc, gate, "203.0.113.1", MaxConcurrentPublicStatsPerClient)
		other := hold(svc, gate, "203.0.113.2", 1)

		close(gate.release)
		for i := 0; i < MaxConcurrentPublicStatsPerClient; i++ {
			require.NoError(t, <-done)
		}
		require.NoError(t, <-other)
	})
}
