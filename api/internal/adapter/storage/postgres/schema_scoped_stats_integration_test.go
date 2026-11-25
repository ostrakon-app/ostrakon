//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// BEC-359: per key of the scoped schema, present (sampled events holding it) and
// distinct (distinct values, capped at port.MaxScopedDistinct), read in the same
// single query as the types.

func schemaStatsByKey(fields []port.MetadataField) map[string]port.MetadataField {
	out := make(map[string]port.MetadataField, len(fields))
	for _, f := range fields {
		out[f.Key] = f
	}
	return out
}

func TestEventRepository_GetScopedMetadataSchema_PresentAndDistinct(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec359stats")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	a, b := mk("a"), mk("b")
	since := time.Now().Add(-service.MaxScopedMetadataLookback).UTC().Format(time.RFC3339Nano)

	require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{
		scopedMetaEvent(a, time.Minute, `{"plan":"free","n":1,"_geo_country":"FR"}`),
		scopedMetaEvent(a, time.Minute, `{"plan":"free","n":"1"}`),
		scopedMetaEvent(a, time.Minute, `{"plan":"pro","n":null}`),
		scopedMetaEvent(b, time.Minute, `{"plan":"pro","only_b":true,"_geo_country":"FR"}`),
		scopedMetaEvent(b, time.Minute, `{"plan":"team"}`),
		scopedMetaEvent(b, time.Minute, `{}`),
		scopedMetaEvent(a, 40*24*time.Hour, `{"stale":1,"plan":"ancient"}`), // outside the window
	}))

	got, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{a, b}, Since: since})
	require.NoError(t, err)
	by := schemaStatsByKey(got.Fields)

	// trigger and group scopes are both a list of trigger ids at this layer.
	assert.Equal(t, int64(5), by["plan"].Present)
	assert.Equal(t, int64(3), by["plan"].Distinct, "free, pro, team; the stale value is outside the window")
	assert.Equal(t, int64(3), by["n"].Present)
	assert.Equal(t, int64(3), by["n"].Distinct, "1, \"1\" and null are three values")
	assert.Equal(t, int64(2), by["_geo_country"].Present)
	assert.Equal(t, int64(1), by["_geo_country"].Distinct)
	assert.Equal(t, port.MetadataField{Key: "only_b", Type: "boolean", Present: 1, Distinct: 1}, by["only_b"])
	assert.NotContains(t, by, "stale")
	assert.NotContains(t, by, "absent", "an absent key has no entry")
	for _, f := range got.Fields {
		assert.False(t, f.DistinctCapped, f.Key)
	}

	t.Run("one trigger only", func(t *testing.T) {
		res, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{b}, Since: since})
		require.NoError(t, err)
		assert.Equal(t, int64(2), schemaStatsByKey(res.Fields)["plan"].Present)
		assert.Equal(t, int64(2), schemaStatsByKey(res.Fields)["plan"].Distinct)
	})
}

