package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// Public-only access: a logged-in caller who reads someone else's trigger only
// because it is public sees no more than an anonymous visitor.

// flakyAccessRepo answers the first ok grant lookups, then fails: the access
// check passes and the later rights lookup does not.
type flakyAccessRepo struct {
	*mock.MockTriggerAccessRepository
	ok int
}

func (r *flakyAccessRepo) GetAccess(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) (*domain.TriggerAccess, error) {
	if r.ok == 0 {
		return nil, errors.New("database unavailable")
	}
	r.ok--
	return r.MockTriggerAccessRepository.GetAccess(ctx, triggerID, subjectType, subjectID)
}

// viewerCase is one way of reaching a public trigger.
type viewerCase struct {
	name string
	// privileged: owner, tenant member or grantee, who must see no change.
	privileged bool
	// arrange returns the trigger and signs the viewer in.
	arrange func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger
}

func publicTriggerOf(t *testing.T, app *testutil.TestApp, owner uuid.UUID) *domain.Trigger {
	t.Helper()
	trigger := factory.PublicTrigger(owner)
	require.NoError(t, app.TriggerRepo.Create(context.Background(), trigger))
	return trigger
}

func grantOn(t *testing.T, app *testutil.TestApp, trigger *domain.Trigger, account uuid.UUID, permission string) {
	t.Helper()
	require.NoError(t, app.TriggerAccessRepo.Grant(context.Background(),
		factory.ValidTriggerAccess(trigger.ID, account, trigger.OwnerID, []string{permission})))
}

func readScopes(id uuid.UUID) []string {
	return []string{"trigger:read:" + id.String(), "trigger:stats:" + id.String()}
}

// viewerCases are the callers of the public-only rule. permission is the grant
// that reads the route under test.
func viewerCases() []viewerCase {
	stranger := func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
		app.SetJWTAuth(viewer)
		return publicTriggerOf(t, app, uuid.New())
	}
	grantee := func(permission string, apiKey bool) func(*testing.T, *testutil.TestApp, uuid.UUID) *domain.Trigger {
		return func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
			trigger := publicTriggerOf(t, app, uuid.New())
			grantOn(t, app, trigger, viewer, permission)
			app.SetJWTAuth(viewer)
			if apiKey {
				app.SetAPIKeyAuth(viewer, readScopes(trigger.ID))
			}
			return trigger
		}
	}
	return []viewerCase{
		{name: "public-only JWT", arrange: stranger},
		{name: "public-only API key", arrange: func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
			trigger := publicTriggerOf(t, app, uuid.New())
			app.SetAPIKeyAuth(viewer, readScopes(trigger.ID))
			return trigger
		}},
		{name: "owner", privileged: true, arrange: func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
			app.SetJWTAuth(viewer)
			return publicTriggerOf(t, app, viewer)
		}},
		{name: "owner API key", privileged: true, arrange: func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
			trigger := publicTriggerOf(t, app, viewer)
			app.SetAPIKeyAuth(viewer, readScopes(trigger.ID))
			return trigger
		}},
		{name: "tenant viewer", privileged: true, arrange: func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
			tenant := uuid.New()
			trigger := factory.PublicTrigger(uuid.New())
			trigger.OwnerType, trigger.OwnerID = domain.OwnerTypeTenant, tenant
			require.NoError(t, app.TriggerRepo.Create(context.Background(), trigger))
			require.NoError(t, app.TenantMemberRepo.Create(context.Background(), factory.NewTenantMemberBuilder().
				WithTenantID(tenant).WithAccountID(viewer).WithRole(domain.TenantRoleViewer).Build()))
			app.SetJWTAuth(viewer)
			return trigger
		}},
		{name: "stats grantee", privileged: true, arrange: grantee(domain.PermissionStats, false)},
		{name: "stats grantee API key", privileged: true, arrange: grantee(domain.PermissionStats, true)},
	}
}

func testAuthz(app *testutil.TestApp) *service.AuthorizationService {
	return service.NewAuthorizationService(app.TriggerRepo, app.TriggerAccessRepo).
		WithTenantMemberRepo(app.TenantMemberRepo)
}

func getTriggerJSON(t *testing.T, app *testutil.TestApp, authz *service.AuthorizationService, id uuid.UUID) map[string]json.RawMessage {
	t.Helper()
	triggers := service.NewTriggerService(app.TriggerRepo, app.AccountRepo).
		WithAuthorizationService(authz).WithQuotaRepo(app.PublicEventQuotaRepo)
	app.RegisterProtectedRoute(http.MethodGet, "/triggers/:id", handler.NewTriggerHandler(triggers, app.EventRepo).Get)

	resp := app.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + id.String()))
	testutil.AssertStatus(t, http.StatusOK, resp)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &body))
	return body
}

var ownerFields = []string{"account_id", "owner_id", "group_id", "public_quota"}

func arrangeOwnerFields(t *testing.T, app *testutil.TestApp, trigger *domain.Trigger) {
	t.Helper()
	group := uuid.New()
	trigger.GroupID = &group
	require.NoError(t, app.PublicEventQuotaRepo.Upsert(context.Background(),
		&domain.PublicEventQuota{TriggerID: trigger.ID, HourlyLimit: 10, DailyLimit: 100}))
}

func assertOwnerFields(t *testing.T, body map[string]json.RawMessage, present bool) {
	t.Helper()
	for _, key := range ownerFields {
		if present {
			assert.Contains(t, body, key)
		} else {
			assert.NotContains(t, body, key)
		}
	}
	// The rest of the shape stays: clients need it whoever they are.
	for _, key := range []string{"id", "name", "owner_type", "visibility", "created_at", "updated_at"} {
		assert.Contains(t, body, key)
	}
}

func TestTriggerHandler_Get_OwnerFields(t *testing.T) {
	cases := viewerCases()
	// Read and hit grants are relationships too: the trigger list already shows
	// these grantees the whole trigger.
	for _, permission := range []string{domain.PermissionRead, domain.PermissionHit} {
		cases = append(cases, viewerCase{name: permission + " grantee", privileged: true,
			arrange: func(t *testing.T, app *testutil.TestApp, viewer uuid.UUID) *domain.Trigger {
				trigger := publicTriggerOf(t, app, uuid.New())
				grantOn(t, app, trigger, viewer, permission)
				app.SetJWTAuth(viewer)
				return trigger
			}})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := testutil.NewTestApp()
			trigger := tc.arrange(t, app, uuid.New())
			arrangeOwnerFields(t, app, trigger)
			assertOwnerFields(t, getTriggerJSON(t, app, testAuthz(app), trigger.ID), tc.privileged)
		})
	}
}

func TestTriggerHandler_Get_FailedRightsLookupHidesOwnerFields(t *testing.T) {
	app := testutil.NewTestApp()
	viewer := uuid.New()
	trigger := publicTriggerOf(t, app, uuid.New())
	grantOn(t, app, trigger, viewer, domain.PermissionRead)
	arrangeOwnerFields(t, app, trigger)
	app.SetJWTAuth(viewer)

	flaky := &flakyAccessRepo{MockTriggerAccessRepository: app.TriggerAccessRepo, ok: 1}
	authz := service.NewAuthorizationService(app.TriggerRepo, flaky)

	assertOwnerFields(t, getTriggerJSON(t, app, authz, trigger.ID), false)
}
