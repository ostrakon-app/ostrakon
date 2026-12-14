package handler_test

import (
	"context"
	"net/http"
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
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// tenantPayload is the wire shape asserted by these tests. It is local rather
// than dto.TenantResponse on purpose: the test pins the JSON contract the web
// organizations pages read, not the Go struct.
type tenantPayload struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Color        string `json:"color"`
	TriggerCount int    `json:"trigger_count"`
}

// newTenantFixture wires the tenant handler on top of the mock repositories and
// seeds one tenant owned by the returned account, with a colour and a trigger
// count set on the domain entity. The account is on the pro plan so the create
// cases are not blocked by the free plan's single-tenant limit.
func newTenantFixture(t *testing.T) (*testutil.TestApp, *domain.Account, *domain.Tenant) {
	t.Helper()

	app := testutil.NewTestApp()
	account := factory.ValidAccountWithPlan(domain.PlanPremium)
	require.NoError(t, app.AccountRepo.Create(context.Background(), account))

	tenant := factory.NewTenantBuilder().
		WithOwnerID(account.ID).
		WithColor("#6366f1").
		WithTriggerCount(3).
		Build()
	require.NoError(t, app.TenantRepo.Create(context.Background(), tenant))
	require.NoError(t, app.TenantMemberRepo.Create(context.Background(), factory.OwnerMember(tenant.ID, account.ID)))

	tenantService := service.NewTenantService(app.TenantRepo, app.TenantMemberRepo, app.TenantInvitationRepo, app.AccountRepo)
	tenantHandler := handler.NewTenantHandler(tenantService)

	app.RegisterProtectedRoute(http.MethodGet, "/tenants", tenantHandler.List)
	app.RegisterProtectedRoute(http.MethodGet, "/tenants/:id", tenantHandler.Get)
	app.RegisterProtectedRoute(http.MethodPost, "/tenants", tenantHandler.Create)
	app.RegisterProtectedRoute(http.MethodPatch, "/tenants/:id", tenantHandler.Update)

	return app, account, tenant
}

func TestTenantRoutes_ExposeColorAndTriggerCount(t *testing.T) {
	const (
		wantColor = "#6366f1"
		wantCount = 3
	)

	app, account, tenant := newTenantFixture(t)

	cases := []struct {
		name   string
		path   string
		decode func(t *testing.T, resp *http.Response) tenantPayload
	}{
		{
			name: "list",
			path: "/tenants",
			decode: func(t *testing.T, resp *http.Response) tenantPayload {
				var payloads []tenantPayload
				testutil.ParseJSONResponse(t, resp, &payloads)
				require.Len(t, payloads, 1)
				return payloads[0]
			},
		},
		{
			name: "detail",
			path: "/tenants/" + tenant.ID.String(),
			decode: func(t *testing.T, resp *http.Response) tenantPayload {
				var payload tenantPayload
				testutil.ParseJSONResponse(t, resp, &payload)
				return payload
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app.SetJWTAuth(account.ID)

			resp := app.PerformRequestNoError(testutil.NewGetRequest(tc.path))
			defer resp.Body.Close()

			testutil.AssertStatus(t, http.StatusOK, resp)

			got := tc.decode(t, resp)
			assert.Equal(t, tenant.ID.String(), got.ID)
			assert.Equal(t, wantColor, got.Color)
			assert.Equal(t, wantCount, got.TriggerCount)
		})
	}
}

