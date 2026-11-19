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

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

type scopedStatsEnv struct {
	app    *testutil.TestApp
	groups *mock.MockGroupRepository
	stats  *mock.MockScopedStatsRepository
	me     uuid.UUID
}

// newScopedStatsEnv wires GET /stats and GET /public/stats like the router does:
// the first authenticated only, the scope checked per trigger by the resolver.
func newScopedStatsEnv(t *testing.T, repo port.ScopedStatsRepository) *scopedStatsEnv {
	t.Helper()
	app := testutil.NewTestApp()
	groups := mock.NewMockGroupRepository()
	stats := mock.NewMockScopedStatsRepository()
	if repo == nil {
		repo = stats
	}
	svc := service.NewScopedStatsService(
		service.NewScopeResolver(app.TriggerRepo, app.TriggerAccessRepo, app.TenantMemberRepo, groups), repo, app.TriggerRepo)
	h := handler.NewScopedStatsHandler(svc)
	app.RegisterProtectedRoute(http.MethodGet, "/stats", h.GetScopedStats)
	app.RegisterPublicRoute(http.MethodGet, "/public/stats", h.GetPublicScopedStats)

	me := uuid.New()
	app.SetJWTAuth(me)
	return &scopedStatsEnv{app: app, groups: groups, stats: stats, me: me}
}

func (e *scopedStatsEnv) trigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.ValidTrigger(owner)
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedStatsEnv) publicTrigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.NewTriggerBuilder().WithAccountID(owner).WithOwnerID(owner).AsPublic().Build()
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedStatsEnv) get(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/stats?" + query))
}

func (e *scopedStatsEnv) getPublic(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/public/stats?" + query))
}

func readStats(t *testing.T, resp *http.Response) dto.ScopedStatsResponse {
	t.Helper()
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedStatsResponse
	testutil.ParseJSONResponse(t, resp, &body)
	return body
}

func (e *scopedStatsEnv) queried() []uuid.UUID { return e.stats.LastQuery.TriggerIDs }

func TestScopedStatsHandler_ScopeAndParameters(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	mine := env.trigger(t, env.me)

	cases := []struct {
		name  string
		query string
		code  int
	}{
		{"no scope parameter is not scope=all", "by=trigger", http.StatusBadRequest},
		{"no by", "scope=all", http.StatusBadRequest},
		{"unknown by", "scope=all&by=group", http.StatusBadRequest},
		{"empty by", "scope=all&by=", http.StatusBadRequest},
		{"two scopes", "scope=all&owner=personal&by=trigger", http.StatusBadRequest},
		{"empty owner", "owner=&by=trigger", http.StatusBadRequest},
		{"scope other than all", "scope=mine&by=trigger", http.StatusBadRequest},
		{"bad group id", "group_id=x&by=trigger", http.StatusBadRequest},
		{"bad trigger id", "trigger_ids=" + mine.ID.String() + ",nope&by=trigger", http.StatusBadRequest},
		{"too many trigger ids", "by=trigger&trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 51), ","), http.StatusBadRequest},
		{"bad interval", "scope=all&by=trigger&interval=3m", http.StatusBadRequest},
		{"bad filter", "scope=all&by=trigger&filter=" + url.QueryEscape("{"), http.StatusBadRequest},
		{"bad window", "scope=all&by=trigger&from=whenever", http.StatusBadRequest},
		{"scope=all", "scope=all&by=trigger", http.StatusOK},
		{"owner personal", "owner=personal&by=trigger", http.StatusOK},
		{"trigger_ids at the limit", "by=trigger&trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 50), ","), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.get(tc.query))
		})
	}
}

func TestScopedStatsHandler_AnonymousIs401(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.app.ClearAuthContext()
	testutil.AssertStatus(t, http.StatusUnauthorized, env.get("scope=all&by=trigger"))
}

