package handler_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/handler"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testutil"
)

// newFailClosedHandler builds an SSE handler whose trigger service resolves
// access without the authorization service (ownership, grant, public), so the
// handler's own authorization service can be left out or made to fail on its own.
func newFailClosedHandler(testApp *testutil.TestApp, authz *service.AuthorizationService) (*handler.SSEHandler, *sse.Manager) {
	manager := sse.NewManager(config.SSEConfig{
		MaxClients:        10,
		MaxClientsPerUser: 10,
		ClientBufferSize:  4,
		HeartbeatInterval: time.Hour,
	})
	triggerService := service.NewTriggerService(testApp.TriggerRepo, testApp.AccountRepo)
	triggerService.WithTriggerAccessRepo(testApp.TriggerAccessRepo)
	return handler.NewSSEHandler(manager, triggerService, authz), manager
}

// failingGetAccess fails the grant lookup of the authorization service only: the
// trigger service, which opens the stream, keeps resolving access.
type failingGetAccess struct {
	*mock.MockTriggerAccessRepository
}

func (failingGetAccess) GetAccess(context.Context, uuid.UUID, string, uuid.UUID) (*domain.TriggerAccess, error) {
	return nil, errors.New("db down")
}

func assertSanitized(t *testing.T, next func() string, emitter uuid.UUID) {
	t.Helper()
	check := func(raw string) {
		assert.NotContains(t, raw, "_source_ip")
		assert.NotContains(t, raw, emitter.String())
		assert.NotContains(t, raw, "auth_type")
	}
	check(next())
	check(next())
}

// TestSSEHandler_StreamTrigger_FailsClosed covers BEC-223: without a positive
// privileged access the stream gets the anonymous payload.
func TestSSEHandler_StreamTrigger_FailsClosed(t *testing.T) {
	t.Run("authorization service not wired", func(t *testing.T) {
		testApp := testutil.NewTestApp()
		sseHandler, manager := newFailClosedHandler(testApp, nil)
		ownerID, emitter := uuid.New(), uuid.New()

		trigger := factory.NewTriggerBuilder().WithAccountID(ownerID).AsPublic().Build()
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

		withStreamTrigger(t, testApp, sseHandler, jwtAuth(ownerID), trigger.ID, func(next func() string) {
			manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			manager.Distribute(trigger.ID, leakyBatch(trigger.ID, emitter))
			assertSanitized(t, next, emitter)
		})
	})

	t.Run("authorization lookup fails", func(t *testing.T) {
		testApp := testutil.NewTestApp()
		authz := service.NewAuthorizationService(testApp.TriggerRepo, failingGetAccess{testApp.TriggerAccessRepo}).
			WithTenantMemberRepo(testApp.TenantMemberRepo)
		sseHandler, manager := newFailClosedHandler(testApp, authz)
		granteeID, emitter := uuid.New(), uuid.New()

		trigger := factory.NewTriggerBuilder().AsPublic().Build()
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
		require.NoError(t, testApp.TriggerAccessRepo.Grant(context.Background(),
			domain.NewTriggerAccess(trigger.ID, domain.SubjectTypeAccount, granteeID, []string{domain.PermissionRead, domain.PermissionStats}, trigger.CreatedBy)))

		withStreamTrigger(t, testApp, sseHandler, jwtAuth(granteeID), trigger.ID, func(next func() string) {
			manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			manager.Distribute(trigger.ID, leakyBatch(trigger.ID, emitter))
			assertSanitized(t, next, emitter)
		})
	})

	t.Run("owner with the service wired keeps the raw payload", func(t *testing.T) {
		testApp := testutil.NewTestApp()
		authz := service.NewAuthorizationService(testApp.TriggerRepo, testApp.TriggerAccessRepo).
			WithTenantMemberRepo(testApp.TenantMemberRepo)
		sseHandler, manager := newFailClosedHandler(testApp, authz)
		ownerID, emitter := uuid.New(), uuid.New()

		trigger := factory.NewTriggerBuilder().WithAccountID(ownerID).AsPublic().Build()
		require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

		withStreamTrigger(t, testApp, sseHandler, jwtAuth(ownerID), trigger.ID, func(next func() string) {
			manager.Distribute(trigger.ID, leakyEvent(trigger.ID, emitter))
			raw := next()
			assert.Contains(t, raw, "_source_ip")
			assert.Contains(t, raw, emitter.String())
		})
	})
}
