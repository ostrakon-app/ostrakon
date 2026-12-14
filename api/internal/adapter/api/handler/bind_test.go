package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// rawPost sends a raw body with the given content type through the test app.
func rawRequest(t *testing.T, ta *testutil.TestApp, method, url, contentType, body string) (int, dto.ErrorResponse) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp := ta.PerformRequestNoError(req)
	defer resp.Body.Close()
	var out dto.ErrorResponse
	if resp.StatusCode >= 400 {
		testutil.ParseJSONResponse(t, resp, &out)
	}
	return resp.StatusCode, out
}

// Every DTO family rejects an unknown top-level field with 400 unknown_field. The
// handlers are built without services: the body is bound before any service call.
func TestBindJSON_UnknownFieldRejectedPerDTOFamily(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name     string
		method   string
		route    string
		url      string
		register func(ta *testutil.TestApp) fiber.Handler
		body     string
		field    string
	}{
		{"auth register", http.MethodPost, "/auth/register", "/auth/register",
			func(*testutil.TestApp) fiber.Handler { return handler.NewAuthHandler(nil).Register },
			`{"username":"alice","email":"a@b.c","password":"secret","isPublic":true}`, "isPublic"},
		{"auth login", http.MethodPost, "/auth/login", "/auth/login",
			func(*testutil.TestApp) fiber.Handler { return handler.NewAuthHandler(nil).Login },
			`{"identifier":"alice","password":"secret","isPublic":true}`, "isPublic"},
		{"auth change password", http.MethodPost, "/auth/password", "/auth/password",
			func(*testutil.TestApp) fiber.Handler { return handler.NewAuthHandler(nil).ChangePassword },
			`{"current_password":"a","new_password":"b","extra":1}`, "extra"},
		{"auth refresh", http.MethodPost, "/auth/refresh", "/auth/refresh",
			func(*testutil.TestApp) fiber.Handler { return handler.NewAuthHandler(nil).Refresh },
			`{"refresh_token":"x","extra":1}`, "extra"},
		{"api key create", http.MethodPost, "/keys", "/keys",
			func(*testutil.TestApp) fiber.Handler { return handler.NewAPIKeyHandler(nil).Create },
			`{"name":"k","scopes":[],"expires_at":"x"}`, "expires_at"},
		{"trigger create", http.MethodPost, "/triggers", "/triggers",
			func(*testutil.TestApp) fiber.Handler { return handler.NewTriggerHandler(nil, nil).Create },
			`{"name":"t","icon":"bot"}`, "icon"},
		{"trigger update (tri-state)", http.MethodPatch, "/triggers/:id", "/triggers/" + id,
			func(*testutil.TestApp) fiber.Handler { return handler.NewTriggerHandler(nil, nil).Update },
			`{"slug":null,"client_id":"abc"}`, "client_id"},
		{"trigger update nested public_quota", http.MethodPatch, "/triggers/:id", "/triggers/" + id,
			func(*testutil.TestApp) fiber.Handler { return handler.NewTriggerHandler(nil, nil).Update },
			`{"public_quota":{"hourly_limit":1,"weekly_limit":2}}`, "weekly_limit"},
		{"group create", http.MethodPost, "/groups", "/groups",
			func(*testutil.TestApp) fiber.Handler { return handler.NewGroupHandler(nil, nil).Create },
			`{"name":"g","color":"#fff","icon":"bot","isPublic":true}`, "isPublic"},
		{"group update", http.MethodPatch, "/groups/:id", "/groups/" + id,
			func(*testutil.TestApp) fiber.Handler { return handler.NewGroupHandler(nil, nil).Update },
			`{"name":"g","isPublic":true}`, "isPublic"},
		{"pane create nested config", http.MethodPost, "/panes", "/panes",
			func(*testutil.TestApp) fiber.Handler { return handler.NewPaneHandler(nil).Create },
			`{"name":"p","config":{"viz":"bar","colour":"red"}}`, "colour"},
		{"tenant create", http.MethodPost, "/tenants", "/tenants",
			func(*testutil.TestApp) fiber.Handler { return handler.NewTenantHandler(nil).Create },
			`{"name":"t","logo":"x"}`, "logo"},
		{"tenant update", http.MethodPatch, "/tenants/:id", "/tenants/" + id,
			func(*testutil.TestApp) fiber.Handler { return handler.NewTenantHandler(nil).Update },
			`{"name":"t","logo":"x"}`, "logo"},
		{"tenant delete (optional body)", http.MethodDelete, "/tenants/:id", "/tenants/" + id,
			func(*testutil.TestApp) fiber.Handler { return handler.NewTenantHandler(nil).Delete },
			`{"transfer_triggers":true,"force":true}`, "force"},
		{"trigger sharing grant", http.MethodPost, "/triggers/:id/access", "/triggers/" + id + "/access",
			func(*testutil.TestApp) fiber.Handler { return handler.NewSharingHandler(nil).GrantAccess },
			`{"account_id":"a","permissions":["read"],"note":"x"}`, "note"},
		{"event ingest", http.MethodPost, "/triggers/:id/events", "/triggers/" + id + "/events",
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).Create },
			`{"metadata":{"a":1},"value":1}`, "value"},
		{"event ingest batch item", http.MethodPost, "/triggers/:id/events/batch", "/triggers/" + id + "/events/batch",
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).CreateBatch },
			`{"events":[{"metadata":{"a":1},"value":1}]}`, "value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ta.SetJWTAuth(uuid.New())
			ta.RegisterRoute(tt.method, tt.route, ta.MockAuthRequired(), tt.register(ta))

			status, errResp := rawRequest(t, ta, tt.method, tt.url, "application/json", tt.body)

			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "unknown_field", errResp.Error)
			assert.Contains(t, errResp.Message, `"`+tt.field+`"`)
		})
	}
}

