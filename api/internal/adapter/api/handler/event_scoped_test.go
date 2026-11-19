package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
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

type scopedEventsEnv struct {
	app    *testutil.TestApp
	groups *mock.MockGroupRepository
	me     uuid.UUID
}

// newScopedEventsEnv wires GET /events like the router does: authenticated only,
// scope checked per trigger by the resolver.
func newScopedEventsEnv(t *testing.T) *scopedEventsEnv {
	t.Helper()
	app := testutil.NewTestApp()
	groups := mock.NewMockGroupRepository()
	eventService := service.NewEventService(nil, app.TriggerRepo, app.AccountRepo, app.EventRepo, nil).
		WithScopeResolver(service.NewScopeResolver(app.TriggerRepo, app.TriggerAccessRepo, app.TenantMemberRepo, groups))
	app.RegisterProtectedRoute(http.MethodGet, "/events", handler.NewEventHandler(eventService).ListEvents)

	me := uuid.New()
	app.SetJWTAuth(me)
	return &scopedEventsEnv{app: app, groups: groups, me: me}
}

func (e *scopedEventsEnv) trigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.ValidTrigger(owner)
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedEventsEnv) get(query string) *http.Response {
	return e.app.PerformRequestNoError(testutil.NewGetRequest("/events?" + query))
}

func TestEventHandler_ListEvents_ScopeParameters(t *testing.T) {
	env := newScopedEventsEnv(t)
	mine := env.trigger(t, env.me)

	cases := []struct {
		name  string
		query string
		code  int
	}{
		{"no scope parameter is not scope=all", "", http.StatusBadRequest},
		{"only a window", "from=now-1h", http.StatusBadRequest},
		{"empty owner", "owner=", http.StatusBadRequest},
		{"unknown owner", "owner=team", http.StatusBadRequest},
		{"tenant without id", "owner=tenant:", http.StatusBadRequest},
		{"scope other than all", "scope=mine", http.StatusBadRequest},
		{"empty scope", "scope=", http.StatusBadRequest},
		{"bad group id", "group_id=x", http.StatusBadRequest},
		{"empty trigger_ids", "trigger_ids=", http.StatusBadRequest},
		{"bad trigger id", "trigger_ids=" + mine.ID.String() + ",nope", http.StatusBadRequest},
		{"two scopes", "scope=all&owner=personal", http.StatusBadRequest},
		{"three scopes", "scope=all&owner=personal&trigger_ids=" + mine.ID.String(), http.StatusBadRequest},
		{"too many trigger ids", "trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 51), ","), http.StatusBadRequest},
		{"bad sort", "scope=all&sort=up", http.StatusBadRequest},
		{"bad filter", "scope=all&filter=" + url.QueryEscape("{"), http.StatusBadRequest},
		{"bad cursor", "scope=all&cursor=yesterday", http.StatusBadRequest},
		{"bad window", "scope=all&from=whenever", http.StatusBadRequest},
		{"scope=all", "scope=all", http.StatusOK},
		{"owner personal", "owner=personal", http.StatusOK},
		{"trigger_ids at the limit", "trigger_ids=" + strings.TrimSuffix(strings.Repeat(uuid.NewString()+",", 50), ","), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertStatus(t, tc.code, env.get(tc.query))
		})
	}
}

func TestEventHandler_ListEvents_AnonymousIs401(t *testing.T) {
	env := newScopedEventsEnv(t)
	env.app.ClearAuthContext()
	resp := env.get("scope=all")
	testutil.AssertStatus(t, http.StatusUnauthorized, resp)
}

func TestEventHandler_ListEvents_ScopeAllReadsOnlyWhatTheCallerSees(t *testing.T) {
	env := newScopedEventsEnv(t)
	stranger := uuid.New()
	mine := env.trigger(t, env.me)
	env.trigger(t, stranger)
	shared := env.trigger(t, stranger)
	require.NoError(t, env.app.TriggerAccessRepo.Grant(context.Background(),
		factory.ValidTriggerAccess(shared.ID, env.me, stranger, []string{domain.PermissionStats})))

	resp := env.get("scope=all")
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)

	assert.ElementsMatch(t, []uuid.UUID{mine.ID, shared.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs)
	assert.False(t, body.Truncated)
	assert.Empty(t, body.SkippedTriggerIDs)
}

