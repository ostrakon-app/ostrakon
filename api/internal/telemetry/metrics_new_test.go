package telemetry

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

func sampleCounts() *domain.BusinessCounts {
	return &domain.BusinessCounts{
		AccountsByPlan: map[domain.PlanTier]int64{
			domain.PlanFree: 3, domain.PlanPremium: 1, domain.PlanEnterprise: 0, domain.PlanAdmin: 0,
		},
		AccountsPendingDeletion: 2,
		Triggers:                6,
		TriggersByVisibility:    map[domain.TriggerVisibility]int64{domain.VisibilityPrivate: 5, domain.VisibilityPublic: 1},
		Groups:                  4, Tenants: 2, TenantMembers: 8, InvitationsPending: 3, APIKeys: 7, ActiveSessions: 9, EventsLast24h: 1234,
	}
}

func gatherNames(t *testing.T, c prometheus.Collector) map[string]float64 {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	require.NoError(t, reg.Register(c))
	families, err := reg.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			key := f.GetName()
			for _, l := range m.GetLabel() {
				key += "{" + l.GetName() + "=" + l.GetValue() + "}"
			}
			if m.GetGauge() != nil {
				out[key] = m.GetGauge().GetValue()
			} else {
				out[key] = m.GetCounter().GetValue()
			}
		}
	}
	return out
}

func counterValue(c prometheus.Counter) float64 {
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		panic(err)
	}
	return m.GetCounter().GetValue()
}

func TestSnapshotCollector_EmptyBeforeFirstCollection(t *testing.T) {
	assert.Empty(t, gatherNames(t, newSnapshotCollector()))
}

func TestSnapshotCollector_ServesTheLastSnapshot(t *testing.T) {
	c := newSnapshotCollector()
	c.setCounts(sampleCounts(), time.Unix(1700000000, 0))
	c.setLag(90*time.Second, true)

	got := gatherNames(t, c)
	assert.Equal(t, 3.0, got["becounted_accounts{plan=free}"])
	assert.Equal(t, 0.0, got["becounted_accounts{plan=admin}"], "an empty plan is still exported as 0")
	assert.Equal(t, 2.0, got["becounted_accounts_pending_deletion"])
	assert.Equal(t, 6.0, got["becounted_triggers"])
	assert.Equal(t, 5.0, got["becounted_triggers_by_visibility{visibility=private}"])
	assert.Equal(t, 8.0, got["becounted_tenant_members"])
	assert.Equal(t, 3.0, got["becounted_invitations_pending"])
	assert.Equal(t, 4.0, got["becounted_groups"])
	assert.Equal(t, 2.0, got["becounted_tenants"])
	assert.Equal(t, 7.0, got["becounted_api_keys"])
	assert.Equal(t, 9.0, got["becounted_auth_active_sessions"])
	assert.Equal(t, 1234.0, got["becounted_events_last_24h"])
	assert.Equal(t, 90.0, got["becounted_cagg_events_hourly_lag_seconds"])
	assert.Equal(t, 1700000000.0, got["becounted_metrics_collector_last_success_timestamp_seconds"])
}

func TestSnapshotCollector_UnknownLagDropsTheSeries(t *testing.T) {
	c := newSnapshotCollector()
	c.setCounts(sampleCounts(), time.Now())
	c.setLag(time.Minute, true)
	c.setLag(0, false)

	got := gatherNames(t, c)
	assert.NotContains(t, got, "becounted_cagg_events_hourly_lag_seconds")
	assert.Contains(t, got, "becounted_groups", "the counts are untouched")
}

func TestSnapshotCollector_SnapshotIsCopied(t *testing.T) {
	c := newSnapshotCollector()
	counts := sampleCounts()
	c.setCounts(counts, time.Now())
	counts.AccountsByPlan[domain.PlanFree] = 99

	assert.Equal(t, 3.0, gatherNames(t, c)["becounted_accounts{plan=free}"])
}

func TestMetricsLabelsStayBounded(t *testing.T) {
	RecordLogin("whatever")
	RecordRegister("whatever")
	RecordRefresh("whatever")
	RecordRedisError("whatever")
	RecordGeoIPLookup("whatever")
	RecordQuotaRejection("whatever", "whatever", 1)

	assert.GreaterOrEqual(t, counterValue(authLogins.WithLabelValues(LoginError)), 1.0)
	assert.GreaterOrEqual(t, counterValue(authRefreshes.WithLabelValues(RefreshError)), 1.0)
	assert.GreaterOrEqual(t, counterValue(redisErrors.WithLabelValues("other")), 1.0)
	assert.GreaterOrEqual(t, counterValue(geoipLookups.WithLabelValues(GeoIPError)), 1.0)
	assert.GreaterOrEqual(t, counterValue(quotaRejections.WithLabelValues(QuotaPlanUnknown, "other")), 1.0)

	// No series of the new vectors may carry anything outside the closed sets.
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	allowed := map[string]map[string]bool{
		"becounted_auth_login_total":       {"ok": true, "bad_credentials": true, "error": true},
		"becounted_auth_register_total":    {"ok": true, "error": true},
		"becounted_auth_refresh_total":     {"ok": true, "invalid": true, "expired": true, "reuse": true, "error": true},
		"becounted_redis_errors_total":     {"rate_limit": true, "cache": true, "pubsub": true, "other": true},
		"becounted_geoip_lookups_total":    {"hit": true, "miss": true, "error": true},
		"becounted_quota_rejections_total": nil,
	}
	for _, f := range families {
		set, ok := allowed[f.GetName()]
		if !ok || set == nil {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				assert.True(t, set[l.GetValue()], "%s: unexpected label value %q", f.GetName(), l.GetValue())
			}
		}
	}
}

func TestDBPoolCollector(t *testing.T) {
	// A pool opens its connections lazily: Stat() works without a database.
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db")
	require.NoError(t, err)
	cfg.MaxConns = 7
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	got := gatherNames(t, newDBPoolCollector(pool))
	assert.Equal(t, 7.0, got["becounted_db_pool_max_conns"])
	assert.Equal(t, 0.0, got["becounted_db_pool_acquired_conns"])

	for _, name := range []string{
		"acquired_conns", "idle_conns", "total_conns", "max_conns", "constructing_conns",
		"acquire_count", "empty_acquires_total", "canceled_acquires_total",
		"acquire_wait_seconds_total", "empty_acquire_wait_seconds_total",
	} {
		assert.Contains(t, got, "becounted_db_pool_"+name)
	}

	// The cumulative Stat fields are real counters, so rate() works on them.
	reg := prometheus.NewPedanticRegistry()
	require.NoError(t, reg.Register(newDBPoolCollector(pool)))
	families, err := reg.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if strings.HasSuffix(f.GetName(), "_total") || f.GetName() == "becounted_db_pool_acquire_count" {
			assert.Equal(t, "COUNTER", f.GetType().String(), f.GetName())
		}
	}
}
