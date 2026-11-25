package handler_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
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

// Multi-trigger metadata schema and facets (BEC-207): same scope contract as
// GET /events (BEC-202) and GET /stats (BEC-203).

type scopedMetaEnv struct {
	app    *testutil.TestApp
	groups *mock.MockGroupRepository
	repo   *mock.MockScopedMetadataRepository
	me     uuid.UUID
}

func newScopedMetaEnv(t *testing.T, repo port.ScopedMetadataRepository) *scopedMetaEnv {
	t.Helper()
	app := testutil.NewTestApp()
	groups := mock.NewMockGroupRepository()
	mockRepo := mock.NewMockScopedMetadataRepository()
	mockRepo.Schema = port.ScopedSchemaResult{
		Fields:        []port.MetadataField{{Key: "_source_ip", Type: "string"}, {Key: "count", Type: "number"}, {Key: "page", Type: "string"}},
		SampledEvents: 42,
	}
	if repo == nil {
		repo = mockRepo
	}
	svc := service.NewScopedMetadataService(
		service.NewScopeResolver(app.TriggerRepo, app.TriggerAccessRepo, app.TenantMemberRepo, groups), repo)
	h := handler.NewScopedMetadataHandler(svc)
	app.RegisterProtectedRoute(http.MethodGet, "/events/schema", h.GetScopedSchema)
	app.RegisterProtectedRoute(http.MethodGet, "/events/facets", h.GetScopedFacets)
	app.RegisterProtectedRoute(http.MethodGet, "/events/breakdown", h.GetScopedBreakdown)

	me := uuid.New()
	app.SetJWTAuth(me)
	return &scopedMetaEnv{app: app, groups: groups, repo: mockRepo, me: me}
}

func (e *scopedMetaEnv) trigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.ValidTrigger(owner)
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedMetaEnv) publicTrigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.NewTriggerBuilder().WithAccountID(owner).WithOwnerID(owner).AsPublic().Build()
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedMetaEnv) schema(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/events/schema?" + query))
}

func (e *scopedMetaEnv) facets(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/events/facets?" + query))
}

func (e *scopedMetaEnv) schemaQueried() []uuid.UUID { return e.repo.LastSchemaQuery.TriggerIDs }
func (e *scopedMetaEnv) facetQueried() []uuid.UUID  { return e.repo.LastFacetQuery.TriggerIDs }

func readSchema(t *testing.T, resp *http.Response) dto.ScopedSchemaResponse {
	t.Helper()
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedSchemaResponse
	testutil.ParseJSONResponse(t, resp, &body)
	return body
}

func readFacets(t *testing.T, resp *http.Response) dto.ScopedFacetsResponse {
	t.Helper()
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedFacetsResponse
	testutil.ParseJSONResponse(t, resp, &body)
	return body
}

func TestScopedMetadataHandler_ScopeAndParameters(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	mine := env.trigger(t, env.me)
	tooMany := strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 51), ",")
	atLimit := strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 50), ",")

	scopes := []struct {
		name  string
		query string
		code  int
	}{
		{"no scope parameter is not scope=all", "", http.StatusBadRequest},
		{"two scopes", "scope=all&owner=personal", http.StatusBadRequest},
		{"empty owner", "owner=", http.StatusBadRequest},
		{"scope other than all", "scope=mine", http.StatusBadRequest},
		{"bad group id", "group_id=x", http.StatusBadRequest},
		{"bad trigger id", "trigger_ids=" + mine.ID.String() + ",nope", http.StatusBadRequest},
		{"too many trigger ids", "trigger_ids=" + tooMany, http.StatusBadRequest},
		{"scope=all", "scope=all", http.StatusOK},
		{"owner personal", "owner=personal", http.StatusOK},
		{"trigger_ids at the limit", "trigger_ids=" + atLimit, http.StatusOK},
	}
	for _, tc := range scopes {
		t.Run("schema "+tc.name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.schema(tc.query))
		})
		t.Run("facets "+tc.name, func(t *testing.T) {
			q := "field=page"
			if tc.query != "" {
				q = tc.query + "&" + q
			}
			testutil.AssertStatus(t, tc.code, env.facets(q))
		})
	}

	facets := []struct {
		name  string
		query string
		code  int
	}{
		{"no field", "scope=all", http.StatusBadRequest},
		{"empty field", "scope=all&field=", http.StatusBadRequest},
		{"field too long", "scope=all&field=" + strings.Repeat("a", service.MaxFacetFieldLength+1), http.StatusBadRequest},
		{"bad filter", "scope=all&field=page&filter=" + url.QueryEscape("{"), http.StatusBadRequest},
		{"bad window", "scope=all&field=page&from=whenever", http.StatusBadRequest},
		{"to before from", "scope=all&field=page&from=now-1h&to=now-2h", http.StatusBadRequest},
		{"limit zero", "scope=all&field=page&limit=0", http.StatusOK},
		{"valid", "scope=all&field=page&filter=" + url.QueryEscape(`{"a":"b"}`), http.StatusOK},
	}
	for _, tc := range facets {
		t.Run("facets "+tc.name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.facets(tc.query))
		})
	}
}