func TestScopedStatsHandler_BucketsPerTriggerAndEmptyIsNotSkipped(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	busy, quiet := env.trigger(t, env.me), env.trigger(t, env.me)
	theirs := env.trigger(t, uuid.New())
	env.stats.Buckets[busy.ID] = []port.StatsBucket{{Time: "2026-01-02T03:00:00Z", Count: 4}, {Time: "2026-01-02T04:00:00Z", Count: 1}}
	env.stats.Buckets[theirs.ID] = []port.StatsBucket{{Time: "2026-01-02T03:00:00Z", Count: 99}}

	body := readStats(t, env.get("trigger_ids="+strings.Join([]string{busy.ID.String(), quiet.ID.String(), theirs.ID.String()}, ",")+"&by=trigger&interval=1h"))

	require.Len(t, body.Triggers, 2)
	assert.Equal(t, []dto.BucketResponse{{Time: "2026-01-02T03:00:00Z", Count: 4}, {Time: "2026-01-02T04:00:00Z", Count: 1}}, body.Triggers[busy.ID.String()].Buckets)
	quietBuckets, ok := body.Triggers[quiet.ID.String()]
	require.True(t, ok, "a readable trigger without events is listed")
	assert.NotNil(t, quietBuckets.Buckets)
	assert.Empty(t, quietBuckets.Buckets)
	assert.NotContains(t, body.Triggers, theirs.ID.String(), "a denied trigger has no entry")
	assert.Equal(t, []uuid.UUID{theirs.ID}, body.SkippedTriggerIDs)
	assert.False(t, body.Truncated)
	assert.Equal(t, 1, env.stats.Calls, "one pass per call")
	assert.ElementsMatch(t, []uuid.UUID{busy.ID, quiet.ID}, env.queried(), "third-party data is never queried")
	assert.Equal(t, "1h", env.stats.LastQuery.Interval)
}

func TestScopedStatsHandler_SkippedTriggersLookTheSame(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	theirs := env.trigger(t, uuid.New())
	missing := uuid.New()

	body := readStats(t, env.get("trigger_ids="+theirs.ID.String()+","+missing.String()+"&by=trigger"))
	assert.Empty(t, body.Triggers)
	assert.Equal(t, []uuid.UUID{theirs.ID, missing}, body.SkippedTriggerIDs)
	assert.Equal(t, 0, env.stats.Calls, "no query when nothing is readable")
}

func TestScopedStatsHandler_ScopeAllReadsOnlyWhatTheCallerSees(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	stranger := uuid.New()
	mine := env.trigger(t, env.me)
	env.trigger(t, stranger)
	shared := env.trigger(t, stranger)
	require.NoError(t, env.app.TriggerAccessRepo.Grant(context.Background(),
		factory.ValidTriggerAccess(shared.ID, env.me, stranger, []string{domain.PermissionStats})))

	body := readStats(t, env.get("scope=all&by=trigger"))
	assert.ElementsMatch(t, []uuid.UUID{mine.ID, shared.ID}, env.queried())
	assert.Len(t, body.Triggers, 2)
	assert.Empty(t, body.SkippedTriggerIDs)
}

func TestScopedStatsHandler_InaccessibleScopeIs404(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	ctx := context.Background()
	strangerGroup := domain.NewGroup(uuid.New(), "theirs", "#ffffff", "i")
	require.NoError(t, env.groups.Create(ctx, strangerGroup))

	for name, query := range map[string]string{
		"third-party group":        "group_id=" + strangerGroup.ID.String(),
		"nonexistent group":        "group_id=" + uuid.NewString(),
		"organization I am not in": "owner=tenant:" + uuid.NewString(),
	} {
		t.Run(name, func(t *testing.T) {
			resp := env.get(query + "&by=trigger")
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			testutil.AssertErrorResponse(t, resp, "not_found")
		})
	}
}

func TestScopedStatsHandler_OrganizationRoles(t *testing.T) {
	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			env := newScopedStatsEnv(t, nil)
			org := uuid.New()
			require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, role)))
			orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
			require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))

			for _, query := range []string{"owner=tenant:" + org.String(), "scope=all", "trigger_ids=" + orgTrigger.ID.String()} {
				testutil.AssertStatus(t, http.StatusOK, env.get(query+"&by=trigger"))
				assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.queried(), query)
			}
		})
	}
}

