package handler_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// GET /events/breakdown (BEC-229): the exact figures behind the group panes, with
// the scope contract of GET /events and the public-only metadata rule.

func (e *scopedMetaEnv) breakdown(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/events/breakdown?" + query))
}

func readBreakdown(t *testing.T, resp *http.Response) dto.ScopedBreakdownResponse {
	t.Helper()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var body dto.ScopedBreakdownResponse
	require.NoError(t, json.Unmarshal(raw, &body))
	return body
}

func TestScopedMetadataHandler_BreakdownReadsTheWholeScopeInOneQuery(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	a, b := env.trigger(t, env.me), env.trigger(t, env.me)
	foreign := env.trigger(t, uuid.New())
	env.repo.Breakdown = port.ScopedBreakdownResult{
		Buckets: []port.BreakdownBucket{{Key: "/home", Count: 7}},
		Total:   9,
	}

	body := readBreakdown(t, env.breakdown("trigger_ids="+a.ID.String()+","+b.ID.String()+","+foreign.ID.String()+"&dimension=page&limit=5"))

	assert.Equal(t, 1, env.repo.BreakdownCalls, "one query, whatever the number of triggers")
	assert.ElementsMatch(t, []uuid.UUID{a.ID, b.ID}, env.repo.LastBreakdownQuery.TriggerIDs)
	assert.Equal(t, []uuid.UUID{foreign.ID}, body.SkippedTriggerIDs, "the unauthorised trigger is skipped and reported")
	assert.Equal(t, int64(9), body.Total)
	require.Len(t, body.Buckets, 1)
	assert.Equal(t, "/home", body.Buckets[0].Key)
	assert.Equal(t, 5, env.repo.LastBreakdownQuery.Limit)
	assert.Equal(t, "UTC", env.repo.LastBreakdownQuery.Timezone)
}

func TestScopedMetadataHandler_BreakdownParameters(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	mine := env.trigger(t, env.me)
	scope := "trigger_ids=" + mine.ID.String()

	for name, tc := range map[string]struct {
		query string
		code  int
	}{
		"dimension is required": {scope, http.StatusBadRequest},
		"hour with a timezone":  {scope + "&dimension=hour&tz=Europe/Paris", http.StatusOK},
		"unknown timezone":      {scope + "&dimension=hour&tz=Nowhere/Land", http.StatusBadRequest},
		"inverted range":        {scope + "&dimension=page&from=now&to=now-1h", http.StatusBadRequest},
		"no scope":              {"dimension=page", http.StatusBadRequest},
		"cross":                 {scope + "&dimension=weekday&cross=hour", http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.breakdown(tc.query))
		})
	}
	t.Run("limit above the max is capped", func(t *testing.T) {
		testutil.AssertStatus(t, http.StatusOK, env.breakdown(scope+"&dimension=page&limit=9999"))
		assert.Equal(t, 50, env.repo.LastBreakdownQuery.Limit)
	})

	t.Run("@country reads the geo key", func(t *testing.T) {
		env.repo.Schema = port.ScopedSchemaResult{Fields: []port.MetadataField{{Key: "_geo_country", Type: "string"}}}
		testutil.AssertStatus(t, http.StatusOK, env.breakdown(scope+"&dimension="+url.QueryEscape("@country")))
		assert.Equal(t, "_geo_country", env.repo.LastBreakdownQuery.Dimension)
	})
}

// BEC-220/223: a scope holding a trigger read through its public visibility alone
// exposes no server-generated key, not even through a breakdown.
func TestScopedMetadataHandler_BreakdownPublicOnlyTriggerHidesSystemKeys(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	pub := env.publicTrigger(t, uuid.New())
	mine := env.trigger(t, env.me)
	both := "trigger_ids=" + pub.ID.String() + "," + mine.ID.String()
	sysFilter := url.QueryEscape(`{"_source_ip":"203.0.113.7"}`)
	before := env.repo.BreakdownCalls

	for name, q := range map[string]string{
		"_ dimension":           "trigger_ids=" + pub.ID.String() + "&dimension=_source_ip",
		"_ dimension, mixed":    both + "&dimension=_geo_country",
		"@country":              both + "&dimension=" + url.QueryEscape("@country"),
		"_ cross":               both + "&dimension=hour&cross=_user_agent",
		"_ filter":              both + "&dimension=page&filter=" + sysFilter,
		"@country as the cross": both + "&dimension=page&cross=" + url.QueryEscape("@country"),
	} {
		t.Run(name, func(t *testing.T) {
			testutil.AssertStatus(t, http.StatusBadRequest, env.breakdown(q))
		})
	}
	assert.Equal(t, before, env.repo.BreakdownCalls, "refused before any query")

	testutil.AssertStatus(t, http.StatusOK, env.breakdown(both+"&dimension=page"))
	testutil.AssertStatus(t, http.StatusOK, env.breakdown("trigger_ids="+mine.ID.String()+"&dimension=_source_ip&filter="+sysFilter))
}

