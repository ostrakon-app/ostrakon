//go:build integration

package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BEC-367: the per-trigger schema (GET /triggers/:id/metadata) carries the same
// per key stats as the scoped one, from the same SQL, over the same sample as its types.

func TestEventRepository_GetMetadataSchemaWithStats(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec367stats")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	id, other, empty := mk("one"), mk("other"), mk("empty")

	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{
		scopedMetaEvent(id, time.Minute, `{"plan":"free","n":1,"_geo_country":"FR"}`),
		scopedMetaEvent(id, time.Minute, `{"plan":"free","n":"1"}`),
		scopedMetaEvent(id, time.Minute, `{"plan":"pro","n":null}`),
		scopedMetaEvent(id, time.Minute, `{}`),
		scopedMetaEvent(id, 40*24*time.Hour, `{"stale":true,"plan":"ancient"}`), // the per-trigger schema has no window
		scopedMetaEvent(other, time.Minute, `{"plan":"other"}`),
	}))

	fields, total, err := repo.GetMetadataSchemaWithStats(ctx, id)
	require.NoError(t, err)
	by := schemaStatsByKey(fields)

	assert.Equal(t, int64(5), total, "all-time count of the trigger, like GetMetadataSchema")
	assert.Equal(t, port.MetadataField{Key: "plan", Type: "string", Present: 4, Distinct: 3}, by["plan"], "free, pro and the old value")
	assert.Equal(t, port.MetadataField{Key: "n", Type: "null", Present: 3, Distinct: 3}, by["n"], "1, \"1\" and null; smallest type")
	assert.Equal(t, port.MetadataField{Key: "_geo_country", Type: "string", Present: 1, Distinct: 1}, by["_geo_country"])
	assert.Equal(t, port.MetadataField{Key: "stale", Type: "boolean", Present: 1, Distinct: 1}, by["stale"])
	assert.Len(t, fields, 4)

	// Same keys, types and total as the schema without stats.
	plain, plainTotal, err := repo.GetMetadataSchema(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, plainTotal, total)
	types := func(fs []port.MetadataField) map[string]string {
		m := map[string]string{}
		for _, f := range fs {
			m[f.Key] = f.Type
		}
		return m
	}
	assert.Equal(t, types(plain), types(fields))

	// Same stats as the scoped schema on that trigger over an open window.
	scoped, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{
		TriggerIDs: []uuid.UUID{id}, Since: time.Now().Add(-365 * 24 * time.Hour).UTC().Format(time.RFC3339Nano)})
	require.NoError(t, err)
	assert.Equal(t, scoped.Fields, fields)

	t.Run("trigger without events", func(t *testing.T) {
		fields, total, err := repo.GetMetadataSchemaWithStats(ctx, empty)
		require.NoError(t, err)
		assert.Empty(t, fields)
		assert.Zero(t, total)
	})
}

func TestEventRepository_GetMetadataSchemaWithStats_SampleAndCap(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec367cap")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	id := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "cap", domain.VisibilityPrivate).ID

	// 1500 events with 1500 distinct ids: only the 1000 most recent are sampled.
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT now() - g * interval '1 second', $1, jsonb_build_object('id', 'i' || g, 'same', 'x') || CASE WHEN g > 1000 THEN '{"beyond":1}'::jsonb ELSE '{}'::jsonb END,
		       now() + interval '60 days'
		FROM generate_series(1, 1500) g`, id)
	require.NoError(t, err)

	fields, total, err := repo.GetMetadataSchemaWithStats(ctx, id)
	require.NoError(t, err)
	by := schemaStatsByKey(fields)
	assert.Equal(t, int64(1500), total)
	assert.Equal(t, int64(1000), by["id"].Present, "present over the sample, not the whole trigger")
	assert.Equal(t, int64(port.MaxScopedDistinct), by["id"].Distinct)
	assert.False(t, by["id"].DistinctCapped, "exactly the cap is not above it")
	assert.NotContains(t, by, "beyond")
	assert.Equal(t, int64(1), by["same"].Distinct)
}

// 100000 events on one trigger, 20 keys: cost of the schema with stats next to the
// one without. Loose assertion; the measured p50 is logged.
func TestEventRepository_GetMetadataSchemaWithStats_RealisticVolume(t *testing.T) {
	if testing.Short() {
		t.Skip("volume test")
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec367vol")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	id := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "vol", domain.VisibilityPrivate).ID

	_, err := db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT now() - g * interval '1 second', $1,
		       jsonb_build_object(
		         'const', 'x', 'flag', g % 2 = 0,
		         'env', (ARRAY['prod','staging','dev'])[1 + g % 3],
		         'plan', (ARRAY['free','pro','team','ent'])[1 + g % 4],
		         'country', 'c' || (g % 50), 'browser', 'b' || (g % 12),
		         'version', 'v' || (g % 200), 'page', '/p/' || (g % 500),
		         'user', 'u' || (g * 7) % 5000, 'session', md5(g::text),
		         'request_id', md5(random()::text), 'count', g % 1000,
		         'price', (g % 97) * 1.5, 'tags', jsonb_build_array('t' || (g % 5)),
		         'geo', jsonb_build_object('lat', g % 90),
		         'maybe_null', CASE WHEN g % 3 = 0 THEN NULL END,
		         'ua', 'Mozilla/' || (g % 30),
		         '_source_ip', '10.0.' || (g % 255) || '.1', '_geo_country', 'C' || (g % 30)),
		       now() + interval '60 days'
		FROM generate_series(1, 100000) g`, id)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, "ANALYZE events")
	require.NoError(t, err)

	p50 := func(run func() error) time.Duration {
		var runs []time.Duration
		for i := 0; i < 9; i++ {
			start := time.Now()
			require.NoError(t, run())
			runs = append(runs, time.Since(start))
		}
		slices.Sort(runs)
		return runs[len(runs)/2]
	}
	var fields []port.MetadataField
	var total int64
	plain := p50(func() (err error) { _, _, err = repo.GetMetadataSchema(ctx, id); return })
	withStats := p50(func() (err error) { fields, total, err = repo.GetMetadataSchemaWithStats(ctx, id); return })
	t.Logf("trigger of %d events, sample of %d, %d keys: p50 without stats %v, with stats %v", total, port.SchemaSamplePerTrigger, len(fields), plain, withStats)

	by := schemaStatsByKey(fields)
	assert.Equal(t, int64(100000), total)
	assert.Len(t, fields, 19)
	assert.Equal(t, int64(1000), by["const"].Present)
	assert.Equal(t, int64(1), by["const"].Distinct)
	assert.Equal(t, int64(50), by["country"].Distinct)
	assert.Equal(t, int64(2), by["flag"].Distinct)
	assert.Equal(t, int64(1000), by["session"].Distinct, "1000 sampled events, 1000 values: the cap, not above it")
	assert.False(t, by["session"].DistinctCapped)
	assert.Less(t, withStats, 2*time.Second)
}