func TestScopedStatsHandler_APIKeyScopes(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	org := uuid.New()
	require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, domain.TenantRoleMember)))
	orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
	require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))
	one := env.trigger(t, env.me)
	two := env.trigger(t, env.me)

	t.Run("without stats nothing is read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:read:*"})
		body := readStats(t, env.get("trigger_ids="+one.ID.String()+"&by=trigger"))
		assert.Equal(t, []uuid.UUID{one.ID}, body.SkippedTriggerIDs)
		assert.Empty(t, body.Triggers)
	})

	t.Run("limited to one trigger reads that one", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:" + one.ID.String()})
		for _, query := range []string{"scope=all", "owner=personal", "trigger_ids=" + one.ID.String() + "," + two.ID.String()} {
			testutil.AssertStatus(t, http.StatusOK, env.get(query+"&by=trigger"))
			assert.Equal(t, []uuid.UUID{one.ID}, env.queried(), query)
		}
	})

	t.Run("organization trigger needs tenant:read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*"})
		testutil.AssertStatus(t, http.StatusNotFound, env.get("owner=tenant:"+org.String()+"&by=trigger"))

		testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&by=trigger"))
		assert.ElementsMatch(t, []uuid.UUID{one.ID, two.ID}, env.queried())

		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*", "tenant:read:" + org.String()})
		testutil.AssertStatus(t, http.StatusOK, env.get("owner=tenant:"+org.String()+"&by=trigger"))
		assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.queried())
	})
}

func TestScopedStatsHandler_WindowIsBoundedAndAbsolute(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.trigger(t, env.me)

	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&by=trigger&from=2001-01-01T00:00:00Z"))
	q := env.stats.LastQuery
	from, err := time.Parse(time.RFC3339Nano, q.From)
	require.NoError(t, err)
	to, err := time.Parse(time.RFC3339Nano, q.To)
	require.NoError(t, err)
	assert.Equal(t, service.MaxScopedStatsLookback, to.Sub(from), "from older than 30 days is clamped to to-30d")

	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&by=trigger"))
	assert.Equal(t, "1m", env.stats.LastQuery.Interval, "default interval as GET /triggers/:id/stats")
	from, _ = time.Parse(time.RFC3339Nano, env.stats.LastQuery.From)
	to, _ = time.Parse(time.RFC3339Nano, env.stats.LastQuery.To)
	assert.InDelta(t, time.Hour.Seconds(), to.Sub(from).Seconds(), 1, "default window is the last hour")
}

func TestScopedStatsHandler_TruncatesAfterAccessFilteringWithoutAnOracle(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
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
	// Third-party triggers never count toward the cap.
	for i := 0; i < 5; i++ {
		env.trigger(t, uuid.New())
	}

	body := readStats(t, env.get("owner=personal&by=trigger"))
	assert.True(t, body.Truncated)
	assert.Len(t, body.Triggers, service.MaxScopeTriggers)
	assert.ElementsMatch(t, kept, env.queried(), "the oldest triggers are kept")
	assert.Empty(t, body.SkippedTriggerIDs)
}

func TestScopedStatsHandler_FilterOnSystemKeyRefusedWithAPublicTriggerOfAStranger(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	pub := env.publicTrigger(t, uuid.New())
	mine := env.trigger(t, env.me)
	filter := url.QueryEscape(`{"_source_ip":"203.0.113.7"}`)

	testutil.AssertStatus(t, http.StatusBadRequest, env.get("trigger_ids="+pub.ID.String()+"&by=trigger&filter="+filter))
	testutil.AssertStatus(t, http.StatusBadRequest, env.get("trigger_ids="+pub.ID.String()+","+mine.ID.String()+"&by=trigger&filter="+filter))
	testutil.AssertStatus(t, http.StatusOK, env.get("trigger_ids="+mine.ID.String()+"&by=trigger&filter="+filter))
	testutil.AssertStatus(t, http.StatusOK, env.get("trigger_ids="+pub.ID.String()+"&by=trigger&filter="+url.QueryEscape(`{"page":"/home"}`)))
	assert.Equal(t, map[string]interface{}{"page": "/home"}, env.stats.LastQuery.Filter)
}

