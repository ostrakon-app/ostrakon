package handler_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// slowStatsRepo blocks the stats queries until their context ends, like a query
// that holds a pool connection. A query nobody bounds gives up after a safety
// delay with a plain error, so a missing timeout fails the test instead of hanging it.
type slowStatsRepo struct {
	*mock.MockEventRepository
}

func (slowStatsRepo) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
		return errors.New("query was never bounded")
	}
}

func (r slowStatsRepo) GetStats(ctx context.Context, _ port.StatsQuery) (*port.StatsResult, error) {
	return nil, r.wait(ctx)
}

func (r slowStatsRepo) GetStatsByTriggerIDs(ctx context.Context, _ port.GroupStatsQuery) (*port.GroupStatsResult, error) {
	return nil, r.wait(ctx)
}

const testStatsTimeout = 30 * time.Millisecond

func assertStatsTimeout(t *testing.T, resp *http.Response) {
	t.Helper()
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusServiceUnavailable, resp)
	var body testutil.ErrorResponse
	testutil.ParseJSONResponse(t, resp, &body)
	assert.Equal(t, "stats_timeout", body.Error)
	assert.NotEmpty(t, body.Message)
}

func TestEventHandler_GetStats_Timeout(t *testing.T) {
	testApp := testutil.NewTestApp()
	svc := service.NewEventService(nil, testApp.TriggerRepo, testApp.AccountRepo, slowStatsRepo{testApp.EventRepo}, nil).
		WithStatsTimeout(testStatsTimeout)
	eventHandler := handler.NewEventHandler(svc)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	public := factory.PublicTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), public))

	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/triggers/:id/stats", eventHandler.GetStats)
	testApp.RegisterPublicRoute(http.MethodGet, "/public/triggers/:id/stats", eventHandler.GetStatsPublic)

	t.Run("trigger stats", func(t *testing.T) {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/stats"))
		assertStatsTimeout(t, resp)
	})

	t.Run("public trigger stats", func(t *testing.T) {
		resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/public/triggers/" + public.ID.String() + "/stats"))
		assertStatsTimeout(t, resp)
	})
}

func TestGroupHandler_GetStats_Timeout(t *testing.T) {
	groupRepo := mock.NewMockGroupRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := slowStatsRepo{mock.NewMockEventRepository()}
	groupService := service.NewGroupService(groupRepo, triggerRepo, eventRepo).WithStatsTimeout(testStatsTimeout)

	account := factory.ValidAccount()
	group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
	require.NoError(t, groupRepo.Create(context.Background(), group))

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/stats", handler.NewGroupHandler(groupService, eventRepo.MockEventRepository).GetStats)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/stats"))
	assertStatsTimeout(t, resp)
}
