package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// Public-only access to facets and breakdown: the same 30 days as events.

func publicOnlyAggregateRoutes(app *testutil.TestApp, authz *service.AuthorizationService, accesses port.TriggerAccessRepository) *mock.MockScopedMetadataRepository {
	repo := mock.NewMockScopedMetadataRepository()
	resolver := service.NewScopeResolver(app.TriggerRepo, accesses, app.TenantMemberRepo, nil)
	events := service.NewEventService(nil, app.TriggerRepo, app.AccountRepo, app.EventRepo, nil).
		WithAuthorizationService(authz).WithScopeResolver(resolver)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/metadata/facets", handler.NewEventHandler(events).GetMetadataFacets)
	scoped := handler.NewScopedMetadataHandler(service.NewScopedMetadataService(resolver, repo))
	app.RegisterProtectedRoute(http.MethodGet, "/events/facets", scoped.GetScopedFacets)
	app.RegisterProtectedRoute(http.MethodGet, "/events/breakdown", scoped.GetScopedBreakdown)
	return repo
}

// aggregateRead is one of the three aggregate routes bounded in age.
type aggregateRead struct {
	name string
	path func(id uuid.UUID) string
	// query returns the from and bound of the last repository query, ran false
	// when there was none since the last call.
	query func(t *testing.T, app *testutil.TestApp, repo *mock.MockScopedMetadataRepository) (from string, bounded []uuid.UUID, ran bool)
}

func aggregateReads() []aggregateRead {
	return []aggregateRead{
		{
			name: "trigger facets",
			path: func(id uuid.UUID) string { return "/triggers/" + id.String() + "/metadata/facets" },
			query: func(_ *testing.T, app *testutil.TestApp, _ *mock.MockScopedMetadataRepository) (string, []uuid.UUID, bool) {
				q := app.EventRepo.LastFacetQuery
				app.EventRepo.LastFacetQuery = port.FacetQuery{}
				return q.From, nil, q.From != ""
			},
		},
		{
			name: "scoped facets",
			path: func(uuid.UUID) string { return "/events/facets" },
			query: func(_ *testing.T, _ *testutil.TestApp, repo *mock.MockScopedMetadataRepository) (string, []uuid.UUID, bool) {
				q := repo.LastFacetQuery
				repo.LastFacetQuery = port.ScopedFacetQuery{}
				return q.From, q.BoundedTriggerIDs, q.From != ""
			},
		},
		{
			name: "breakdown",
			path: func(uuid.UUID) string { return "/events/breakdown" },
			query: func(_ *testing.T, _ *testutil.TestApp, repo *mock.MockScopedMetadataRepository) (string, []uuid.UUID, bool) {
				q := repo.LastBreakdownQuery
				repo.LastBreakdownQuery = port.ScopedBreakdownQuery{}
				return q.From, q.BoundedTriggerIDs, q.From != ""
			},
		},
	}
}

func aggregateParams(ids string, from, to string) url.Values {
	return url.Values{"trigger_ids": {ids}, "field": {"page"}, "dimension": {"page"}, "from": {from}, "to": {to}}
}

func TestEventHandler_Aggregates_PublicOnlyBound(t *testing.T) {
	for _, tc := range viewerCases() {
		for _, read := range aggregateReads() {
			t.Run(tc.name+"/"+read.name, func(t *testing.T) {
				app := testutil.NewTestApp()
				trigger := tc.arrange(t, app, uuid.New())
				repo := publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)
				path, id := read.path(trigger.ID), trigger.ID.String()

				status, _ := getBody(t, app, path, aggregateParams(id, ago(45*day), ago(20*day)))
				require.Equal(t, http.StatusOK, status)
				from, bounded, ran := read.query(t, app, repo)
				require.True(t, ran)
				assert.Empty(t, bounded, "every trigger bounded: the window says it all")
				if tc.privileged {
					assert.WithinDuration(t, time.Now().Add(-45*day), parseQueryTime(t, from), 5*time.Second)
				} else {
					assertAtPublicBound(t, parseQueryTime(t, from))
				}

				status, body := getBody(t, app, path, aggregateParams(id, ago(90*day), ago(60*day)))
				require.Equal(t, http.StatusOK, status, body)
				_, _, ran = read.query(t, app, repo)
				assert.Equal(t, tc.privileged, ran, "no query for an empty window")
				if !tc.privileged {
					var out map[string]any
					require.NoError(t, json.Unmarshal([]byte(body), &out))
				}
			})
		}
	}
}