func TestEventHandler_ListEvents_TriggerIDsSkipsThirdParties(t *testing.T) {
	env := newScopedEventsEnv(t)
	mine := env.trigger(t, env.me)
	theirs := env.trigger(t, uuid.New())
	missing := uuid.New()

	resp := env.get("trigger_ids=" + strings.Join([]string{mine.ID.String(), theirs.ID.String(), missing.String()}, ","))
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)

	assert.Equal(t, []uuid.UUID{mine.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs)
	assert.Equal(t, []uuid.UUID{theirs.ID, missing}, body.SkippedTriggerIDs, "denied and nonexistent look the same")
}

func TestEventHandler_ListEvents_OnlyThirdPartyTriggersReadsNothing(t *testing.T) {
	env := newScopedEventsEnv(t)
	theirs := env.trigger(t, uuid.New())
	env.app.EventRepo.LastEventsQuery = port.EventsQuery{}

	resp := env.get("trigger_ids=" + theirs.ID.String())
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	assert.Empty(t, body.Events)
	assert.Equal(t, []uuid.UUID{theirs.ID}, body.SkippedTriggerIDs)
	assert.Empty(t, env.app.EventRepo.LastEventsQuery.TriggerIDs, "no events query when nothing is readable")
}

func TestEventHandler_ListEvents_InaccessibleScopeIs404(t *testing.T) {
	env := newScopedEventsEnv(t)
	ctx := context.Background()
	strangerGroup := domain.NewGroup(uuid.New(), "theirs", "#ffffff", "i")
	require.NoError(t, env.groups.Create(ctx, strangerGroup))
	foreignOrgGroup := domain.NewTenantGroup(uuid.New(), "org", "#ffffff", "i")
	require.NoError(t, env.groups.Create(ctx, foreignOrgGroup))

	for name, query := range map[string]string{
		"third-party group":        "group_id=" + strangerGroup.ID.String(),
		"group of a foreign org":   "group_id=" + foreignOrgGroup.ID.String(),
		"nonexistent group":        "group_id=" + uuid.NewString(),
		"organization I am not in": "owner=tenant:" + uuid.NewString(),
	} {
		t.Run(name, func(t *testing.T) {
			resp := env.get(query)
			testutil.AssertStatus(t, http.StatusNotFound, resp)
			testutil.AssertErrorResponse(t, resp, "not_found")
		})
	}
}

func TestEventHandler_ListEvents_OrganizationRoles(t *testing.T) {
	for _, role := range []domain.TenantRole{domain.TenantRoleOwner, domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			env := newScopedEventsEnv(t)
			org := uuid.New()
			require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, role)))
			orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
			require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))

			for _, query := range []string{"owner=tenant:" + org.String(), "scope=all", "trigger_ids=" + orgTrigger.ID.String()} {
				resp := env.get(query)
				testutil.AssertStatus(t, http.StatusOK, resp)
				assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs, query)
			}
		})
	}
}

func TestEventHandler_ListEvents_APIKeyScopes(t *testing.T) {
	env := newScopedEventsEnv(t)
	org := uuid.New()
	require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(org, env.me, domain.TenantRoleMember)))
	orgTrigger := factory.NewTriggerBuilder().AsTenantOwned(org, uuid.New()).Build()
	require.NoError(t, env.app.TriggerRepo.Create(context.Background(), orgTrigger))
	one := env.trigger(t, env.me)
	two := env.trigger(t, env.me)

	t.Run("without stats nothing is read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:read:*"})
		resp := env.get("trigger_ids=" + one.ID.String())
		testutil.AssertStatus(t, http.StatusOK, resp)
		var body dto.ScopedEventsListResponse
		testutil.ParseJSONResponse(t, resp, &body)
		assert.Equal(t, []uuid.UUID{one.ID}, body.SkippedTriggerIDs)
	})

	t.Run("limited to one trigger reads that one", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:" + one.ID.String()})
		for _, query := range []string{"scope=all", "owner=personal", "trigger_ids=" + one.ID.String() + "," + two.ID.String()} {
			testutil.AssertStatus(t, http.StatusOK, env.get(query))
			assert.Equal(t, []uuid.UUID{one.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs, query)
		}
	})

	t.Run("organization trigger needs tenant:read", func(t *testing.T) {
		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*"})
		testutil.AssertStatus(t, http.StatusNotFound, env.get("owner=tenant:"+org.String()))

		testutil.AssertStatus(t, http.StatusOK, env.get("scope=all"))
		assert.NotContains(t, env.app.EventRepo.LastEventsQuery.TriggerIDs, orgTrigger.ID)
		assert.ElementsMatch(t, []uuid.UUID{one.ID, two.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs)

		env.app.SetAPIKeyAuth(env.me, []string{"trigger:stats:*", "tenant:read:" + org.String()})
		testutil.AssertStatus(t, http.StatusOK, env.get("owner=tenant:"+org.String()))
		assert.Equal(t, []uuid.UUID{orgTrigger.ID}, env.app.EventRepo.LastEventsQuery.TriggerIDs)
	})
}