func TestBindJSON_PublicIngestRejectsUnknownField(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name   string
		route  string
		url    string
		body   string
		handle func(ta *testutil.TestApp) fiber.Handler
	}{
		{"by id", "/public/triggers/:id/events", "/public/triggers/" + id + "/events",
			`{"metadata":{"a":1},"isPublic":true}`,
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).CreatePublic }},
		{"by id batch", "/public/triggers/:id/events/batch", "/public/triggers/" + id + "/events/batch",
			`{"events":[],"isPublic":true}`,
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).CreatePublicBatch }},
		{"by slug", "/public/trigger/:slug", "/public/trigger/my-slug",
			`{"metadata":{"a":1},"isPublic":true}`,
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).CreatePublicBySlug }},
		{"by slug batch", "/public/trigger/:slug/batch", "/public/trigger/my-slug/batch",
			`{"events":[],"isPublic":true}`,
			func(ta *testutil.TestApp) fiber.Handler { return setupEventHandler(ta).CreatePublicBatchBySlug }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ta.RegisterPublicRoute(http.MethodPost, tt.route, tt.handle(ta))

			status, errResp := rawRequest(t, ta, http.MethodPost, tt.url, "application/json",
				tt.body)

			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "unknown_field", errResp.Error)
			assert.Contains(t, errResp.Message, `"isPublic"`)
		})
	}
}