func TestEventRepository_GetScopedMetadataSchema_DistinctIsCapped(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec359cap")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	mk := func(name string) uuid.UUID {
		return newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
	}
	one, two := mk("one"), mk("two")
	since := time.Now().Add(-service.MaxScopedMetadataLookback).UTC().Format(time.RFC3339Nano)

	// one: exactly 1000 events, 1000 distinct ids (the cap itself: not capped).
	// two: 1000 other ids, so the scope holds 2000 distinct values (capped).
	for tr, prefix := range map[uuid.UUID]string{one: "a", two: "b"} {
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO events (time, trigger_id, metadata, expires_at)
			SELECT now() - g * interval '1 second', $1, jsonb_build_object('id', $2::text || g, 'same', 'x'), now() + interval '60 days'
			FROM generate_series(1, 1000) g`, tr, prefix)
		require.NoError(t, err)
	}

	res, err := repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{one}, Since: since})
	require.NoError(t, err)
	id := schemaStatsByKey(res.Fields)["id"]
	assert.Equal(t, int64(1000), id.Distinct)
	assert.False(t, id.DistinctCapped, "exactly the cap is not above it")

	res, err = repo.GetScopedMetadataSchema(ctx, port.ScopedSchemaQuery{TriggerIDs: []uuid.UUID{one, two}, Since: since})
	require.NoError(t, err)
	by := schemaStatsByKey(res.Fields)
	assert.Equal(t, int64(2000), by["id"].Present)
	assert.Equal(t, int64(port.MaxScopedDistinct), by["id"].Distinct, "distinct is the cap")
	assert.True(t, by["id"].DistinctCapped)
	assert.Equal(t, int64(1), by["same"].Distinct)
	assert.False(t, by["same"].DistinctCapped)
}

// The service layer on real repositories: the stats are read by the very
// statement that reads the types, so the number of statements per call does not
// depend on the number of keys.
func TestScopedMetadata_StatsCostNoExtraStatementPerKey(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec359count")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)
	stack := newScopedMetaStack(t, db)

	mk := func(name string, keys int) uuid.UUID {
		id := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, name, domain.VisibilityPrivate).ID
		meta := "{"
		for i := 0; i < keys; i++ {
			if i > 0 {
				meta += ","
			}
			meta += fmt.Sprintf(`"k%d":%d`, i, i)
		}
		require.NoError(t, repo.BulkInsert(ctx, []*domain.Event{scopedMetaEvent(id, time.Minute, meta+"}")}))
		return id
	}
	few, many := mk("few", 2), mk("many", 40)

	measure := func(id uuid.UUID) (int64, int) {
		before := stack.count.n.Load()
		res, err := stack.meta.GetScopedSchema(ctx, accountSubject(owner.ID), service.ScopeSpec{TriggerIDs: []uuid.UUID{id}})
		require.NoError(t, err)
		return stack.count.n.Load() - before, len(res.Fields)
	}
	nFew, kFew := measure(few)
	nMany, kMany := measure(many)
	assert.Equal(t, 2, kFew)
	assert.Equal(t, 40, kMany)
	assert.Equal(t, nFew, nMany, "same number of statements for 2 and 40 keys")
}

// Realistic volume: 100 triggers of 1000 events (the sample is 1000 per trigger,
// so this is 100000 sampled events), 20 keys of varied cardinality. The assertion
// is loose on purpose; the measured p50 is logged.
func TestEventRepository_GetScopedMetadataSchema_RealisticVolume(t *testing.T) {
	if testing.Short() {
		t.Skip("volume test")
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec359vol")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	const triggers = 100
	ids := make([]uuid.UUID, triggers)
	for i := range ids {
		ids[i] = newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, fmt.Sprintf("vol%d", i), domain.VisibilityPrivate).ID
	}
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT now() - g * interval '1 second', t.id,
		       jsonb_build_object(
		         'const', 'x',
		         'flag', g % 2 = 0,
		         'env', (ARRAY['prod','staging','dev'])[1 + g % 3],
		         'plan', (ARRAY['free','pro','team','ent'])[1 + g % 4],
		         'country', 'c' || (g % 50),
		         'browser', 'b' || (g % 12),
		         'version', 'v' || (g % 200),
		         'page', '/p/' || (g % 500),
		         'user', 'u' || (g * 7 + t.n) % 5000,
		         'session', md5(g::text || t.n::text),
		         'request_id', md5(random()::text),
		         'count', g % 1000,
		         'price', (g % 97) * 1.5,
		         'tags', jsonb_build_array('t' || (g % 5)),
		         'geo', jsonb_build_object('lat', g % 90),
		         'maybe_null', CASE WHEN g % 3 = 0 THEN NULL END,
		         'ua', 'Mozilla/' || (g % 30),
		         '_source_ip', '10.0.' || (g % 255) || '.' || (t.n % 255)
		       )
		       || CASE WHEN g % 100 = 0 THEN jsonb_build_object('rare', 'r' || g) ELSE '{}'::jsonb END
		       || CASE WHEN g % 2 = 0 THEN jsonb_build_object('ref', 'https://e.com/' || (g % 40)) ELSE '{}'::jsonb END,
		       now() + interval '60 days'
		FROM (SELECT id, row_number() OVER () AS n FROM unnest($1::uuid[]) AS id) t,
		     generate_series(1, 1000) g`, ids)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, "ANALYZE events")
	require.NoError(t, err)

	since := time.Now().Add(-service.MaxScopedMetadataLookback).UTC().Format(time.RFC3339Nano)
	q := port.ScopedSchemaQuery{TriggerIDs: ids, Since: since}
	var runs []time.Duration
	var res *port.ScopedSchemaResult
	for i := 0; i < 5; i++ {
		start := time.Now()
		res, err = repo.GetScopedMetadataSchema(ctx, q)
		require.NoError(t, err)
		runs = append(runs, time.Since(start))
	}
	slices.Sort(runs)
	t.Logf("scoped schema over %d sampled events, %d keys: runs %v, p50 %v", res.SampledEvents, len(res.Fields), runs, runs[len(runs)/2])

	assert.Equal(t, int64(triggers*1000), res.SampledEvents)
	assert.Len(t, res.Fields, 20)
	by := schemaStatsByKey(res.Fields)
	assert.Equal(t, port.MetadataField{Key: "const", Type: "string", Present: 100000, Distinct: 1}, by["const"])
	assert.Equal(t, int64(2), by["flag"].Distinct)
	assert.Equal(t, int64(1000), by["rare"].Present, "a key absent from most events counts only the events holding it")
	assert.Equal(t, int64(50000), by["ref"].Present)
	assert.Equal(t, int64(50), by["country"].Distinct)
	assert.Equal(t, int64(100000), by["session"].Present)
	assert.True(t, by["session"].DistinctCapped)
	assert.True(t, by["request_id"].DistinctCapped)
	assert.Equal(t, int64(port.MaxScopedDistinct), by["request_id"].Distinct)
	assert.Less(t, runs[len(runs)/2], 5*time.Second, "p50 of the single-query schema over 100k sampled events")
}