func TestEventHandler_ListEvents_BoundsTheWindowAndThePage(t *testing.T) {
	env := newScopedEventsEnv(t)
	env.trigger(t, env.me)

	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&from=2001-01-01T00:00:00Z&limit=5000&sort=asc"))
	q := env.app.EventRepo.LastEventsQuery
	assert.Equal(t, service.MaxScopedEventsLimit, q.Limit)
	assert.Equal(t, "asc", q.SortOrder)

	from, err := time.Parse(time.RFC3339Nano, q.From)
	require.NoError(t, err)
	to, err := time.Parse(time.RFC3339Nano, q.To)
	require.NoError(t, err)
	assert.Equal(t, service.MaxScopedEventsLookback, to.Sub(from), "from older than 30 days is clamped to to-30d")

	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all"))
	assert.Equal(t, service.DefaultScopedEventsLimit, env.app.EventRepo.LastEventsQuery.Limit)
}

func TestEventHandler_ListEvents_ResponseCarriesTriggerIDAndCursor(t *testing.T) {
	env := newScopedEventsEnv(t)
	a, b := env.trigger(t, env.me), env.trigger(t, env.me)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	last := factory.NewEventBuilder().WithTriggerID(b.ID).WithTime(at).Build()
	last.ID = 42
	env.app.EventRepo.EventsResult = &port.EventsResult{
		Events: []*domain.Event{
			factory.NewEventBuilder().WithTriggerID(a.ID).WithTime(at).Build(),
			last,
		},
		NextCursor: &domain.EventCursor{Time: at, ID: &last.ID},
		HasMore:    true,
	}

	resp := env.get("scope=all")
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 2)
	assert.Equal(t, a.ID, body.Events[0].TriggerID)
	assert.Equal(t, b.ID, body.Events[1].TriggerID)
	require.NotNil(t, body.NextCursor)
	assert.Equal(t, "2026-01-02T03:04:05Z|42", *body.NextCursor)
	assert.True(t, body.HasMore)

	// The cursor goes back to the repository as a (time, id) pair; the legacy
	// bare timestamp is still accepted.
	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&cursor="+url.QueryEscape(*body.NextCursor)))
	require.NotNil(t, env.app.EventRepo.LastEventsQuery.Cursor)
	assert.EqualValues(t, 42, *env.app.EventRepo.LastEventsQuery.Cursor.ID)
	testutil.AssertStatus(t, http.StatusOK, env.get("scope=all&cursor=2026-01-02T03:04:05Z"))
	assert.Nil(t, env.app.EventRepo.LastEventsQuery.Cursor.ID)
}

// --- Public triggers of someone else: server-generated metadata stays hidden ---

const scopedSystemMetadata = `{"_source_ip":"203.0.113.7","_user_agent":"curl/8.0","_geo_country":"FR","page":"/home"}`

func (e *scopedEventsEnv) publicTrigger(t *testing.T, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	tr := factory.NewTriggerBuilder().WithAccountID(owner).WithOwnerID(owner).AsPublic().Build()
	require.NoError(t, e.app.TriggerRepo.Create(context.Background(), tr))
	return tr
}

func (e *scopedEventsEnv) seedEvents(triggers ...*domain.Trigger) {
	events := make([]*domain.Event, len(triggers))
	for i, tr := range triggers {
		events[i] = factory.NewEventBuilder().WithTriggerID(tr.ID).WithMetadata([]byte(scopedSystemMetadata)).Build()
	}
	e.app.EventRepo.EventsResult = &port.EventsResult{Events: events}
}

func metadataKeys(t *testing.T, ev dto.EventResponse) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(ev.Metadata, &m))
	return m
}

func TestEventHandler_ListEvents_PublicTriggerOfAStrangerHidesSystemMetadata(t *testing.T) {
	env := newScopedEventsEnv(t)
	stranger := uuid.New()
	pub := env.publicTrigger(t, stranger)
	env.seedEvents(pub)

	resp := env.get("trigger_ids=" + pub.ID.String())
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 1)
	meta := metadataKeys(t, body.Events[0])
	assert.Equal(t, "/home", meta["page"], "user metadata stays")
	for _, key := range []string{"_source_ip", "_user_agent", "_geo_country"} {
		assert.NotContains(t, meta, key)
	}
}

