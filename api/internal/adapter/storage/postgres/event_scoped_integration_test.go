//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// Multi-trigger listing (BEC-202 step 2): exact (time, id) order with ties
// across triggers on both query shapes (one probe per trigger up to 16
// triggers, `= ANY` above), then the whole GET /events path on real
// repositories: stable truncation and a constant number of queries.

func TestEventRepository_GetEvents_ManyTriggersIdenticalTimestamps(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec202multi")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	tie := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	var all []uuid.UUID
	var evs []*domain.Event
	for i := 0; i < 40; i++ {
		tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, fmt.Sprintf("multi-%d", i), domain.VisibilityPrivate)
		all = append(all, tr.ID)
		for j := 0; j < 3; j++ { // 3 events per trigger on the shared instant
			evs = append(evs, tieEvent(tr.ID, tie, fmt.Sprintf("t%02d-tie-%d", i, j)))
		}
		evs = append(evs, tieEvent(tr.ID, tie.Add(-time.Duration(i+1)*time.Second), fmt.Sprintf("t%02d-old", i)))
	}
	require.NoError(t, repo.BulkInsert(ctx, evs))

	// 2 and 16 probe per trigger (LATERAL), 17 and 40 use ANY.
	for _, n := range []int{2, 16, 17, 40} {
		for _, order := range []string{"desc", "asc"} {
			for _, limit := range []int{7, 50} {
				t.Run(fmt.Sprintf("%d triggers %s limit %d", n, order, limit), func(t *testing.T) {
					got := pageAll(t, repo, port.EventsQuery{
						TriggerIDs: all[:n], From: "now-3h", To: "now", SortOrder: order, Limit: limit,
					})
					assert.Equal(t, globalOrder(t, db, all[:n], order), got, "exact global (time, id) order across pages")
					assert.Len(t, got, n*4)
				})
			}
		}
	}

	t.Run("filter applies on both shapes", func(t *testing.T) {
		for _, n := range []int{3, 30} {
			res, err := repo.GetEvents(ctx, port.EventsQuery{
				TriggerIDs: all[:n], From: "now-3h", To: "now", Limit: 200,
				Filter: map[string]interface{}{"label": "t00-tie-1"},
			})
			require.NoError(t, err)
			require.Len(t, res.Events, 1, "%d triggers", n)
			assert.Equal(t, "t00-tie-1", labelOf(t, res.Events[0]))
		}
	})
}

// queryCounter counts the statements a pool sends.
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// insertFillerTriggers adds n private triggers of the owner in one statement,
// created one second apart ending at lastAt.
func insertFillerTriggers(t *testing.T, db *testhelpers.TestDB, ownerType string, ownerID, accountID uuid.UUID, n int, lastAt time.Time, prefix string) {
	t.Helper()
	_, err := db.Pool.Exec(context.Background(), `
		INSERT INTO triggers (id, account_id, owner_type, owner_id, created_by, name, visibility, event_mode, created_at, updated_at)
		SELECT gen_random_uuid(), $1, $2, $3, $1, $5 || g, 'private', 'both',
		       $4::timestamptz - (($6 - g) * interval '1 second'), $4
		FROM generate_series(1, $6) g`, accountID, ownerType, ownerID, lastAt, prefix, n)
	require.NoError(t, err)
}

type scopedStack struct {
	pool   *pgxpool.Pool
	events *service.EventService
	count  *queryCounter
}

// newScopedStack builds GET /events's service on real repositories over a pool
// that counts every statement.
func newScopedStack(t *testing.T, db *testhelpers.TestDB) *scopedStack {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(db.DSN)
	require.NoError(t, err)
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	traced := &postgres.DB{Pool: pool}
	triggerRepo := postgres.NewTriggerRepository(traced)
	resolver := service.NewScopeResolver(triggerRepo, postgres.NewTriggerAccessRepository(traced),
		postgres.NewTenantMemberRepository(traced), postgres.NewGroupRepository(traced))
	events := service.NewEventService(nil, triggerRepo, postgres.NewAccountRepository(traced), postgres.NewEventRepository(traced), nil).
		WithScopeResolver(resolver)
	return &scopedStack{pool: pool, events: events, count: counter}
}