// A lookup failing after the access check passed bounds the read.
func TestEventHandler_Facets_FailedRightsLookupBounds(t *testing.T) {
	app := testutil.NewTestApp()
	viewer := uuid.New()
	trigger := publicTriggerOf(t, app, uuid.New())
	grantOn(t, app, trigger, viewer, domain.PermissionStats)
	app.SetJWTAuth(viewer)
	flaky := &flakyAccessRepo{MockTriggerAccessRepository: app.TriggerAccessRepo, ok: 1}
	publicOnlyAggregateRoutes(app, service.NewAuthorizationService(app.TriggerRepo, flaky), app.TriggerAccessRepo)

	status, _ := getBody(t, app, "/triggers/"+trigger.ID.String()+"/metadata/facets",
		url.Values{"field": {"page"}, "from": {"now-365d"}})

	require.Equal(t, http.StatusOK, status)
	assertAtPublicBound(t, parseQueryTime(t, app.EventRepo.LastFacetQuery.From))
}

// flakyGrantsRepo fails GetBySubject after ok calls: the scope resolves, the
// lookup of the API key account grants does not.
type flakyGrantsRepo struct {
	*mock.MockTriggerAccessRepository
	ok int
}

func (r *flakyGrantsRepo) GetBySubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]*domain.TriggerAccess, error) {
	if r.ok == 0 {
		return nil, errors.New("database unavailable")
	}
	r.ok--
	return r.MockTriggerAccessRepository.GetBySubject(ctx, subjectType, subjectID)
}

// The grants of an API key's account cannot be read: its public triggers are bounded.
func TestScopedAggregates_FailedGrantLookupBoundsAPIKey(t *testing.T) {
	app := testutil.NewTestApp()
	viewer := uuid.New()
	trigger := publicTriggerOf(t, app, uuid.New())
	grantOn(t, app, trigger, viewer, domain.PermissionStats)
	app.SetAPIKeyAuth(viewer, readScopes(trigger.ID))
	flaky := &flakyGrantsRepo{MockTriggerAccessRepository: app.TriggerAccessRepo}
	repo := publicOnlyAggregateRoutes(app, testAuthz(app), flaky)

	for _, path := range []string{"/events/facets", "/events/breakdown"} {
		flaky.ok = 1
		status, body := getBody(t, app, path, aggregateParams(trigger.ID.String(), ago(90*day), ago(60*day)))
		require.Equal(t, http.StatusOK, status, body)
	}
	assert.Zero(t, repo.FacetCalls)
	assert.Zero(t, repo.BreakdownCalls)
}

func TestScopedAggregates_MixedScopeBoundsPublicOnlyTriggersAlone(t *testing.T) {
	for _, apiKey := range []bool{false, true} {
		for _, read := range aggregateReads()[1:] {
			t.Run(map[bool]string{false: "JWT", true: "API key"}[apiKey]+"/"+read.name, func(t *testing.T) {
				app := testutil.NewTestApp()
				viewer := uuid.New()
				mine := factory.ValidTrigger(viewer)
				require.NoError(t, app.TriggerRepo.Create(t.Context(), mine))
				theirs := publicTriggerOf(t, app, uuid.New())
				app.SetJWTAuth(viewer)
				if apiKey {
					app.SetAPIKeyAuth(viewer, []string{"trigger:stats:*"})
				}
				repo := publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)

				status, _ := getBody(t, app, read.path(uuid.Nil),
					aggregateParams(mine.ID.String()+","+theirs.ID.String(), ago(80*day), ago(60*day)))

				require.Equal(t, http.StatusOK, status)
				since := repo.LastFacetQuery.BoundedSince
				if read.name == "breakdown" {
					since = repo.LastBreakdownQuery.BoundedSince
				}
				from, bounded, ran := read.query(t, app, repo)
				require.True(t, ran)
				assert.Equal(t, []uuid.UUID{theirs.ID}, bounded)
				assertAtPublicBound(t, since)
				assert.WithinDuration(t, time.Now().Add(-80*day), parseQueryTime(t, from), 5*time.Second,
					"the caller's own triggers keep the window")
			})
		}
	}
}