func TestScopedStatsHandler_StatsExceedingTheBucketLimitIs400(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.trigger(t, env.me)
	env.stats.Err = port.ErrScopedStatsTooLarge
	testutil.AssertStatus(t, http.StatusBadRequest, env.get("scope=all&by=trigger"))
}

// blockingStats holds queries until released, to saturate the concurrency cap.
type blockingStats struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingStats) GetStatsByTrigger(ctx context.Context, q port.ScopedStatsQuery) (map[uuid.UUID][]port.StatsBucket, error) {
	b.entered <- struct{}{}
	select {
	case <-b.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return map[uuid.UUID][]port.StatsBucket{}, nil
}

func TestScopedStatsHandler_ConcurrencyCapPerAccount(t *testing.T) {
	block := &blockingStats{entered: make(chan struct{}, 16), release: make(chan struct{})}
	env := newScopedStatsEnv(t, block)
	env.trigger(t, env.me)

	var wg sync.WaitGroup
	for i := 0; i < service.MaxConcurrentScopedStats; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&by=trigger"))
		}()
	}
	for i := 0; i < service.MaxConcurrentScopedStats; i++ {
		<-block.entered
	}

	resp := env.get("scope=all&by=trigger")
	testutil.AssertStatus(t, http.StatusTooManyRequests, resp)
	testutil.AssertErrorResponse(t, resp, "too_many_requests")

	close(block.release)
	wg.Wait()
	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&by=trigger"))
}

// --- GET /public/stats ---

func TestPublicScopedStatsHandler_OnlyPublicTriggersAreReadSkippedLookTheSame(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.app.ClearAuthContext()
	pub := env.publicTrigger(t, uuid.New())
	private := env.trigger(t, uuid.New())
	missing := uuid.New()
	env.stats.Buckets[pub.ID] = []port.StatsBucket{{Time: "2026-01-02T03:00:00Z", Count: 7}}
	env.stats.Buckets[private.ID] = []port.StatsBucket{{Time: "2026-01-02T03:00:00Z", Count: 1234}}

	t.Run("private trigger", func(t *testing.T) {
		body := readStats(t, env.getPublic("trigger_ids="+private.ID.String()))
		assert.Empty(t, body.Triggers)
		assert.Equal(t, []uuid.UUID{private.ID}, body.SkippedTriggerIDs)
	})

	t.Run("indistinguishable from a nonexistent trigger", func(t *testing.T) {
		a := readStats(t, env.getPublic("trigger_ids="+private.ID.String()))
		b := readStats(t, env.getPublic("trigger_ids="+missing.String()))
		assert.Equal(t, a.Triggers, b.Triggers)
		assert.Equal(t, a.Truncated, b.Truncated)
		assert.Equal(t, 1, len(a.SkippedTriggerIDs))
		assert.Equal(t, 1, len(b.SkippedTriggerIDs))
	})

	t.Run("mixed list", func(t *testing.T) {
		body := readStats(t, env.getPublic("trigger_ids="+strings.Join([]string{private.ID.String(), pub.ID.String(), missing.String()}, ",")))
		require.Len(t, body.Triggers, 1)
		assert.Equal(t, []dto.BucketResponse{{Time: "2026-01-02T03:00:00Z", Count: 7}}, body.Triggers[pub.ID.String()].Buckets)
		assert.Equal(t, []uuid.UUID{private.ID, missing}, body.SkippedTriggerIDs)
		assert.Equal(t, []uuid.UUID{pub.ID}, env.queried(), "a private trigger is never queried")
	})

	t.Run("public trigger without events", func(t *testing.T) {
		quiet := env.publicTrigger(t, uuid.New())
		body := readStats(t, env.getPublic("trigger_ids="+quiet.ID.String()))
		require.Contains(t, body.Triggers, quiet.ID.String())
		assert.Empty(t, body.Triggers[quiet.ID.String()].Buckets)
		assert.Empty(t, body.SkippedTriggerIDs)
	})
}

