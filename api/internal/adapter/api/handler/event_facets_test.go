package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

func facetsURL(triggerID uuid.UUID, params url.Values) string {
	return "/triggers/" + triggerID.String() + "/metadata/facets?" + params.Encode()
}

func TestEventHandler_GetMetadataFacets(t *testing.T) {
	newApp := func(t *testing.T) (*testutil.TestApp, *domain.Account, *domain.Trigger) {
		testApp := testutil.NewTestApp()
		eventHandler := setupEventHandler(testApp)

		account := factory.ValidAccount()
		require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

		testApp.SetJWTAuth(account.ID)
		testApp.RegisterRoute(http.MethodGet, "/triggers/:id/metadata/facets",
			testApp.MockAuthRequired(), middleware.RequireScopeForTrigger("stats"), eventHandler.GetMetadataFacets)
		return testApp, account, trigger
	}

	t.Run("returns the facets and forwards the query", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		min, max := 1.0, 9.0
		testApp.EventRepo.FacetResult = &port.FacetResult{
			TotalEvents: 10,
			Present:     8,
			Top:         []port.FacetValue{{Value: json.RawMessage(`"FR"`), Count: 5}},
			Min:         &min,
			Max:         &max,
		}

		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{
			"field":  {"country"},
			"from":   {"now-24h"},
			"filter": {`{"page":"/home"}`},
			"limit":  {"500"},
		})))
		testutil.AssertStatus(t, http.StatusOK, resp)

		var body dto.MetadataFacetsResponse
		testutil.ParseJSONResponse(t, resp, &body)
		assert.Equal(t, int64(10), body.TotalEvents)
		assert.Equal(t, int64(8), body.Present)
		require.Len(t, body.Top, 1)
		assert.JSONEq(t, `"FR"`, string(body.Top[0].Value))
		assert.Equal(t, int64(5), body.Top[0].Count)
		require.NotNil(t, body.Min)
		assert.Equal(t, 1.0, *body.Min)

		q := testApp.EventRepo.LastFacetQuery
		assert.Equal(t, trigger.ID, q.TriggerID)
		assert.Equal(t, "country", q.Field)
		assert.Equal(t, "now-24h", q.From)
		assert.Equal(t, map[string]interface{}{"page": "/home"}, q.Filter)
		assert.Equal(t, 50, q.Limit, "limit is capped at 50")
	})

	for name, tc := range map[string]struct {
		query string
		want  int
	}{
		"absent defaults to 5":   {"", 5},
		"negative defaults to 5": {"-3", 5},
		"100 is capped to 50":    {"100", 50},
		"50 is kept":             {"50", 50},
		"0 skips the top values": {"0", 0},
		"in-range value is kept": {"12", 12},
	} {
		t.Run("limit "+name, func(t *testing.T) {
			testApp, _, trigger := newApp(t)
			params := url.Values{"field": {"country"}}
			if tc.query != "" {
				params.Set("limit", tc.query)
			}
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, params)))
			testutil.AssertStatus(t, http.StatusOK, resp)
			assert.Equal(t, tc.want, testApp.EventRepo.LastFacetQuery.Limit)
		})
	}

	invalid := map[string]string{
		"missing field":     "",
		"too long":          strings.Repeat("a", 129),
		"control character": "bad\nfield",
	}
	for name, field := range invalid {
		t.Run("invalid field: "+name, func(t *testing.T) {
			testApp, _, trigger := newApp(t)
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {field}})))
			testutil.AssertStatus(t, http.StatusBadRequest, resp)
			testutil.AssertErrorResponse(t, resp, "invalid_request")
		})
	}

	t.Run("reserved field outside the schema is refused", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		testApp.EventRepo.MetadataSchema = []port.MetadataField{{Key: "page", Type: "string"}}
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"_source_ip"}})))
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("reserved field exposed by the schema is allowed", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		testApp.EventRepo.MetadataSchema = []port.MetadataField{{Key: "_geo_country", Type: "string"}}
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"_geo_country"}})))
		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("invalid filter returns 400", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"a"}, "filter": {"nope"}})))
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("invalid time range returns 400", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		testApp.EventRepo.GetFacetsErr = port.ErrInvalidTimeRange
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"a"}, "from": {"garbage"}})))
		testutil.AssertStatus(t, http.StatusBadRequest, resp)
	})

	t.Run("requires the stats scope", func(t *testing.T) {
		testApp, account, trigger := newApp(t)
		testApp.SetAPIKeyAuth(account.ID, []string{"trigger:hit:*"})
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"a"}})))
		testutil.AssertStatus(t, http.StatusForbidden, resp)

		testApp.SetAPIKeyAuth(account.ID, []string{"trigger:stats:*"})
		resp = testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"a"}})))
		testutil.AssertStatus(t, http.StatusOK, resp)
	})

	t.Run("another account's trigger is forbidden", func(t *testing.T) {
		testApp, _, trigger := newApp(t)
		testApp.SetJWTAuth(uuid.New())
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(trigger.ID, url.Values{"field": {"a"}})))
		testutil.AssertStatus(t, http.StatusForbidden, resp)
	})

	t.Run("unknown trigger returns 404", func(t *testing.T) {
		testApp, _, _ := newApp(t)
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest(facetsURL(uuid.New(), url.Values{"field": {"a"}})))
		testutil.AssertStatus(t, http.StatusNotFound, resp)
	})
}
