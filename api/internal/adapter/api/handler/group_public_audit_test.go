package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

// TestGroupHandler_GeoAndStatsIgnoreForeignPublicTriggers audits BEC-222: group
// stats and geo resolve their triggers from the group's own workspace, so a
// third party's public trigger never feeds them (not even through stale data
// that points it at the group).
func TestGroupHandler_GeoAndStatsIgnoreForeignPublicTriggers(t *testing.T) {
	groupRepo := mock.NewMockGroupRepository()
	triggerRepo := mock.NewMockTriggerRepository()
	eventRepo := mock.NewMockEventRepository()
	groupHandler := newGroupHandler(service.NewGroupService(groupRepo, triggerRepo, eventRepo), eventRepo)

	account := factory.ValidAccount()
	group := domain.NewGroup(account.ID, "prod", "#ff0000", "server")
	require.NoError(t, groupRepo.Create(context.Background(), group))

	own := factory.NewTriggerBuilder().WithAccountID(account.ID).Build()
	own.GroupID = &group.ID
	foreign := factory.NewTriggerBuilder().WithAccountID(uuid.New()).AsPublic().Build()
	foreign.GroupID = &group.ID
	require.NoError(t, triggerRepo.Create(context.Background(), own))
	require.NoError(t, triggerRepo.Create(context.Background(), foreign))

	testApp := testutil.NewTestApp()
	testApp.SetJWTAuth(account.ID)
	testApp.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", groupHandler.GetGeo)

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
	defer resp.Body.Close()
	testutil.AssertStatus(t, http.StatusOK, resp)
	assert.Equal(t, []uuid.UUID{own.ID}, eventRepo.LastGeoQuery.TriggerIDs)

	// A foreign account cannot read the group at all, public trigger or not.
	other := testutil.NewTestApp()
	other.SetJWTAuth(uuid.New())
	other.RegisterProtectedRoute(http.MethodGet, "/groups/:id/geo", groupHandler.GetGeo)
	resp2 := other.PerformRequestNoError(testutil.NewGetRequest("/groups/" + group.ID.String() + "/geo"))
	defer resp2.Body.Close()
	testutil.AssertStatus(t, http.StatusNotFound, resp2)
}