func TestScopedMetadataHandler_AnonymousIs401(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	env.app.ClearAuthContext()
	testutil.AssertStatus(t, http.StatusUnauthorized, env.schema("scope=all"))
	testutil.AssertStatus(t, http.StatusUnauthorized, env.facets("scope=all&field=page"))
}

func TestScopedMetadataHandler_SchemaIsOneQueryOverReadableTriggers(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	a, b := env.trigger(t, env.me), env.trigger(t, env.me)
	theirs := env.trigger(t, uuid.New())
	missing := uuid.New()

	body := readSchema(t, env.schema("trigger_ids="+strings.Join([]string{a.ID.String(), b.ID.String(), theirs.ID.String(), missing.String()}, ",")))

	assert.Equal(t, map[string]string{"_source_ip": "string", "count": "number", "page": "string"}, body.Fields)
	assert.Equal(t, int64(42), body.TotalEventsAnalyzed)
	assert.Equal(t, []uuid.UUID{theirs.ID, missing}, body.SkippedTriggerIDs, "denied and missing look the same")
	assert.False(t, body.Truncated)
	assert.Equal(t, 1, env.repo.SchemaCalls, "one query per call")
	assert.ElementsMatch(t, []uuid.UUID{a.ID, b.ID}, env.schemaQueried(), "third-party data is never queried")

	since, err := time.Parse(time.RFC3339Nano, env.repo.LastSchemaQuery.Since)
	require.NoError(t, err)
	assert.InDelta(t, service.MaxScopedMetadataLookback.Seconds(), time.Since(since).Seconds(), 5, "the sample covers the last 30 days")
}

func TestScopedMetadataHandler_NothingReadableIsAnEmptySchemaWithoutQuery(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	theirs := env.trigger(t, uuid.New())

	schema := readSchema(t, env.schema("trigger_ids="+theirs.ID.String()))
	assert.NotNil(t, schema.Fields)
	assert.Empty(t, schema.Fields)
	assert.Equal(t, []uuid.UUID{theirs.ID}, schema.SkippedTriggerIDs)

	facets := readFacets(t, env.facets("trigger_ids="+theirs.ID.String()+"&field=page"))
	assert.Empty(t, facets.Top)
	assert.NotNil(t, facets.Top)
	assert.Zero(t, facets.TotalEvents)
	assert.Equal(t, []uuid.UUID{theirs.ID}, facets.SkippedTriggerIDs)

	assert.Zero(t, env.repo.SchemaCalls+env.repo.FacetCalls, "no query when nothing is readable")
}

