package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/ostrakon-app/ostrakon/api/internal/adapter/api"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// displayNameFixture is the full router (auth + tenant handlers) with a tenant
// of three members, an outsider and a tenant invitation, to exercise where the
// display name is, and is not, exposed.
type displayNameFixture struct {
	router      *api.Router
	jwtService  *service.JWTService
	accountRepo *mock.MockAccountRepository
	ownerKey    string
	tenant      *domain.Tenant
	owner       *domain.Account
	member      *domain.Account
	outsider    *domain.Account
	invitation  *domain.TenantInvitation
}

func newDisplayNameFixture(t *testing.T) *displayNameFixture {
	t.Helper()
	ctx := context.Background()
	cfg := testAuthConfig()

	accountRepo := mock.NewMockAccountRepository()
	tenantRepo := mock.NewMockTenantRepository()
	memberRepo := mock.NewMockTenantMemberRepository()
	invitationRepo := mock.NewMockTenantInvitationRepository()

	owner := factory.ValidAccount()
	member := factory.ValidAccount()
	outsider := factory.ValidAccount()
	for _, a := range []*domain.Account{owner, member, outsider} {
		require.NoError(t, accountRepo.Create(ctx, a))
	}

	tenant := factory.ValidTenant(owner.ID)
	require.NoError(t, tenantRepo.Create(ctx, tenant))
	require.NoError(t, memberRepo.Create(ctx, factory.OwnerMember(tenant.ID, owner.ID)))
	require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, member.ID, domain.TenantRoleMember)))

	invitation := factory.ValidTenantInvitation(tenant.ID, owner.ID)
	require.NoError(t, invitationRepo.Create(ctx, invitation))

	apiKeyRepo := mock.NewMockAPIKeyRepository()
	ownerKey := "sk_test_display_name"
	require.NoError(t, apiKeyRepo.Create(ctx, factory.NewAPIKeyBuilder().
		WithAccountID(owner.ID).
		WithKeyHash(service.HashSHA256(ownerKey)).
		Build()))

	jwtService := service.NewJWTService(cfg)
	authService := service.NewAuthService(accountRepo, mock.NewMockRefreshTokenRepository(), jwtService, cfg)
	tenantService := service.NewTenantService(tenantRepo, memberRepo, invitationRepo, accountRepo)

	router := api.NewRouter(api.RouterConfig{
		AuthMiddleware: middleware.NewAuthMiddleware(jwtService, apiKeyRepo, accountRepo),
		RateLimiter:    middleware.NewRateLimiter(nil),
		AuthHandler:    handler.NewAuthHandler(authService),
		TenantHandler:  handler.NewTenantHandler(tenantService),
	})
	t.Cleanup(router.Stop)

	return &displayNameFixture{
		router:      router,
		jwtService:  jwtService,
		accountRepo: accountRepo,
		ownerKey:    ownerKey,
		tenant:      tenant,
		owner:       owner,
		member:      member,
		outsider:    outsider,
		invitation:  invitation,
	}
}