func TestPublicScopedStatsHandler_Parameters(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.app.ClearAuthContext()
	pub := env.publicTrigger(t, uuid.New())
	id := pub.ID.String()

	cases := []struct {
		name  string
		query string
		code  int
	}{
		{"no trigger_ids", "", http.StatusBadRequest},
		{"empty trigger_ids", "trigger_ids=", http.StatusBadRequest},
		{"bad id", "trigger_ids=" + id + ",nope", http.StatusBadRequest},
		{"too many ids", "trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 51), ","), http.StatusBadRequest},
		{"scope is not public", "scope=all", http.StatusBadRequest},
		{"owner is not public", "owner=personal", http.StatusBadRequest},
		{"group is not public", "group_id=" + uuid.NewString(), http.StatusBadRequest},
		{"trigger_ids plus a scope", "trigger_ids=" + id + "&scope=all", http.StatusBadRequest},
		{"bad interval", "trigger_ids=" + id + "&interval=3m", http.StatusBadRequest},
		{"bad filter", "trigger_ids=" + id + "&filter=" + url.QueryEscape("{"), http.StatusBadRequest},
		{"reserved filter key", "trigger_ids=" + id + "&filter=" + url.QueryEscape(`{"_geo_country":"FR"}`), http.StatusBadRequest},
		{"user filter key", "trigger_ids=" + id + "&filter=" + url.QueryEscape(`{"page":"/"}`), http.StatusOK},
		{"fifty ids", "trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 50), ","), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.getPublic(tc.query))
		})
	}
}

func TestPublicScopedStatsHandler_ReservedFilterIsRefusedEvenWithoutPublicTrigger(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.app.ClearAuthContext()
	private := env.trigger(t, uuid.New())

	// Same answer whether or not the trigger is public: no oracle on visibility.
	testutil.AssertStatus(t, http.StatusBadRequest,
		env.getPublic("trigger_ids="+private.ID.String()+"&filter="+url.QueryEscape(`{"_source_ip":"1.1.1.1"}`)))
}

func TestPublicScopedStatsHandler_BoundsTheWindow(t *testing.T) {
	env := newScopedStatsEnv(t, nil)
	env.app.ClearAuthContext()
	pub := env.publicTrigger(t, uuid.New())

	testutil.AssertStatus(t, http.StatusOK, env.getPublic("trigger_ids="+pub.ID.String()+"&from=2001-01-01T00:00:00Z"))
	from, err := time.Parse(time.RFC3339Nano, env.stats.LastQuery.From)
	require.NoError(t, err)
	to, err := time.Parse(time.RFC3339Nano, env.stats.LastQuery.To)
	require.NoError(t, err)
	assert.Equal(t, service.MaxScopedStatsLookback, to.Sub(from))
}

func TestPublicScopedStatsHandler_ConcurrencyCapPerClientLeavesAuthenticatedPathAlone(t *testing.T) {
	block := &blockingStats{entered: make(chan struct{}, 16), release: make(chan struct{})}
	env := newScopedStatsEnv(t, block)
	tr := env.publicTrigger(t, uuid.New())
	own := env.trigger(t, env.me)
	query := "trigger_ids=" + tr.ID.String()

	var wg sync.WaitGroup
	for i := 0; i < service.MaxConcurrentPublicStatsPerClient; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			testutil.AssertStatus(t, http.StatusOK, env.getPublic(query))
		}()
	}
	for i := 0; i < service.MaxConcurrentPublicStatsPerClient; i++ {
		<-block.entered
	}

	resp := env.getPublic(query)
	testutil.AssertStatus(t, http.StatusTooManyRequests, resp)
	testutil.AssertErrorResponse(t, resp, "too_many_requests")

	// The authenticated cap is per account and separate: it still has room.
	authDone := make(chan *http.Response, 1)
	go func() { authDone <- env.get("trigger_ids=" + own.ID.String() + "&by=trigger") }()
	<-block.entered

	close(block.release)
	wg.Wait()
	testutil.AssertStatus(t, http.StatusOK, <-authDone)
	testutil.AssertStatus(t, http.StatusOK, env.getPublic(query))
}