func TestScopedMetadataHandler_FacetsContract(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	mine := env.trigger(t, env.me)
	lo, hi := 1.0, 99.0
	env.repo.Facets = port.FacetResult{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		TotalEvents: 120, Present: 100,
		Top: []port.FacetValue{{Value: []byte(`"FR"`), Count: 60}, {Value: []byte(`7`), Count: 30}},
		Min: &lo, Max: &hi,
	}

	body := readFacets(t, env.facets("scope=all&field=country"))
	assert.Equal(t, "country", body.Field)
	assert.Equal(t, int64(120), body.TotalEvents)
	assert.Equal(t, int64(100), body.Present)
	require.Len(t, body.Top, 2)
	assert.JSONEq(t, `"FR"`, string(body.Top[0].Value))
	assert.Equal(t, int64(60), body.Top[0].Count)
	assert.Equal(t, &lo, body.Min)
	assert.Equal(t, &hi, body.Max)
	assert.Empty(t, body.SkippedTriggerIDs)
	assert.Equal(t, []uuid.UUID{mine.ID}, env.facetQueried())
	assert.Equal(t, 1, env.repo.FacetCalls)

	t.Run("limit", func(t *testing.T) {
		for query, want := range map[string]int{
			"":           service.DefaultFacetLimit,
			"&limit=-3":  service.DefaultFacetLimit,
			"&limit=3":   3,
			"&limit=500": service.MaxFacetLimit,
			"&limit=0":   0,
		} {
			testutil.AssertStatus(t, http.StatusOK, env.facets("scope=all&field=country"+query))
			assert.Equal(t, want, env.repo.LastFacetQuery.Limit, "query %q", query)
		}
	})

	t.Run("window is absolute, default last hour, clamped to 30 days", func(t *testing.T) {
		bounds := func() (time.Time, time.Time) {
			from, err := time.Parse(time.RFC3339Nano, env.repo.LastFacetQuery.From)
			require.NoError(t, err)
			to, err := time.Parse(time.RFC3339Nano, env.repo.LastFacetQuery.To)
			require.NoError(t, err)
			return from, to
		}
		testutil.AssertStatus(t, http.StatusOK, env.facets("scope=all&field=country"))
		from, to := bounds()
		assert.InDelta(t, time.Hour.Seconds(), to.Sub(from).Seconds(), 1)

		testutil.AssertStatus(t, http.StatusOK, env.facets("scope=all&field=country&from=2001-01-01T00:00:00Z"))
		from, to = bounds()
		assert.Equal(t, service.MaxScopedMetadataLookback, to.Sub(from))
	})

	t.Run("filter reaches the repository", func(t *testing.T) {
		testutil.AssertStatus(t, http.StatusOK, env.facets("scope=all&field=country&filter="+url.QueryEscape(`{"page":"/home"}`)))
		assert.Equal(t, map[string]interface{}{"page": "/home"}, env.repo.LastFacetQuery.Filter)
	})
}

func TestScopedMetadataHandler_ScopeAllReadsOnlyWhatTheCallerSees(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	stranger := uuid.New()
	mine := env.trigger(t, env.me)
	env.trigger(t, stranger)
	shared := env.trigger(t, stranger)
	require.NoError(t, env.app.TriggerAccessRepo.Grant(context.Background(),
		factory.ValidTriggerAccess(shared.ID, env.me, stranger, []string{domain.PermissionStats})))

	readSchema(t, env.schema("scope=all"))
	assert.ElementsMatch(t, []uuid.UUID{mine.ID, shared.ID}, env.schemaQueried())
	readFacets(t, env.facets("scope=all&field=page"))
	assert.ElementsMatch(t, []uuid.UUID{mine.ID, shared.ID}, env.facetQueried())
}

func TestScopedMetadataHandler_InaccessibleScopeIs404(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	strangerGroup := domain.NewGroup(uuid.New(), "theirs", "#ffffff", "i")
	require.NoError(t, env.groups.Create(context.Background(), strangerGroup))

	for name, query := range map[string]string{
		"third-party group":        "group_id=" + strangerGroup.ID.String(),
		"nonexistent group":        "group_id=" + uuid.NewString(),
		"organization I am not in": "owner=tenant:" + uuid.NewString(),
	} {
		t.Run(name, func(t *testing.T) {
			resp := env.schema(query)
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			testutil.AssertErrorResponse(t, resp, "not_found")
			testutil.AssertStatus(t, http.StatusNotFound, env.facets(query+"&field=page"))
		})
	}
	assert.Zero(t, env.repo.SchemaCalls+env.repo.FacetCalls)
}

func TestScopedMetadataHandler_OrganizationRoles(t *testing.T) {
	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			env := newScopedMetaEnv(t, nil)
			org := uuid.New()
			require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, role)))
			orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
			require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))

			for _, query := range []string{"owner=tenant:" + org.String(), "scope=all", "trigger_ids=" + orgTrigger.ID.String()} {
				testutil.AssertStatus(t, http.StatusOK, env.schema(query))
				assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.schemaQueried(), query)
				testutil.AssertStatus(t, http.StatusOK, env.facets(query+"&field=page"))
				assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.facetQueried(), query)
			}
		})
	}
}

