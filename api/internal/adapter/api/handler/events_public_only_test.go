package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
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

// Public-only access to events: the 30 days an anonymous visitor reads.

func publicOnlyEventRoutes(app *testutil.TestApp, authz *service.AuthorizationService) {
	schema := mock.NewMockScopedMetadataRepository()
	schema.Schema = port.ScopedSchemaResult{Fields: []port.MetadataField{{Key: "page", Type: "string", Present: 3, Distinct: 2}}}
	resolver := service.NewScopeResolver(app.TriggerRepo, app.TriggerAccessRepo, app.TenantMemberRepo, nil)
	events := service.NewEventService(nil, app.TriggerRepo, app.AccountRepo, app.EventRepo, nil).
		WithAuthorizationService(authz).WithScopeResolver(resolver)
	h := handler.NewEventHandler(events)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events", h.GetEvents)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events/export", h.ExportEvents)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/metadata", h.GetMetadataSchema)
	app.RegisterProtectedRoute(http.MethodGet, "/events", h.ListEvents)
	app.RegisterProtectedRoute(http.MethodGet, "/events/schema", handler.NewScopedMetadataHandler(
		service.NewScopedMetadataService(resolver, schema)).GetScopedSchema)
}

// arrangedEvents signs the viewer of tc in on a fresh app with one seeded event.
func arrangedEvents(t *testing.T, tc viewerCase) (*testutil.TestApp, *domain.Trigger) {
	t.Helper()
	app := testutil.NewTestApp()
	trigger := tc.arrange(t, app, uuid.New())
	seedEventResult(app.EventRepo, trigger.ID)
	publicOnlyEventRoutes(app, testAuthz(app))
	return app, trigger
}

func getBody(t *testing.T, app *testutil.TestApp, path string, params url.Values) (int, string) {
	t.Helper()
	resp := app.PerformRequestNoError(testutil.NewGetRequest(path + "?" + params.Encode()))
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

func eventsCount(t *testing.T, body string) int {
	t.Helper()
	var list dto.EventsListResponse
	require.NoError(t, json.Unmarshal([]byte(body), &list))
	return len(list.Events)
}

func ago(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339Nano) }

const day = 24 * time.Hour

func TestEventHandler_GetEvents_PublicOnlyBound(t *testing.T) {
	for _, tc := range viewerCases() {
		t.Run(tc.name, func(t *testing.T) {
			app, trigger := arrangedEvents(t, tc)
			path := "/triggers/" + trigger.ID.String() + "/events"

			t.Run("old from", func(t *testing.T) {
				status, _ := getBody(t, app, path, url.Values{"from": {"now-365d"}})
				require.Equal(t, http.StatusOK, status)
				if tc.privileged {
					assert.Equal(t, "now-365d", app.EventRepo.LastEventsQuery.From)
				} else {
					assertAtPublicBound(t, parseQueryTime(t, app.EventRepo.LastEventsQuery.From))
				}
			})

			t.Run("default window", func(t *testing.T) {
				status, _ := getBody(t, app, path, url.Values{})
				require.Equal(t, http.StatusOK, status)
				assert.Equal(t, "now-1h", app.EventRepo.LastEventsQuery.From)
			})

			for _, sort := range []string{"asc", "desc"} {
				t.Run("old cursor "+sort, func(t *testing.T) {
					id := int64(1)
					old := domain.EventCursor{Time: time.Now().Add(-90 * day), ID: &id}
					status, _ := getBody(t, app, path, url.Values{"from": {"now-365d"}, "sort": {sort}, "cursor": {old.String()}})
					require.Equal(t, http.StatusOK, status)
					query := app.EventRepo.LastEventsQuery
					require.NotNil(t, query.Cursor)
					switch {
					case tc.privileged:
						assert.WithinDuration(t, old.Time, query.Cursor.Time, time.Second)
					case sort == "asc":
						// The repository starts the window at an ascending cursor.
						assertAtPublicBound(t, query.Cursor.Time)
					default:
						// Descending, the cursor ends the window: from stays the bound.
						assertAtPublicBound(t, parseQueryTime(t, query.From))
					}
				})
			}

			t.Run("window older than the bound", func(t *testing.T) {
				app.EventRepo.LastEventsQuery = port.EventsQuery{}
				status, body := getBody(t, app, path, url.Values{"from": {ago(90 * day)}, "to": {ago(60 * day)}})
				require.Equal(t, http.StatusOK, status)
				if tc.privileged {
					assert.Equal(t, 1, eventsCount(t, body))
				} else {
					assert.Equal(t, 0, eventsCount(t, body))
					assert.Empty(t, app.EventRepo.LastEventsQuery.From, "no query for an empty window")
				}
			})

			if !tc.privileged {
				t.Run("unreadable range", func(t *testing.T) {
					status, _ := getBody(t, app, path, url.Values{"from": {"yesterday"}})
					assert.Equal(t, http.StatusBadRequest, status)
				})
			}
		})
	}
}

func TestEventHandler_ExportEvents_PublicOnlyBound(t *testing.T) {
	for _, tc := range viewerCases() {
		t.Run(tc.name, func(t *testing.T) {
			app, trigger := arrangedEvents(t, tc)
			path := "/triggers/" + trigger.ID.String() + "/events/export"

			status, _ := getBody(t, app, path, url.Values{"from": {ago(45 * day)}, "to": {ago(20 * day)}})
			require.Equal(t, http.StatusOK, status)
			from := parseQueryTime(t, app.EventRepo.LastEventsQuery.From)
			if tc.privileged {
				assert.WithinDuration(t, time.Now().Add(-45*day), from, 5*time.Second)
			} else {
				assertAtPublicBound(t, from)
			}

			app.EventRepo.LastEventsQuery = port.EventsQuery{}
			status, body := getBody(t, app, path, url.Values{"from": {ago(60 * day)}, "to": {ago(40 * day)}})
			require.Equal(t, http.StatusOK, status)
			rows := strings.Count(strings.TrimSpace(body), "\n")
			if tc.privileged {
				assert.Equal(t, 1, rows)
			} else {
				assert.Equal(t, 0, rows, "header only")
				assert.Empty(t, app.EventRepo.LastEventsQuery.From, "no query for an empty window")
			}
		})
	}
}

