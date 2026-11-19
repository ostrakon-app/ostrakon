//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// TestEventRepository_GetGeoStats_MultipleTriggers covers BEC-179: the geo
// aggregation runs over a list of trigger ids (a group), counting only those
// triggers, and keeps the metadata filter and non-numeric _geo_lat guard.
func TestEventRepository_GetGeoStats_MultipleTriggers(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "geo-multi")
	newTrigger := func(name string) *domain.Trigger {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate)
	}
	t1, t2, other := newTrigger("geo-1"), newTrigger("geo-2"), newTrigger("geo-other")

	now := time.Now()
	event := func(triggerID uuid.UUID, meta string) *domain.Event {
		return &domain.Event{Time: now.Add(-time.Minute), TriggerID: triggerID, Metadata: json.RawMessage(meta), ExpiresAt: now.Add(time.Hour)}
	}
	require.NoError(t, eventRepo.BulkInsert(ctx, []*domain.Event{
		event(t1.ID, `{"_geo_country":"FR","_geo_city":"Rennes","_geo_lat":48.1,"_geo_lon":-1.6,"page":"/home"}`),
		event(t1.ID, `{"_geo_country":"FR","_geo_city":"Rennes","_geo_lat":48.1,"_geo_lon":-1.6,"page":"/about"}`),
		event(t2.ID, `{"_geo_country":"FR","_geo_city":"Rennes","_geo_lat":48.1,"_geo_lon":-1.6,"page":"/home"}`),
		event(t2.ID, `{"_geo_country":"US","_geo_city":"Austin","_geo_lat":30.2,"_geo_lon":-97.7,"page":"/home"}`),
		// non-numeric lat must not abort the query
		event(t2.ID, `{"_geo_country":"US","_geo_city":"Broken","_geo_lat":"oops","_geo_lon":1,"page":"/home"}`),
		// trigger outside the list must be ignored
		event(other.ID, `{"_geo_country":"DE","_geo_city":"Berlin","_geo_lat":52.5,"_geo_lon":13.4}`),
	}))

	ids := []uuid.UUID{t1.ID, t2.ID}
	to := now.Add(time.Minute).Format(time.RFC3339)

	t.Run("aggregates across the listed triggers", func(t *testing.T) {
		res, err := eventRepo.GetGeoStats(ctx, port.GeoQuery{TriggerIDs: ids, From: "now-1h", To: to})
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"FR": 3, "US": 2}, res.Countries)
		counts := map[string]int64{}
		for _, c := range res.Cities {
			counts[c.Name] = c.Count
		}
		assert.Equal(t, map[string]int64{"Rennes": 3, "Austin": 1}, counts)
	})

	t.Run("applies the metadata filter", func(t *testing.T) {
		res, err := eventRepo.GetGeoStats(ctx, port.GeoQuery{
			TriggerIDs: ids, From: "now-1h", To: to,
			Filter: map[string]interface{}{"page": "/about"},
		})
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"FR": 1}, res.Countries)
		require.Len(t, res.Cities, 1)
		assert.Equal(t, "Rennes", res.Cities[0].Name)
	})

	t.Run("empty list returns an empty result", func(t *testing.T) {
		res, err := eventRepo.GetGeoStats(ctx, port.GeoQuery{From: "now-1h", To: "now"})
		require.NoError(t, err)
		assert.Empty(t, res.Countries)
		assert.Empty(t, res.Cities)
	})
}