// do sends a request, authenticated as account when it is not nil.
func (f *displayNameFixture) do(t *testing.T, method, path, body string, account *domain.Account) (int, string) {
	t.Helper()
	req := testutil.NewRequest(method, path, strings.NewReader(body))
	if account != nil {
		token, err := f.jwtService.Generate(account.ID, domain.PlanFree)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := f.router.App().Test(req, -1)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

func (f *displayNameFixture) setName(t *testing.T, account *domain.Account, name string) {
	t.Helper()
	status, body := f.do(t, http.MethodPatch, "/api/v1/auth/me", `{"display_name":`+jsonString(name)+`}`, account)
	require.Equal(t, http.StatusOK, status, body)
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestUpdateMeDisplayName(t *testing.T) {
	t.Run("sets, trims and exposes the name on GET /auth/me", func(t *testing.T) {
		f := newDisplayNameFixture(t)

		status, body := f.do(t, http.MethodPatch, "/api/v1/auth/me", `{"display_name":"  Alice B.  "}`, f.owner)
		require.Equal(t, http.StatusOK, status, body)
		assert.JSONEq(t, `"Alice B."`, gjson(t, body, "display_name"))

		status, body = f.do(t, http.MethodGet, "/api/v1/auth/me", "", f.owner)
		require.Equal(t, http.StatusOK, status, body)
		assert.JSONEq(t, `"Alice B."`, gjson(t, body, "display_name"))
	})

	t.Run("accepts 20 multi-byte characters", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		name := strings.Repeat("é", domain.MaxDisplayNameLength)
		status, body := f.do(t, http.MethodPatch, "/api/v1/auth/me", `{"display_name":`+jsonString(name)+`}`, f.owner)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("clears with an empty string", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		f.setName(t, f.owner, "Alice")

		status, body := f.do(t, http.MethodPatch, "/api/v1/auth/me", `{"display_name":""}`, f.owner)
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, "display_name")

		status, body = f.do(t, http.MethodGet, "/api/v1/auth/me", "", f.owner)
		require.Equal(t, http.StatusOK, status)
		assert.NotContains(t, body, "display_name")
	})

	t.Run("rejects invalid names", func(t *testing.T) {
		for name, body := range map[string]string{
			"too long":             `{"display_name":"` + strings.Repeat("a", domain.MaxDisplayNameLength+1) + `"}`,
			"too long multi-byte":  `{"display_name":"` + strings.Repeat("é", domain.MaxDisplayNameLength+1) + `"}`,
			"whitespace only":      `{"display_name":"   "}`,
			"forbidden character":  `{"display_name":"a@b"}`,
			"control character":    `{"display_name":"a\u0000b"}`,
			"newline":              `{"display_name":"a\nb"}`,
			"markup":               `{"display_name":"<b>"}`,
			"wrong type":           `{"display_name":12}`,
			"unknown field":        `{"display_name":"Alice","plan":"pro"}`,
			"missing display_name": `{}`,
			"null is not a clear":  `{"display_name":null}`,
			"only unknown field":   `{"name":"Alice"}`,
			"array body":           `[]`,
		} {
			f := newDisplayNameFixture(t)
			status, resp := f.do(t, http.MethodPatch, "/api/v1/auth/me", body, f.owner)
			assert.Equal(t, http.StatusBadRequest, status, "%s: %s", name, resp)
			status, resp = f.do(t, http.MethodGet, "/api/v1/auth/me", "", f.owner)
			assert.Equal(t, http.StatusOK, status)
			assert.NotContains(t, resp, "display_name", "%s must not have stored anything", name)
		}
	})

	t.Run("is JWT only: an API key is refused", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		req := testutil.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"display_name":"Alice"}`))
		req.Header.Set("X-API-Key", f.ownerKey)
		resp, err := f.router.App().Test(req, -1)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)

		_, body := f.do(t, http.MethodGet, "/api/v1/auth/me", "", f.owner)
		assert.NotContains(t, body, "display_name", "nothing was stored")
	})

	t.Run("requires authentication", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		status, _ := f.do(t, http.MethodPatch, "/api/v1/auth/me", `{"display_name":"Alice"}`, nil)
		assert.Equal(t, http.StatusUnauthorized, status)
	})
}

func TestDisplayNameExposure(t *testing.T) {
	t.Run("members list shows names to a member, only for accounts that set one", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		f.setName(t, f.owner, "Alice")

		status, body := f.do(t, http.MethodGet, "/api/v1/tenants/"+f.tenant.ID.String()+"/members", "", f.member)
		require.Equal(t, http.StatusOK, status, body)

		var members []map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &members))
		require.Len(t, members, 2)
		for _, m := range members {
			if m["account_id"] == f.owner.ID.String() {
				assert.Equal(t, "Alice", m["display_name"])
			} else {
				_, has := m["display_name"]
				assert.False(t, has, "an account without a name exposes nothing")
			}
		}
	})

	t.Run("a non-member gets neither the list nor any name", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		f.setName(t, f.owner, "Alice")

		status, body := f.do(t, http.MethodGet, "/api/v1/tenants/"+f.tenant.ID.String()+"/members", "", f.outsider)
		assert.Equal(t, http.StatusForbidden, status)
		assert.NotContains(t, body, "Alice")
		assert.NotContains(t, body, "display_name")
	})

	t.Run("invitation preview shows only the inviter display name", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		f.setName(t, f.owner, "Alice")

		status, body := f.do(t, http.MethodGet, "/api/v1/tenants/invitations/"+f.invitation.Token, "", f.outsider)
		require.Equal(t, http.StatusOK, status, body)

		var preview map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &preview))
		assert.Equal(t, "Alice", preview["inviter_display_name"])
		assert.NotContains(t, body, f.owner.ID.String(), "nothing else about the inviter account")
		keys := make([]string, 0, len(preview))
		for k := range preview {
			keys = append(keys, k)
		}
		assert.ElementsMatch(t,
			[]string{"tenant_id", "tenant_name", "tenant_slug", "role", "expires_at", "inviter_display_name"}, keys)
	})

	t.Run("invitation preview omits the field when the inviter set no name", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		status, body := f.do(t, http.MethodGet, "/api/v1/tenants/invitations/"+f.invitation.Token, "", f.outsider)
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, "inviter_display_name")
	})

	t.Run("invitation preview drops the name of an inviter being deleted", func(t *testing.T) {
		f := newDisplayNameFixture(t)
		f.setName(t, f.owner, "Alice")
		now := time.Now()
		f.owner.DeletionRequestedAt = &now

		status, body := f.do(t, http.MethodGet, "/api/v1/tenants/invitations/"+f.invitation.Token, "", f.outsider)
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, "Alice")
	})
}

// gjson returns the raw JSON of a top-level key of a JSON object body.
func gjson(t *testing.T, body, key string) string {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(body), &m))
	return string(m[key])
}
