package handler_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// OST-429: an anonymous visitor reads the last 30 days of events, not the whole history.

func getPublicEvents(t *testing.T, params url.Values) (dto.EventsListResponse, port.EventsQuery) {
	t.Helper()
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)
	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	seedEventResult(testApp.EventRepo, trigger.ID)
	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/events", eventHandler.GetEventsPublic)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest(
		"/public/triggers/" + trigger.ID.String() + "/events?" + params.Encode()))
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.EventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	return body, testApp.EventRepo.LastEventsQuery
}

func assertAtPublicBound(t *testing.T, got time.Time) {
	t.Helper()
	assert.WithinDuration(t, time.Now().Add(-service.MaxScopedMetadataLookback), got, 5*time.Second)
}

func parseQueryTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	require.NoError(t, err, "from must be an absolute time")
	return parsed
}

func TestEventHandler_GetEventsPublic_FromMovedToBound(t *testing.T) {
	cases := map[string]url.Values{
		"older absolute": {"from": {"2020-01-01T00:00:00Z"}},
		"older relative": {"from": {"now-365d"}},
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			_, query := getPublicEvents(t, params)
			assertAtPublicBound(t, parseQueryTime(t, query.From))
		})
	}
}

func TestEventHandler_GetEventsPublic_AbsentFromIsLastHour(t *testing.T) {
	_, query := getPublicEvents(t, url.Values{})
	assert.Equal(t, "now-1h", query.From)
}

func TestEventHandler_GetEventsPublic_FromInsideBoundUntouched(t *testing.T) {
	absolute := time.Now().Add(-10 * 24 * time.Hour).UTC().Format(time.RFC3339)
	for _, from := range []string{"now-1h", "now-7d", absolute} {
		t.Run(from, func(t *testing.T) {
			_, query := getPublicEvents(t, url.Values{"from": {from}})
			assert.Equal(t, from, query.From)
		})
	}
}

func TestEventHandler_GetEventsPublic_WindowOlderThanBoundIsEmpty(t *testing.T) {
	cases := map[string]url.Values{
		"from and to": {"from": {"2020-01-01T00:00:00Z"}, "to": {"2020-02-01T00:00:00Z"}},
		"to only":     {"to": {"now-60d"}},
		"ascending with cursor": {
			"to": {"now-60d"}, "sort": {"asc"}, "cursor": {"2020-01-01T00:00:00Z|1"},
		},
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			body, query := getPublicEvents(t, params)
			assert.NotNil(t, body.Events)
			assert.Empty(t, body.Events)
			assert.False(t, body.HasMore)
			assert.Nil(t, body.NextCursor)
			assert.Equal(t, port.EventsQuery{}, query, "the repository is not read")
		})
	}
}

// An ascending cursor becomes the start of the window in the repository.
func TestEventHandler_GetEventsPublic_AscendingCursorBounded(t *testing.T) {
	for name, cursor := range map[string]string{
		"keyset": "2020-01-01T00:00:00Z|42",
		"legacy": "2020-01-01T00:00:00Z",
	} {
		t.Run(name, func(t *testing.T) {
			_, query := getPublicEvents(t, url.Values{"sort": {"asc"}, "cursor": {cursor}})
			require.NotNil(t, query.Cursor)
			assertAtPublicBound(t, query.Cursor.Time)
			require.NotNil(t, query.Cursor.ID)
			assert.Zero(t, *query.Cursor.ID)
		})
	}
}

func TestEventHandler_GetEventsPublic_CursorInsideBoundUntouched(t *testing.T) {
	id := int64(42)
	cursor := domain.EventCursor{Time: time.Now().Add(-time.Hour).UTC().Truncate(time.Second), ID: &id}
	for _, sort := range []string{"asc", "desc"} {
		t.Run(sort, func(t *testing.T) {
			_, query := getPublicEvents(t, url.Values{"sort": {sort}, "cursor": {cursor.String()}})
			require.NotNil(t, query.Cursor)
			assert.Equal(t, cursor, *query.Cursor)
		})
	}
}

func TestEventHandler_GetEventsPublic_InvalidFrom(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)
	trigger := factory.PublicTrigger(uuid.New())
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/events", eventHandler.GetEventsPublic)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest(
		"/public/triggers/" + trigger.ID.String() + "/events?from=yesterday"))
	testutil.AssertStatus(t, http.StatusBadRequest, resp)
}

func TestEventHandler_GetEvents_NotBounded(t *testing.T) {
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)
	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/events", eventHandler.GetEvents)

	params := url.Values{
		"from": {"2020-01-01T00:00:00Z"}, "to": {"2020-02-01T00:00:00Z"},
		"sort": {"asc"}, "cursor": {"2020-01-02T00:00:00Z|42"},
	}
	resp := testApp.PerformRequestNoError(testutil.NewGetRequest(
		"/triggers/" + trigger.ID.String() + "/events?" + params.Encode()))
	testutil.AssertStatus(t, http.StatusOK, resp)

	query := testApp.EventRepo.LastEventsQuery
	assert.Equal(t, "2020-01-01T00:00:00Z", query.From)
	assert.Equal(t, "2020-02-01T00:00:00Z", query.To)
	require.NotNil(t, query.Cursor)
	assert.Equal(t, time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC), query.Cursor.Time)
}