func TestEventHandler_Metadata_PublicOnlyHasNoFieldStats(t *testing.T) {
	for _, tc := range viewerCases() {
		t.Run(tc.name, func(t *testing.T) {
			app, trigger := arrangedEvents(t, tc)
			app.EventRepo.MetadataSchema = []port.MetadataField{{Key: "page", Type: "string", Present: 3, Distinct: 2}}

			for _, path := range []string{"/triggers/" + trigger.ID.String() + "/metadata", "/events/schema"} {
				status, body := getBody(t, app, path, url.Values{"trigger_ids": {trigger.ID.String()}})
				require.Equal(t, http.StatusOK, status, path)
				assert.Contains(t, body, `"page"`, path)
				if tc.privileged {
					assert.Contains(t, body, `"field_stats"`, path)
				} else {
					assert.NotContains(t, body, `"field_stats"`, path)
				}
			}
		})
	}
}

// A lookup failing after the access check passed bounds the read.
func TestEventHandler_GetEvents_FailedRightsLookupBounds(t *testing.T) {
	app := testutil.NewTestApp()
	viewer := uuid.New()
	trigger := publicTriggerOf(t, app, uuid.New())
	grantOn(t, app, trigger, viewer, domain.PermissionStats)
	app.SetJWTAuth(viewer)
	seedEventResult(app.EventRepo, trigger.ID)
	flaky := &flakyAccessRepo{MockTriggerAccessRepository: app.TriggerAccessRepo, ok: 1}
	publicOnlyEventRoutes(app, service.NewAuthorizationService(app.TriggerRepo, flaky))

	status, _ := getBody(t, app, "/triggers/"+trigger.ID.String()+"/events", url.Values{"from": {"now-365d"}})

	require.Equal(t, http.StatusOK, status)
	assertAtPublicBound(t, parseQueryTime(t, app.EventRepo.LastEventsQuery.From))
}

// A key does not use its account's grants to reach a trigger, but the account is
// still a grantee: no bound.
func TestEventHandler_ListEvents_APIKeyOfAGranteeIsNotBounded(t *testing.T) {
	app := testutil.NewTestApp()
	viewer := uuid.New()
	trigger := publicTriggerOf(t, app, uuid.New())
	grantOn(t, app, trigger, viewer, domain.PermissionStats)
	app.SetAPIKeyAuth(viewer, readScopes(trigger.ID))
	publicOnlyEventRoutes(app, testAuthz(app))

	status, _ := getBody(t, app, "/events", url.Values{"trigger_ids": {trigger.ID.String()}})

	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, []uuid.UUID{trigger.ID}, app.EventRepo.LastEventsQuery.TriggerIDs)
	assert.Empty(t, app.EventRepo.LastEventsQuery.BoundedTriggerIDs)
}

func TestEventHandler_ListEvents_BoundsPublicOnlyTriggersAlone(t *testing.T) {
	for _, apiKey := range []bool{false, true} {
		t.Run(map[bool]string{false: "JWT", true: "API key"}[apiKey], func(t *testing.T) {
			app := testutil.NewTestApp()
			viewer := uuid.New()
			mine := factory.ValidTrigger(viewer)
			require.NoError(t, app.TriggerRepo.Create(context.Background(), mine))
			theirs := publicTriggerOf(t, app, uuid.New())
			app.SetJWTAuth(viewer)
			if apiKey {
				app.SetAPIKeyAuth(viewer, []string{"trigger:stats:*"})
			}
			publicOnlyEventRoutes(app, testAuthz(app))

			status, _ := getBody(t, app, "/events", url.Values{
				"trigger_ids": {mine.ID.String() + "," + theirs.ID.String()},
				"from":        {ago(80 * day)}, "to": {ago(60 * day)},
			})

			require.Equal(t, http.StatusOK, status)
			query := app.EventRepo.LastEventsQuery
			assert.ElementsMatch(t, []uuid.UUID{mine.ID, theirs.ID}, query.TriggerIDs)
			assert.Equal(t, []uuid.UUID{theirs.ID}, query.BoundedTriggerIDs)
			assertAtPublicBound(t, query.BoundedSince)
			assert.WithinDuration(t, time.Now().Add(-80*day), parseQueryTime(t, query.From), 5*time.Second,
				"the caller's own triggers keep the window")
		})
	}
}

// An empty export must still give its slot back.
func TestEventService_EmptyExportReleasesItsSlot(t *testing.T) {
	app := testutil.NewTestApp()
	trigger := publicTriggerOf(t, app, uuid.New())
	viewer := uuid.New()
	events := service.NewEventService(nil, app.TriggerRepo, app.AccountRepo, app.EventRepo, nil).
		WithAuthorizationService(testAuthz(app))

	for range 10 {
		export, err := events.PrepareEventsExport(context.Background(), viewer, trigger.ID, ago(60*day), ago(40*day), nil)
		require.NoError(t, err)
		require.NoError(t, export.Stream(context.Background(), func(*domain.Event) error { return nil }))
	}
}