func TestScopedMetadataHandler_APIKeyScopes(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	org := uuid.New()
	require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, domain.TenantRoleMember)))
	orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
	require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))
	one := env.trigger(t, env.me)
	two := env.trigger(t, env.me)

	t.Run("without stats nothing is read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:read:*"})
		body := readSchema(t, env.schema("trigger_ids="+one.ID.String()))
		assert.Equal(t, []uuid.UUID{one.ID}, body.SkippedTriggerIDs)
		assert.Empty(t, body.Fields)
		facets := readFacets(t, env.facets("trigger_ids="+one.ID.String()+"&field=page"))
		assert.Equal(t, []uuid.UUID{one.ID}, facets.SkippedTriggerIDs)
	})

	t.Run("limited to one trigger reads that one", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:" + one.ID.String()})
		for _, query := range []string{"scope=all", "owner=personal", "trigger_ids=" + one.ID.String() + "," + two.ID.String()} {
			testutil.AssertStatus(t, http.StatusOK, env.schema(query))
			assert.Equal(t, []uuid.UUID{one.ID}, env.schemaQueried(), query)
			testutil.AssertStatus(t, http.StatusOK, env.facets(query+"&field=page"))
			assert.Equal(t, []uuid.UUID{one.ID}, env.facetQueried(), query)
		}
	})

	t.Run("organization trigger needs tenant:read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*"})
		testutil.AssertStatus(t, http.StatusNotFound, env.schema("owner=tenant:"+org.String()))
		testutil.AssertStatus(t, http.StatusNotFound, env.facets("owner=tenant:"+org.String()+"&field=page"))

		testutil.AssertStatus(t, http.StatusOK, env.schema("scope=all"))
		assert.ElementsMatch(t, []uuid.UUID{one.ID, two.ID}, env.schemaQueried())

		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*", "tenant:read:" + org.String()})
		testutil.AssertStatus(t, http.StatusOK, env.schema("owner=tenant:"+org.String()))
		assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.schemaQueried())
		testutil.AssertStatus(t, http.StatusOK, env.facets("owner=tenant:"+org.String()+"&field=page"))
		assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.facetQueried())
	})
}

func TestScopedMetadataHandler_TruncatesAfterAccessFilteringWithoutAnOracle(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	base := time.Now().Add(-time.Hour)
	var kept []uuid.UUID
	for i := 0; i < service.MaxScopeTriggers+1; i++ {
		tr := factory.ValidTrigger(env.me)
		tr.CreatedAt = base.Add(time.Duration(i) * time.Second)
		require.NoError(t, env.app.TriggerRepo.Create(context.Background(), tr))
		if i < service.MaxScopeTriggers {
			kept = append(kept, tr.ID)
		}
	}
	for i := 0; i < 5; i++ {
		env.trigger(t, uuid.New())
	}

	schema := readSchema(t, env.schema("owner=personal"))
	assert.True(t, schema.Truncated)
	assert.ElementsMatch(t, kept, env.schemaQueried(), "the oldest triggers are kept")
	assert.Empty(t, schema.SkippedTriggerIDs)

	facets := readFacets(t, env.facets("owner=personal&field=page"))
	assert.True(t, facets.Truncated)
	assert.ElementsMatch(t, kept, env.facetQueried())
}