// metadata is free-form: arbitrary keys and nesting are accepted, single and batch.
func TestBindJSON_MetadataStaysFreeForm(t *testing.T) {
	const metadata = `{"anything":1,"nested":{"a":{"b":[1,{"c":null}]}},"icon":"x","isPublic":true,"_odd key":"v"}`

	setup := func(t *testing.T) (*testutil.TestApp, string) {
		ta := testutil.NewTestApp()
		ctx := t.Context()
		account := factory.ValidAccount()
		require.NoError(t, ta.AccountRepo.Create(ctx, account))
		trigger := factory.ValidTrigger(account.ID)
		require.NoError(t, ta.TriggerRepo.Create(ctx, trigger))
		ta.SetJWTAuth(account.ID)
		eventService := service.NewEventService(&handlerTestBuffer{}, ta.TriggerRepo, ta.AccountRepo, ta.EventRepo, nil)
		eventHandler := handler.NewEventHandler(eventService)
		ta.RegisterRoute(http.MethodPost, "/triggers/:id/events", ta.MockAuthRequired(), eventHandler.Create)
		ta.RegisterRoute(http.MethodPost, "/triggers/:id/events/batch", ta.MockAuthRequired(), eventHandler.CreateBatch)
		return ta, "/triggers/" + trigger.ID.String() + "/events"
	}

	t.Run("single", func(t *testing.T) {
		ta, url := setup(t)
		status, _ := rawRequest(t, ta, http.MethodPost, url, "application/json", `{"metadata":`+metadata+`}`)
		assert.Equal(t, http.StatusAccepted, status)
	})
	t.Run("batch", func(t *testing.T) {
		ta, url := setup(t)
		status, _ := rawRequest(t, ta, http.MethodPost, url+"/batch", "application/json",
			`{"events":[{"metadata":`+metadata+`},{"metadata":{"x":1}}]}`)
		assert.Equal(t, http.StatusAccepted, status)
	})
	t.Run("metadata-only body of the curl senders", func(t *testing.T) {
		ta, url := setup(t)
		status, _ := rawRequest(t, ta, http.MethodPost, url, "application/json", `{"metadata":{"host":"sekai","status":"ok"}}`)
		assert.Equal(t, http.StatusAccepted, status)
	})
}

// Malformed bodies keep the 400 invalid_request they always had.
func TestBindJSON_InvalidBodiesKeepTheirShape(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{"malformed JSON", "application/json", `{"identifier":`},
		{"empty body", "application/json", ``},
		{"trailing garbage", "application/json", `{"identifier":"x"} garbage`},
		{"second value", "application/json", `{"identifier":"x"}{"identifier":"y"}`},
		{"trailing garbage beats unknown field", "application/json", `{"identifier":"x","bad":1} garbage`},
		{"wrong type", "application/json", `{"identifier":5}`},
		{"no content type", "", `{"identifier":"x"}`},
		{"form content type", "application/x-www-form-urlencoded", `identifier=x`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ta.RegisterPublicRoute(http.MethodPost, "/auth/login", handler.NewAuthHandler(nil).Login)

			status, errResp := rawRequest(t, ta, http.MethodPost, "/auth/login", tt.contentType, tt.body)

			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "invalid_request", errResp.Error)
			assert.Equal(t, "invalid request body", errResp.Message)
		})
	}

	t.Run("trailing whitespace is fine", func(t *testing.T) {
		ta := testutil.NewTestApp()
		ta.RegisterPublicRoute(http.MethodPost, "/auth/login", handler.NewAuthHandler(nil).Login)
		// Empty credentials: reaches the validation after a successful bind.
		status, errResp := rawRequest(t, ta, http.MethodPost, "/auth/login", "application/json; charset=utf-8", "{\"identifier\":\"\"} \n")
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "identifier and password are required", errResp.Message)
	})
}

func TestBindJSON_HostileFieldNameIsCleanedAndTruncated(t *testing.T) {
	ta := testutil.NewTestApp()
	ta.RegisterPublicRoute(http.MethodPost, "/auth/login", handler.NewAuthHandler(nil).Login)

	long := strings.Repeat("a", 5000)
	status, errResp := rawRequest(t, ta, http.MethodPost, "/auth/login", "application/json",
		`{"identifier":"x","bad\u0000\u001b[31m\n`+long+`":1}`)

	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "unknown_field", errResp.Error)
	assert.Less(t, len(errResp.Message), 120)
	assert.NotContains(t, errResp.Message, "\x00")
	assert.NotContains(t, errResp.Message, "\x1b")
	assert.NotContains(t, errResp.Message, "\n")
	assert.True(t, strings.HasPrefix(errResp.Message, `unknown field "bad[31m`), errResp.Message)
}