func TestEventHandler_ListEvents_FilterOnSystemKeyRefusedWithAPublicTriggerOfAStranger(t *testing.T) {
	env := newScopedEventsEnv(t)
	pub := env.publicTrigger(t, uuid.New())
	mine := env.trigger(t, env.me)
	env.seedEvents(pub)

	filter := url.QueryEscape(`{"_source_ip":"203.0.113.7"}`)
	resp := env.get("trigger_ids=" + pub.ID.String() + "&filter=" + filter)
	testutil.AssertStatus(t, http.StatusBadRequest, resp)

	// The whole call is refused as soon as the scope holds one such trigger.
	resp = env.get("trigger_ids=" + pub.ID.String() + "," + mine.ID.String() + "&filter=" + filter)
	testutil.AssertStatus(t, http.StatusBadRequest, resp)

	// A filter on user metadata is fine.
	resp = env.get("trigger_ids=" + pub.ID.String() + "&filter=" + url.QueryEscape(`{"page":"/home"}`))
	testutil.AssertStatus(t, http.StatusOK, resp)
}

func TestEventHandler_ListEvents_OwnerOfAPublicTriggerStillSeesSystemMetadata(t *testing.T) {
	env := newScopedEventsEnv(t)
	own := factory.NewTriggerBuilder().WithAccountID(env.me).WithOwnerID(env.me).AsPublic().Build()
	require.NoError(t, env.app.TriggerRepo.Create(context.Background(), own))
	env.seedEvents(own)

	resp := env.get("trigger_ids=" + own.ID.String() + "&filter=" + url.QueryEscape(`{"_source_ip":"203.0.113.7"}`))
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 1)
	assert.Equal(t, "203.0.113.7", metadataKeys(t, body.Events[0])["_source_ip"])
}

func TestEventHandler_ListEvents_GranteeOfAPublicTriggerStillSeesSystemMetadata(t *testing.T) {
	env := newScopedEventsEnv(t)
	stranger := uuid.New()
	pub := env.publicTrigger(t, stranger)
	require.NoError(t, env.app.TriggerAccessRepo.Grant(context.Background(),
		factory.ValidTriggerAccess(pub.ID, env.me, stranger, []string{domain.PermissionStats})))
	env.seedEvents(pub)

	resp := env.get("trigger_ids=" + pub.ID.String())
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 1)
	assert.Contains(t, metadataKeys(t, body.Events[0]), "_source_ip")
}

// A mixed scope strips only the events of the public-only triggers.
func TestEventHandler_ListEvents_MixedScopeStripsOnlyPublicOnlyTriggers(t *testing.T) {
	env := newScopedEventsEnv(t)
	pub := env.publicTrigger(t, uuid.New())
	mine := env.trigger(t, env.me)
	env.seedEvents(pub, mine)

	resp := env.get("trigger_ids=" + pub.ID.String() + "," + mine.ID.String())
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 2)
	for _, ev := range body.Events {
		meta := metadataKeys(t, ev)
		if ev.TriggerID == pub.ID {
			assert.NotContains(t, meta, "_source_ip")
		} else {
			assert.Contains(t, meta, "_source_ip")
		}
	}
}

// An organization viewer reads its triggers through membership, not visibility.
func TestEventHandler_ListEvents_OrganizationMemberOfAPublicTriggerSeesSystemMetadata(t *testing.T) {
	env := newScopedEventsEnv(t)
	tenantID := uuid.New()
	require.NoError(t, env.app.TenantMemberRepo.Create(context.Background(), factory.ValidTenantMember(tenantID, env.me, domain.TenantRoleViewer)))
	org := factory.NewTriggerBuilder().AsTenantOwned(tenantID, uuid.New()).AsPublic().Build()
	require.NoError(t, env.app.TriggerRepo.Create(context.Background(), org))
	env.seedEvents(org)

	resp := env.get("trigger_ids=" + org.ID.String())
	testutil.AssertStatus(t, http.StatusOK, resp)
	var body dto.ScopedEventsListResponse
	testutil.ParseJSONResponse(t, resp, &body)
	require.Len(t, body.Events, 1)
	assert.Contains(t, metadataKeys(t, body.Events[0]), "_source_ip")
}