// A trigger read through its public visibility alone (someone else's) reads like
// an anonymous visitor: no server-generated key in the schema, none filtered on,
// none faceted. The whole call is affected, mine included.
func TestScopedMetadataHandler_PublicOnlyTriggerHidesSystemKeys(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	pub := env.publicTrigger(t, uuid.New())
	mine := env.trigger(t, env.me)
	both := "trigger_ids=" + pub.ID.String() + "," + mine.ID.String()
	sysFilter := url.QueryEscape(`{"_source_ip":"203.0.113.7"}`)

	t.Run("schema drops every _ field", func(t *testing.T) {
		for _, q := range []string{"trigger_ids=" + pub.ID.String(), both} {
			body := readSchema(t, env.schema(q))
			assert.Equal(t, map[string]string{"count": "number", "page": "string"}, body.Fields, q)
		}
	})

	t.Run("schema of my own triggers keeps them", func(t *testing.T) {
		body := readSchema(t, env.schema("trigger_ids="+mine.ID.String()))
		assert.Contains(t, body.Fields, "_source_ip")
	})

	t.Run("_ filter refused", func(t *testing.T) {
		testutil.AssertStatus(t, http.StatusBadRequest, env.facets("trigger_ids="+pub.ID.String()+"&field=page&filter="+sysFilter))
		testutil.AssertStatus(t, http.StatusBadRequest, env.facets(both+"&field=page&filter="+sysFilter))
		testutil.AssertStatus(t, http.StatusOK, env.facets("trigger_ids="+mine.ID.String()+"&field=page&filter="+sysFilter))
		testutil.AssertStatus(t, http.StatusOK, env.facets("trigger_ids="+pub.ID.String()+"&field=page&filter="+url.QueryEscape(`{"page":"/home"}`)))
	})

	t.Run("_ field refused", func(t *testing.T) {
		before := env.repo.FacetCalls
		testutil.AssertStatus(t, http.StatusBadRequest, env.facets("trigger_ids="+pub.ID.String()+"&field=_source_ip"))
		testutil.AssertStatus(t, http.StatusBadRequest, env.facets(both+"&field=_geo_country"))
		assert.Equal(t, before, env.repo.FacetCalls, "refused before any query")
		testutil.AssertStatus(t, http.StatusOK, env.facets(both+"&field=page"))
	})
}

func TestScopedMetadataHandler_SystemFieldFacetNeedsToBeExposedBySchema(t *testing.T) {
	env := newScopedMetaEnv(t, nil)
	mine := env.trigger(t, env.me)
	q := "trigger_ids=" + mine.ID.String() + "&field="

	testutil.AssertStatus(t, http.StatusOK, env.facets(q+"_source_ip"))
	testutil.AssertStatus(t, http.StatusBadRequest, env.facets(q+"_geo_city"))
	testutil.AssertStatus(t, http.StatusOK, env.facets(q+"never_seen")) // user keys are not checked against the schema
}

func TestScopedMetadataHandler_RepositoryFailures(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
	}{
		{"deadline", context.DeadlineExceeded, http.StatusServiceUnavailable},
		{"other", context.Canceled, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newScopedMetaEnv(t, nil)
			env.trigger(t, env.me)
			env.repo.Err = tc.err
			testutil.AssertStatus(t, tc.code, env.schema("scope=all"))
			testutil.AssertStatus(t, tc.code, env.facets("scope=all&field=page"))
		})
	}
}

// blockingMetadata holds queries until released, to saturate the concurrency cap.
type blockingMetadata struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingMetadata) wait(ctx context.Context) error {
	b.entered <- struct{}{}
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *blockingMetadata) GetScopedMetadataSchema(ctx context.Context, q port.ScopedSchemaQuery) (*port.ScopedSchemaResult, error) {
	return &port.ScopedSchemaResult{}, b.wait(ctx)
}

func (b *blockingMetadata) GetScopedMetadataFacets(ctx context.Context, q port.ScopedFacetQuery) (*port.FacetResult, error) {
	return &port.FacetResult{}, b.wait(ctx)
}

func (b *blockingMetadata) GetScopedBreakdown(ctx context.Context, q port.ScopedBreakdownQuery) (*port.ScopedBreakdownResult, error) {
	return &port.ScopedBreakdownResult{}, b.wait(ctx)
}

func TestScopedMetadataHandler_ConcurrencyCapPerAccount(t *testing.T) {
	block := &blockingMetadata{entered: make(chan struct{}, 16), release: make(chan struct{})}
	env := newScopedMetaEnv(t, block)
	env.trigger(t, env.me)

	var wg sync.WaitGroup
	for i := 0; i < service.MaxConcurrentScopedMetadata; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			testutil.AssertStatus(t, http.StatusOK, env.schema("scope=all"))
		}()
	}
	for i := 0; i < service.MaxConcurrentScopedMetadata; i++ {
		<-block.entered
	}

	for _, resp := range []*http.Response{env.schema("scope=all"), env.facets("scope=all&field=page")} {
		testutil.AssertStatus(t, http.StatusTooManyRequests, resp)
		testutil.AssertErrorResponse(t, resp, "too_many_requests")
	}

	close(block.release)
	wg.Wait()
	testutil.AssertStatus(t, http.StatusOK, env.schema("scope=all"))
}

