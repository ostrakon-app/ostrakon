package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

const publicQuotaLimit = 2

// authIngestQuotaFixture is an EventService wired like production around one
// public trigger of `owner` whose public quota allows publicQuotaLimit events.
type authIngestQuotaFixture struct {
	*authzFixture
	svc     *EventService
	buffer  *capturingBuffer
	quotas  *mock.MockPublicEventQuotaRepository
	tenants *mock.MockTenantRepository
	owner   uuid.UUID
	trigger *domain.Trigger
}

func newAuthIngestQuotaFixture(t *testing.T) *authIngestQuotaFixture {
	t.Helper()
	f := &authIngestQuotaFixture{
		authzFixture: newAuthzFixture(),
		buffer:       newCapturingBuffer(),
		quotas:       mock.NewMockPublicEventQuotaRepository(),
	}
	accounts := mock.NewMockAccountRepository()
	f.owner = seedAccount(accounts, domain.PlanFree).ID
	f.tenants = mock.NewMockTenantRepository()
	f.svc = NewEventService(f.buffer, f.triggers, accounts, mock.NewMockEventRepository(), f.quotas).
		WithTenantRepo(f.tenants).
		WithAuthorizationService(f.authz)
	f.trigger = f.seed(t, factory.PublicTrigger(f.owner))
	require.NoError(t, f.quotas.Upsert(context.Background(), domain.NewPublicEventQuota(f.trigger.ID, publicQuotaLimit, 0)))
	return f
}

func (f *authIngestQuotaFixture) used(t *testing.T) int {
	t.Helper()
	q, err := f.quotas.GetByTriggerID(context.Background(), f.trigger.ID)
	require.NoError(t, err)
	return q.CurrentHourly
}

func batchOf(n int) []json.RawMessage {
	events := make([]json.RawMessage, n)
	for i := range events {
		events[i] = json.RawMessage(`{"page":"/home"}`)
	}
	return events
}

func jwtCtx(account uuid.UUID) context.Context {
	return WithAuthSubject(context.Background(), &domain.AuthContext{AccountID: account, AuthType: domain.AuthTypeJWT})
}

func TestEventService_Ingest_PublicOnlyCallerConsumesPublicQuota(t *testing.T) {
	f := newAuthIngestQuotaFixture(t)
	stranger := uuid.New()
	ctx := jwtCtx(stranger)

	for i := 0; i < publicQuotaLimit; i++ {
		require.NoError(t, f.svc.Ingest(ctx, stranger, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{}))
	}
	assert.Equal(t, publicQuotaLimit, f.used(t))

	err := f.svc.Ingest(ctx, stranger, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{})
	assert.ErrorIs(t, err, ErrQuotaExceeded)
	assert.Len(t, f.buffer.events, publicQuotaLimit)

	// Same counter as the anonymous route: logged-in hits cannot be alternated with anonymous ones.
	err = f.svc.IngestPublic(context.Background(), f.trigger.ID, nil, IngestOptions{})
	assert.ErrorIs(t, err, ErrQuotaExceeded)
}

func TestEventService_IngestBatch_PublicOnlyCallerIsTruncatedLikePublic(t *testing.T) {
	f := newAuthIngestQuotaFixture(t)
	stranger := uuid.New()
	ctx := jwtCtx(stranger)

	accepted, err := f.svc.IngestBatch(ctx, stranger, f.trigger.ID, batchOf(5), domain.AuthTypeJWT, IngestOptions{})
	require.NoError(t, err)
	assert.Equal(t, publicQuotaLimit, accepted)
	assert.Len(t, f.buffer.events, publicQuotaLimit)

	_, err = f.svc.IngestBatch(ctx, stranger, f.trigger.ID, batchOf(1), domain.AuthTypeJWT, IngestOptions{})
	assert.ErrorIs(t, err, ErrQuotaExceeded)

	// A foreign API key scoped on the trigger still reaches it by public visibility only.
	keyCtx := WithAuthSubject(context.Background(), &domain.AuthContext{
		AccountID: stranger, AuthType: domain.AuthTypeAPIKey, Scopes: []string{"trigger:hit:" + f.trigger.ID.String()},
	})
	err = f.svc.Ingest(keyCtx, stranger, f.trigger.ID, nil, domain.AuthTypeAPIKey, IngestOptions{})
	assert.ErrorIs(t, err, ErrQuotaExceeded)
}

func TestEventService_Ingest_PrivilegedCallersSkipPublicQuota(t *testing.T) {
	f := newAuthIngestQuotaFixture(t)
	grantee := uuid.New()
	require.NoError(t, f.access.Grant(context.Background(), factory.ValidTriggerAccess(f.trigger.ID, grantee, f.owner, []string{domain.PermissionHit})))

	tenantID, member := uuid.New(), uuid.New()
	require.NoError(t, f.tenants.Create(context.Background(), factory.NewTenantBuilder().WithID(tenantID).Build()))
	tenantTrigger := f.seed(t, factory.NewTriggerBuilder().AsTenantOwned(tenantID, f.owner).AsPublic().WithAllowPublicEvents(true).Build())
	require.NoError(t, f.members.Create(context.Background(), factory.ValidTenantMember(tenantID, member, domain.TenantRoleMember)))
	require.NoError(t, f.quotas.Upsert(context.Background(), domain.NewPublicEventQuota(tenantTrigger.ID, publicQuotaLimit, 0)))

	ownerKey := &domain.AuthContext{AccountID: f.owner, AuthType: domain.AuthTypeAPIKey, Scopes: []string{"trigger:hit:" + f.trigger.ID.String()}}
	cases := []struct {
		name    string
		ctx     context.Context
		account uuid.UUID
		trigger *domain.Trigger
	}{
		{"owner", jwtCtx(f.owner), f.owner, f.trigger},
		{"grantee", jwtCtx(grantee), grantee, f.trigger},
		{"tenant member", jwtCtx(member), member, tenantTrigger},
		{"owner scoped key", WithAuthSubject(context.Background(), ownerKey), f.owner, f.trigger},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for i := 0; i < publicQuotaLimit+2; i++ {
				require.NoError(t, f.svc.Ingest(tc.ctx, tc.account, tc.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{}))
			}
			accepted, err := f.svc.IngestBatch(tc.ctx, tc.account, tc.trigger.ID, batchOf(5), domain.AuthTypeJWT, IngestOptions{})
			require.NoError(t, err)
			assert.Equal(t, 5, accepted)
		})
	}
	assert.Zero(t, f.used(t))
}

func TestEventService_IngestPublic_QuotaUnchanged(t *testing.T) {
	f := newAuthIngestQuotaFixture(t)
	accepted, err := f.svc.IngestPublicBatch(context.Background(), f.trigger.ID, batchOf(5), IngestOptions{})
	require.NoError(t, err)
	assert.Equal(t, publicQuotaLimit, accepted)
	assert.ErrorIs(t, f.svc.IngestPublic(context.Background(), f.trigger.ID, nil, IngestOptions{}), ErrQuotaExceeded)
}