func (s *scopedStack) list(t *testing.T, subject *service.AuthSubject, spec service.ScopeSpec, limit int, cursor *domain.EventCursor) *service.ScopedEvents {
	t.Helper()
	res, err := s.events.GetScopedEvents(context.Background(), subject, spec, "now-3h", "now", nil, "desc", limit, cursor)
	require.NoError(t, err)
	return res
}

func accountSubject(id uuid.UUID) *service.AuthSubject {
	return &service.AuthSubject{Type: "account", AccountID: id}
}

// Resolution included, a call costs the same number of SQL statements for a
// scope of 3 triggers and for a scope of 30.
func TestScopedEvents_QueryCountDoesNotGrowWithTheScope(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)
	memberRepo := postgres.NewTenantMemberRepository(db.DB)
	accessRepo := postgres.NewTriggerAccessRepository(db.DB)
	groupRepo := postgres.NewGroupRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	stack := newScopedStack(t, db)

	// build makes a world where the caller sees n personal triggers, n organization
	// triggers, n triggers shared by grant, and n more organization triggers in one group.
	type world struct {
		me       *domain.Account
		org      *domain.Tenant
		group    *domain.Group
		personal []uuid.UUID
		all      []uuid.UUID
	}
	build := func(n int, tag string) world {
		me := newIntegrationAccount(t, accountRepo, tag+"-me")
		other := newIntegrationAccount(t, accountRepo, tag+"-other")
		org := domain.NewTenant(me.ID, tag+"-org", tag+"-org", nil)
		require.NoError(t, tenantRepo.Create(ctx, org))
		require.NoError(t, memberRepo.Create(ctx, domain.NewTenantMember(org.ID, me.ID, domain.TenantRoleViewer, nil)))
		group := domain.NewTenantGroup(org.ID, tag+"-group", "#aabbcc", "i")
		require.NoError(t, groupRepo.Create(ctx, group))

		w := world{me: me, org: org, group: group}
		at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
		var evs []*domain.Event
		add := func(id uuid.UUID) {
			w.all = append(w.all, id)
			evs = append(evs, tieEvent(id, at, tag))
		}
		for i := 0; i < n; i++ {
			p := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, me.ID, me.ID, me.ID, fmt.Sprintf("%s-p%d", tag, i), domain.VisibilityPrivate)
			w.personal = append(w.personal, p.ID)
			add(p.ID)
			o := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, org.ID, uuid.Nil, me.ID, fmt.Sprintf("%s-o%d", tag, i), domain.VisibilityPrivate)
			add(o.ID)
			s := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, fmt.Sprintf("%s-s%d", tag, i), domain.VisibilityPrivate)
			require.NoError(t, accessRepo.Grant(ctx, domain.NewTriggerAccess(s.ID, domain.SubjectTypeAccount, me.ID, []string{domain.PermissionStats}, other.ID)))
			add(s.ID)
			g := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, org.ID, uuid.Nil, me.ID, fmt.Sprintf("%s-g%d", tag, i), domain.VisibilityPrivate)
			g.GroupID = &group.ID
			require.NoError(t, triggerRepo.Update(ctx, g))
			add(g.ID)
		}
		require.NoError(t, eventRepo.BulkInsert(ctx, evs))
		return w
	}
	small, large := build(3, "small"), build(30, "large")

	forms := func(w world) map[string]service.ScopeSpec {
		return map[string]service.ScopeSpec{
			"scope=all":    {All: true},
			"owner=tenant": {Owner: &service.OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: w.org.ID}},
			"owner=me":     {Owner: &service.OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: w.me.ID}},
			"group_id":     {GroupID: &w.group.ID},
			"trigger_ids":  {TriggerIDs: w.all[:min(len(w.all), service.MaxScopeTriggerIDs)]},
		}
	}
	measure := func(w world, spec service.ScopeSpec) int64 {
		subject := accountSubject(w.me.ID)
		stack.list(t, subject, spec, 5, nil) // warm up: the id readiness check runs once
		before := stack.count.n.Load()
		stack.list(t, subject, spec, 5, nil)
		return stack.count.n.Load() - before
	}

	smallForms, largeForms := forms(small), forms(large)
	for name := range smallForms {
		t.Run(name, func(t *testing.T) {
			a, b := measure(small, smallForms[name]), measure(large, largeForms[name])
			t.Logf("%s: %d statements for the small scope, %d for the large one", name, a, b)
			assert.Equal(t, a, b, "statements per call must not depend on the number of triggers")
			assert.LessOrEqual(t, b, int64(5))
		})
	}
}