// Every trigger of GET /events bounded: the window itself is raised.
func TestEventHandler_ListEvents_AllPublicOnlyRaisesFrom(t *testing.T) {
	app := testutil.NewTestApp()
	trigger := publicTriggerOf(t, app, uuid.New())
	app.SetJWTAuth(uuid.New())
	seedEventResult(app.EventRepo, trigger.ID)
	publicOnlyEventRoutes(app, testAuthz(app))
	id := trigger.ID.String()

	status, _ := getBody(t, app, "/events", url.Values{"trigger_ids": {id}, "from": {ago(45 * day)}, "to": {ago(20 * day)}})
	require.Equal(t, http.StatusOK, status)
	assertAtPublicBound(t, parseQueryTime(t, app.EventRepo.LastEventsQuery.From))

	app.EventRepo.LastEventsQuery = port.EventsQuery{}
	status, body := getBody(t, app, "/events", url.Values{"trigger_ids": {id}, "from": {ago(90 * day)}, "to": {ago(60 * day)}})
	require.Equal(t, http.StatusOK, status)
	var list dto.EventsListResponse
	require.NoError(t, json.Unmarshal([]byte(body), &list))
	assert.Empty(t, list.Events)
	assert.Empty(t, app.EventRepo.LastEventsQuery.From, "no query for an empty window")
}

// mixedScope arranges a viewer's own trigger and someone else's public one.
func mixedScope(t *testing.T, apiKey bool) (app *testutil.TestApp, viewer uuid.UUID, mine, theirs *domain.Trigger) {
	t.Helper()
	app = testutil.NewTestApp()
	viewer = uuid.New()
	mine = factory.ValidTrigger(viewer)
	require.NoError(t, app.TriggerRepo.Create(t.Context(), mine))
	theirs = publicTriggerOf(t, app, uuid.New())
	app.SetJWTAuth(viewer)
	if apiKey {
		app.SetAPIKeyAuth(viewer, []string{"trigger:stats:*"})
	}
	return app, viewer, mine, theirs
}

// A window newer than the bound needs no row condition, which would turn off the
// hourly aggregate.
func TestScopedAggregates_MixedRecentWindowIsNotBounded(t *testing.T) {
	for _, apiKey := range []bool{false, true} {
		for _, read := range aggregateReads()[1:] {
			t.Run(map[bool]string{false: "JWT", true: "API key"}[apiKey]+"/"+read.name, func(t *testing.T) {
				app, _, mine, theirs := mixedScope(t, apiKey)
				repo := publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)

				status, _ := getBody(t, app, read.path(uuid.Nil),
					aggregateParams(mine.ID.String()+","+theirs.ID.String(), ago(7*day), ago(0)))

				require.Equal(t, http.StatusOK, status)
				from, bounded, ran := read.query(t, app, repo)
				require.True(t, ran)
				assert.Empty(t, bounded)
				assert.WithinDuration(t, time.Now().Add(-7*day), parseQueryTime(t, from), 5*time.Second)
			})
		}
	}
}