// BEC-359: the schema also gives, per key, the events holding it (present) and
// its distinct values (distinct, capped at 1000 with distinct_capped).
func TestScopedMetadataHandler_SchemaFieldStats(t *testing.T) {
	statsSchema := port.ScopedSchemaResult{
		Fields: []port.MetadataField{
			{Key: "_source_ip", Type: "string", Present: 40, Distinct: 31},
			{Key: "id", Type: "string", Present: 2500, Distinct: port.MaxScopedDistinct, DistinctCapped: true},
			{Key: "plan", Type: "string", Present: 12, Distinct: 3},
		},
		SampledEvents: 42,
	}
	wantAll := map[string]dto.ScopedFieldStats{
		"_source_ip": {Present: 40, Distinct: 31},
		"id":         {Present: 2500, Distinct: 1000, DistinctCapped: true},
		"plan":       {Present: 12, Distinct: 3},
	}

	t.Run("trigger", func(t *testing.T) {
		env := newScopedMetaEnv(t, nil)
		env.repo.Schema = statsSchema
		tr := env.trigger(t, env.me)
		body := readSchema(t, env.schema("trigger_ids="+tr.ID.String()))
		assert.Equal(t, wantAll, body.FieldStats)
		assert.Equal(t, 1, env.repo.SchemaCalls, "one query for the types and the stats")
	})

	t.Run("group", func(t *testing.T) {
		env := newScopedMetaEnv(t, nil)
		env.repo.Schema = statsSchema
		g := domain.NewGroup(env.me, "g", "#ffffff", "i")
		require.NoError(t, env.groups.Create(context.Background(), g))
		tr := factory.ValidTrigger(env.me)
		tr.GroupID = &g.ID
		require.NoError(t, env.app.TriggerRepo.Create(context.Background(), tr))

		body := readSchema(t, env.schema("group_id="+g.ID.String()))
		assert.Equal(t, wantAll, body.FieldStats)
		assert.Equal(t, 1, env.repo.SchemaCalls)
	})

	t.Run("public trigger hides the _ keys from the stats too", func(t *testing.T) {
		env := newScopedMetaEnv(t, nil)
		env.repo.Schema = statsSchema
		pub := env.publicTrigger(t, uuid.New())
		body := readSchema(t, env.schema("trigger_ids="+pub.ID.String()))
		assert.Equal(t, map[string]string{"id": "string", "plan": "string"}, body.Fields)
		assert.Equal(t, map[string]dto.ScopedFieldStats{
			"id":   wantAll["id"],
			"plan": wantAll["plan"],
		}, body.FieldStats)
	})

	t.Run("absent key has no stats, empty scope still emits the object", func(t *testing.T) {
		env := newScopedMetaEnv(t, nil)
		env.repo.Schema = statsSchema
		tr := env.trigger(t, env.me)
		body := readSchema(t, env.schema("trigger_ids="+tr.ID.String()))
		assert.NotContains(t, body.FieldStats, "nope")

		theirs := env.trigger(t, uuid.New())
		empty := readSchema(t, env.schema("trigger_ids="+theirs.ID.String()))
		assert.NotNil(t, empty.FieldStats)
		assert.Empty(t, empty.FieldStats)
	})

	t.Run("JSON shape", func(t *testing.T) {
		env := newScopedMetaEnv(t, nil)
		env.repo.Schema = statsSchema
		tr := env.trigger(t, env.me)
		resp := env.schema("trigger_ids=" + tr.ID.String())
		var raw struct {
			FieldStats map[string]map[string]any `json:"field_stats"`
		}
		testutil.ParseJSONResponse(t, resp, &raw)
		assert.Equal(t, map[string]any{"present": float64(2500), "distinct": float64(1000), "distinct_capped": true}, raw.FieldStats["id"])
		assert.Equal(t, map[string]any{"present": float64(12), "distinct": float64(3), "distinct_capped": false}, raw.FieldStats["plan"])
	})
}