func TestScopedMetadataHandler_BreakdownAnonymousAndFailures(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	env.trigger(t, env.me)
	env.repo.Err = io.ErrUnexpectedEOF
	testutil.AssertStatus(t, http.StatusInternalServerError, env.breakdown("scope=all&dimension=page"))
}

// BEC-312: measure=sum:<key> reaches the repository as a bound key, and a bad
// measure is a 400 with a message before any query.
func TestScopedMetadataHandler_BreakdownMeasure(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	mine := env.trigger(t, env.me)
	scope := "trigger_ids=" + mine.ID.String() + "&dimension=ticket"

	t.Run("default is a count", func(t *testing.T) {
		body := readBreakdown(t, env.breakdown(scope))
		assert.Empty(t, env.repo.LastBreakdownQuery.SumKey)
		assert.Equal(t, "count", body.Measure)
		assert.Nil(t, body.TotalValue)
	})

	t.Run("sum of a key", func(t *testing.T) {
		v, tv := 12.5, 30.0
		env.repo.Breakdown = port.ScopedBreakdownResult{
			Buckets:    []port.BreakdownBucket{{Key: "BEC-1", Count: 4, Value: &v}},
			Total:      4,
			TotalValue: &tv,
		}
		body := readBreakdown(t, env.breakdown(scope+"&measure="+url.QueryEscape("sum:cost_usd")))
		assert.Equal(t, "cost_usd", env.repo.LastBreakdownQuery.SumKey)
		assert.Equal(t, "sum:cost_usd", body.Measure)
		require.NotNil(t, body.TotalValue)
		assert.Equal(t, 30.0, *body.TotalValue)
		require.Len(t, body.Buckets, 1)
		require.NotNil(t, body.Buckets[0].Value)
		assert.Equal(t, 12.5, *body.Buckets[0].Value)
		assert.Equal(t, int64(4), body.Buckets[0].Count)
	})

	t.Run("invalid measures are refused before any query", func(t *testing.T) {
		before := env.repo.BreakdownCalls
		for name, measure := range map[string]string{
			"empty key":     "sum:",
			"unknown":       "avg:cost_usd",
			"injection":     "sum:x') OR 1=1; --" + strings.Repeat("a", service.MaxFacetFieldLength),
			"too long":      "sum:" + strings.Repeat("k", service.MaxFacetFieldLength+1),
			"control char":  "sum:a\nb",
			"count and key": "count:cost_usd",
		} {
			t.Run(name, func(t *testing.T) {
				resp := env.breakdown(scope + "&measure=" + url.QueryEscape(measure))
				testutil.AssertStatus(t, http.StatusBadRequest, resp)
				raw, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				var body dto.ErrorResponse
				require.NoError(t, json.Unmarshal(raw, &body))
				assert.NotEmpty(t, body.Message)
			})
		}
		assert.Equal(t, before, env.repo.BreakdownCalls)
	})

	t.Run("a _ key is refused on a public trigger of someone else", func(t *testing.T) {
		pub := env.publicTrigger(t, uuid.New())
		testutil.AssertStatus(t, http.StatusBadRequest,
			env.breakdown("trigger_ids="+pub.ID.String()+"&dimension=page&measure="+url.QueryEscape("sum:_geo_lat")))
		testutil.AssertStatus(t, http.StatusOK,
			env.breakdown("trigger_ids="+pub.ID.String()+"&dimension=page&measure="+url.QueryEscape("sum:cost_usd")))
	})
}