// An absent from never lifts the bound (the HTTP handlers default it, so this
// calls the service).
func TestScopedAggregates_MixedAbsentFromStaysBounded(t *testing.T) {
	app, viewer, mine, theirs := mixedScope(t, false)
	repo := mock.NewMockScopedMetadataRepository()
	scoped := service.NewScopedMetadataService(
		service.NewScopeResolver(app.TriggerRepo, app.TriggerAccessRepo, app.TenantMemberRepo, nil), repo)
	subject := &service.AuthSubject{Type: "account", AccountID: viewer}
	spec := service.ScopeSpec{TriggerIDs: []uuid.UUID{mine.ID, theirs.ID}}

	_, err := scoped.GetScopedFacets(t.Context(), subject, spec, "page", "", "", nil, nil)
	require.NoError(t, err)
	_, err = scoped.GetScopedBreakdown(t.Context(), subject, spec, "page", "", "", "", "", "", nil, nil)
	require.NoError(t, err)

	assert.Equal(t, []uuid.UUID{theirs.ID}, repo.LastFacetQuery.BoundedTriggerIDs)
	assert.Equal(t, []uuid.UUID{theirs.ID}, repo.LastBreakdownQuery.BoundedTriggerIDs)
}

// An empty window answers like a range with no event: a sum is 0, not missing,
// and only without cross.
func TestScopedBreakdown_EmptyWindowSumTotalValue(t *testing.T) {
	app := testutil.NewTestApp()
	trigger := publicTriggerOf(t, app, uuid.New())
	app.SetJWTAuth(uuid.New())
	publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)
	params := aggregateParams(trigger.ID.String(), ago(90*day), ago(60*day))
	params.Set("measure", "sum:cost_usd")

	status, body := getBody(t, app, "/events/breakdown", params)
	require.Equal(t, http.StatusOK, status, body)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	assert.Equal(t, float64(0), out["total_value"], body)

	params.Set("cross", "hour")
	status, body = getBody(t, app, "/events/breakdown", params)
	require.Equal(t, http.StatusOK, status, body)
	assert.NotContains(t, body, "total_value")
}

// The window echoed by an empty answer has the width clamp of a non-empty one.
func TestEventHandler_Facets_EmptyWindowIsClampedTo30Days(t *testing.T) {
	app := testutil.NewTestApp()
	trigger := publicTriggerOf(t, app, uuid.New())
	app.SetJWTAuth(uuid.New())
	publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)

	status, body := getBody(t, app, "/triggers/"+trigger.ID.String()+"/metadata/facets",
		aggregateParams(trigger.ID.String(), ago(120*day), ago(60*day)))

	require.Equal(t, http.StatusOK, status, body)
	var out struct {
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	assert.WithinDuration(t, time.Now().Add(-60*day), out.To, 5*time.Second)
	assert.Equal(t, service.MaxScopedMetadataLookback, out.To.Sub(out.From))
}

// A view of exactly 30 days starts a moment before the bound, which is computed
// after the request: a mixed scope still keeps the hourly aggregate. Older than
// the grace it is bounded, and an all-bounded scope gets the exact bound.
func TestScopedAggregates_ThirtyDayWindow(t *testing.T) {
	for _, read := range aggregateReads()[1:] {
		t.Run(read.name, func(t *testing.T) {
			app, _, mine, theirs := mixedScope(t, false)
			repo := publicOnlyAggregateRoutes(app, testAuthz(app), app.TriggerAccessRepo)
			both := mine.ID.String() + "," + theirs.ID.String()
			call := func(ids, from, to string) (time.Time, []uuid.UUID) {
				status, body := getBody(t, app, read.path(uuid.Nil), aggregateParams(ids, from, to))
				require.Equal(t, http.StatusOK, status, body)
				got, bounded, ran := read.query(t, app, repo)
				require.True(t, ran)
				return parseQueryTime(t, got), bounded
			}

			for _, from := range []string{"now-30d", ago(30*day + 5*time.Second)} {
				_, bounded := call(both, from, "now")
				assert.Empty(t, bounded, from)
			}

			// to is in the past: with to=now the width clamp would raise from first.
			_, bounded := call(both, ago(30*day+2*time.Minute), ago(day))
			assert.Equal(t, []uuid.UUID{theirs.ID}, bounded)

			got, bounded := call(theirs.ID.String(), "now-30d", "now")
			assert.Empty(t, bounded)
			assertAtPublicBound(t, got)
		})
	}
}