// TestTenantRoutes_ListCarriesCallerRole pins the role the web reads from the
// list instead of fetching every tenant: the caller's own role in each tenant,
// obtained without a per-tenant lookup.
func TestTenantRoutes_ListCarriesCallerRole(t *testing.T) {
	ctx := context.Background()
	app, account, owned := newTenantFixture(t)

	other := factory.ValidAccount()
	require.NoError(t, app.AccountRepo.Create(ctx, other))

	roles := map[string]domain.TenantRole{owned.ID.String(): domain.TenantRoleOwner}
	for _, role := range []domain.TenantRole{domain.TenantRoleAdmin, domain.TenantRoleMember, domain.TenantRoleViewer} {
		tenant := factory.ValidTenant(other.ID)
		require.NoError(t, app.TenantRepo.Create(ctx, tenant))
		require.NoError(t, app.TenantMemberRepo.Create(ctx, factory.OwnerMember(tenant.ID, other.ID)))
		require.NoError(t, app.TenantMemberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, role)))
		app.TenantRepo.AddMembership(account.ID, tenant.ID)
		roles[tenant.ID.String()] = role
	}

	app.SetJWTAuth(account.ID)
	resp := app.PerformRequestNoError(testutil.NewGetRequest("/tenants"))
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)

	var payloads []struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	}
	testutil.ParseJSONResponse(t, resp, &payloads)

	require.Len(t, payloads, len(roles))
	for _, p := range payloads {
		assert.Equal(t, string(roles[p.ID]), p.Role, "tenant %s", p.ID)
	}
	assert.Zero(t, app.TenantRepo.GetByIDCalls)
	assert.Zero(t, app.TenantMemberRepo.GetMembershipCalls)
	assert.Equal(t, 1, app.TenantMemberRepo.GetByAccountIDCalls)
}

// TestTenantRoutes_ListEmpty keeps an account without tenants on a JSON array.
func TestTenantRoutes_ListEmpty(t *testing.T) {
	app, _, _ := newTenantFixture(t)
	lonely := factory.ValidAccount()
	require.NoError(t, app.AccountRepo.Create(context.Background(), lonely))

	app.SetJWTAuth(lonely.ID)
	resp := app.PerformRequestNoError(testutil.NewGetRequest("/tenants"))
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)

	var payloads []tenantPayload
	testutil.ParseJSONResponse(t, resp, &payloads)
	assert.NotNil(t, payloads)
	assert.Empty(t, payloads)
}

// TestTenantRoutes_ColorWritePath covers the write side of the colour: it is
// accepted on create and update, persisted, and rejected with 400 when it is
// not a #rrggbb hex value. An empty string clears it (BEC-298).
func TestTenantRoutes_ColorWritePath(t *testing.T) {
	const (
		validColor = "#22c55e"
		badColor   = "red"
	)

	app, account, tenant := newTenantFixture(t)

	valid := validColor
	bad := badColor
	empty := ""

	cases := []struct {
		name       string
		method     string
		path       string
		body       any
		wantStatus int
		wantColor  string
	}{
		{
			name:       "create persists a hex color",
			method:     http.MethodPost,
			path:       "/tenants",
			body:       dto.CreateTenantRequest{Name: "Colored Org", Slug: "colored-" + uuid.NewString()[:8], Color: validColor},
			wantStatus: http.StatusCreated,
			wantColor:  validColor,
		},
		{
			name:       "create rejects a malformed color",
			method:     http.MethodPost,
			path:       "/tenants",
			body:       dto.CreateTenantRequest{Name: "Bad Color Org", Slug: "bad-" + uuid.NewString()[:8], Color: badColor},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "update persists a hex color",
			method:     http.MethodPatch,
			path:       "/tenants/" + tenant.ID.String(),
			body:       dto.UpdateTenantRequest{Color: &valid},
			wantStatus: http.StatusOK,
			wantColor:  validColor,
		},
		{
			name:       "update clears the color with an empty string",
			method:     http.MethodPatch,
			path:       "/tenants/" + tenant.ID.String(),
			body:       dto.UpdateTenantRequest{Color: &empty},
			wantStatus: http.StatusOK,
			wantColor:  "",
		},
		{
			name:       "update rejects a malformed color",
			method:     http.MethodPatch,
			path:       "/tenants/" + tenant.ID.String(),
			body:       dto.UpdateTenantRequest{Color: &bad},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app.SetJWTAuth(account.ID)

			req := testutil.NewRequest(tc.method, tc.path, testutil.JSONBody(t, tc.body))
			resp := app.PerformRequestNoError(req)
			defer resp.Body.Close()

			testutil.AssertStatus(t, tc.wantStatus, resp)

			if tc.wantStatus == http.StatusBadRequest {
				testutil.AssertErrorResponse(t, resp, "invalid_request")
				return
			}

			var payload tenantPayload
			testutil.ParseJSONResponse(t, resp, &payload)
			assert.Equal(t, tc.wantColor, payload.Color)
		})
	}
}