// `validate` tags are enforced on every bound body: 400 invalid_request naming the
// JSON field and the rule, without Go type names.
func TestBindJSON_ValidateTagsEnforced(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name    string
		body    string
		message string
	}{
		{"missing required", `{"permissions":["read"]}`, `field "account_id" is required`},
		{"bad uuid", `{"account_id":"nope","permissions":["read"]}`, `field "account_id" must be a valid UUID`},
		{"empty slice", `{"account_id":"` + id + `","permissions":[]}`, `field "permissions" must have at least 1 item(s)`},
		{"bad element", `{"account_id":"` + id + `","permissions":["read","root"]}`, `field "permissions[1]" must be one of: read stats hit manage`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ta.SetJWTAuth(uuid.New())
			ta.RegisterRoute(http.MethodPost, "/triggers/:id/access", ta.MockAuthRequired(), handler.NewSharingHandler(nil).GrantAccess)

			status, errResp := rawRequest(t, ta, http.MethodPost, "/triggers/"+id+"/access", "application/json", tt.body)

			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "invalid_request", errResp.Error)
			assert.Equal(t, tt.message, errResp.Message)
			assert.NotContains(t, errResp.Message, "GrantAccessRequest")
		})
	}
}

// expires_in_hours on POST /triggers/:id/invitations is bounded to 1..720; omitted or 0
// keeps the 24 hour default.
func TestCreateInvitation_ExpiresInHoursBounds(t *testing.T) {
	cases := []struct {
		name      string
		hours     string
		wantCode  int
		wantHours int
	}{
		{"omitted", ``, http.StatusCreated, 24},
		{"zero", `,"expires_in_hours":0`, http.StatusCreated, 24},
		{"min", `,"expires_in_hours":1`, http.StatusCreated, 1},
		{"max", `,"expires_in_hours":720`, http.StatusCreated, 720},
		{"above max", `,"expires_in_hours":721`, http.StatusBadRequest, 0},
		{"huge", `,"expires_in_hours":2000000000`, http.StatusBadRequest, 0},
		{"negative", `,"expires_in_hours":-1`, http.StatusBadRequest, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ta := testutil.NewTestApp()
			ctx := t.Context()
			account := factory.ValidAccount()
			require.NoError(t, ta.AccountRepo.Create(ctx, account))
			trigger := factory.ValidTrigger(account.ID)
			require.NoError(t, ta.TriggerRepo.Create(ctx, trigger))
			ta.SetJWTAuth(account.ID)
			permissionService := service.NewPermissionService(ta.TriggerRepo, ta.TriggerAccessRepo, ta.TriggerInvitationRepo)
			ta.RegisterRoute(http.MethodPost, "/triggers/:id/invitations", ta.MockAuthRequired(), handler.NewSharingHandler(permissionService).CreateInvitation)

			req := httptest.NewRequest(http.MethodPost, "/triggers/"+trigger.ID.String()+"/invitations",
				strings.NewReader(`{"permissions":["read"]`+tc.hours+`}`))
			req.Header.Set("Content-Type", "application/json")
			resp := ta.PerformRequestNoError(req)
			defer resp.Body.Close()

			testutil.AssertStatus(t, tc.wantCode, resp)
			if tc.wantCode != http.StatusCreated {
				var body dto.ErrorResponse
				testutil.ParseJSONResponse(t, resp, &body)
				assert.Equal(t, "invalid_request", body.Error)
				assert.Contains(t, body.Message, "expires_in_hours")
				return
			}
			var body dto.InvitationResponse
			testutil.ParseJSONResponse(t, resp, &body)
			expiresAt, err := time.Parse(time.RFC3339, body.ExpiresAt)
			require.NoError(t, err)
			assert.WithinDuration(t, time.Now().Add(time.Duration(tc.wantHours)*time.Hour), expiresAt, time.Minute)
		})
	}
}