// A truncated scope=all keeps the same triggers from one call to the next, so
// a paginated read stays exact: every event of the kept triggers once, in
// order, none of the dropped ones, Truncated on every page.
func TestScopedEvents_TruncatedScopeAllPaginatesOnAStableSet(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	eventRepo := postgres.NewEventRepository(db.DB)
	stack := newScopedStack(t, db)
	me := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "trunc-me")

	// 10003 personal triggers: the 3 newest ("late") fall beyond the cap.
	base := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Second)
	var kept, late []uuid.UUID
	mk := func(name string, at time.Time) uuid.UUID {
		tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, me.ID, me.ID, me.ID, name, domain.VisibilityPrivate)
		_, err := db.Pool.Exec(ctx, `UPDATE triggers SET created_at = $2 WHERE id = $1`, tr.ID, at)
		require.NoError(t, err)
		return tr.ID
	}
	for i := 0; i < 3; i++ {
		kept = append(kept, mk(fmt.Sprintf("kept-%d", i), base.Add(time.Duration(i)*time.Second)))
	}
	insertFillerTriggers(t, db, "account", me.ID, me.ID, service.MaxScopeTriggersAll-3, base.Add(24*time.Hour), "filler-")
	for i := 0; i < 3; i++ {
		late = append(late, mk(fmt.Sprintf("late-%d", i), time.Now().UTC().Add(-time.Minute+time.Duration(i)*time.Second)))
	}

	tie := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	var evs []*domain.Event
	var want []string
	for ti, id := range append(append([]uuid.UUID{}, kept...), late...) {
		for j := 0; j < 5; j++ {
			l := fmt.Sprintf("tr%d-e%d", ti, j)
			evs = append(evs, tieEvent(id, tie, l)) // one shared instant: ids break the ties
			if ti < len(kept) {
				want = append(want, l)
			}
		}
	}
	require.NoError(t, eventRepo.BulkInsert(ctx, evs))

	subject := accountSubject(me.ID)
	readAll := func(limit int) (labels []string) {
		var cursor *domain.EventCursor
		for page := 0; page < 20; page++ {
			res := stack.list(t, subject, service.ScopeSpec{All: true}, limit, cursor)
			assert.True(t, res.Truncated, "page %d", page)
			for _, e := range res.Events {
				assert.NotContains(t, late, e.TriggerID, "a trigger beyond the cap is never read")
				labels = append(labels, labelOf(t, e))
			}
			if !res.HasMore {
				return labels
			}
			cursor = res.NextCursor
		}
		t.Fatal("pagination did not terminate")
		return nil
	}

	first, second := readAll(4), readAll(4)
	assert.Equal(t, first, second, "the same resolved set on every call")
	assert.ElementsMatch(t, want, first, "every event of the kept triggers, once")

	rows, err := db.Pool.Query(ctx, `SELECT metadata->>'label' FROM events WHERE trigger_id = ANY($1) ORDER BY time DESC, id DESC`, kept)
	require.NoError(t, err)
	defer rows.Close()
	var ordered []string
	for rows.Next() {
		var l string
		require.NoError(t, rows.Scan(&l))
		ordered = append(ordered, l)
	}
	assert.Equal(t, ordered, first, "exact global (time, id) order")
}