// TestTenantRoutes_DeleteNameConflict covers BEC-184: a transfer whose trigger
// names collide with the owner's own is a 409 carrying the colliding names,
// not an opaque 500.
func TestTenantRoutes_DeleteNameConflict(t *testing.T) {
	app, account, tenant := newTenantFixture(t)
	tenantHandler := handler.NewTenantHandler(service.NewTenantService(app.TenantRepo, app.TenantMemberRepo, app.TenantInvitationRepo, app.AccountRepo))
	app.RegisterProtectedRoute(http.MethodDelete, "/tenants/:id", tenantHandler.Delete)
	app.SetJWTAuth(account.ID)

	app.TenantRepo.DeleteWithTriggersErr = &port.TransferNameConflictError{Names: []string{"signups", "deploys"}}

	resp := app.PerformRequestNoError(testutil.NewRequest(http.MethodDelete, "/tenants/"+tenant.ID.String(), testutil.JSONBody(t, dto.DeleteTenantRequest{TransferTriggers: true})))
	defer resp.Body.Close()

	testutil.AssertStatus(t, http.StatusConflict, resp)
	var body dto.TriggerNameConflictResponse
	testutil.ParseJSONResponse(t, resp, &body)
	assert.Equal(t, "trigger_name_conflict", body.Error)
	assert.Equal(t, []string{"signups", "deploys"}, body.Names)
}

// TestTenantRoutes_CreateInvitationExpiresIn covers OST-408: expires_in is in
// hours, omitted or 0 means the 7 day default, and anything outside 1..720 is
// a 400 instead of a quasi-permanent invitation.
func TestTenantRoutes_CreateInvitationExpiresIn(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantCode  int
		wantHours int
	}{
		{"omitted", `{"role":"member"}`, http.StatusCreated, 168},
		{"zero", `{"role":"member","expires_in":0}`, http.StatusCreated, 168},
		{"min", `{"role":"member","expires_in":1}`, http.StatusCreated, 1},
		{"max", `{"role":"member","expires_in":720}`, http.StatusCreated, 720},
		{"above max", `{"role":"member","expires_in":721}`, http.StatusBadRequest, 0},
		{"seconds misuse", `{"role":"member","expires_in":604800}`, http.StatusBadRequest, 0},
		{"negative", `{"role":"member","expires_in":-1}`, http.StatusBadRequest, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, account, tenant := newTenantFixture(t)
			tenantHandler := handler.NewTenantHandler(service.NewTenantService(app.TenantRepo, app.TenantMemberRepo, app.TenantInvitationRepo, app.AccountRepo))
			app.RegisterProtectedRoute(http.MethodPost, "/tenants/:id/invitations", tenantHandler.CreateInvitation)
			app.SetJWTAuth(account.ID)

			req := testutil.NewRequest(http.MethodPost, "/tenants/"+tenant.ID.String()+"/invitations", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp := app.PerformRequestNoError(req)
			defer resp.Body.Close()

			testutil.AssertStatus(t, tc.wantCode, resp)
			if tc.wantCode != http.StatusCreated {
				var body dto.ErrorResponse
				testutil.ParseJSONResponse(t, resp, &body)
				assert.Equal(t, "invalid_request", body.Error)
				return
			}
			var body dto.TenantInvitationResponse
			testutil.ParseJSONResponse(t, resp, &body)
			assert.WithinDuration(t, time.Now().Add(time.Duration(tc.wantHours)*time.Hour), body.ExpiresAt, time.Minute)
		})
	}
}
