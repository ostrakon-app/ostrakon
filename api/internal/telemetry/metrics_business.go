package telemetry

import (
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// Quota rejection kinds. Closed set.
const (
	QuotaKindPublicEvents = "public_events" // public event quota (hourly or daily) of a trigger
	QuotaKindTriggers     = "triggers"      // trigger count limit of a plan
	QuotaKindTenants      = "tenants"       // tenant count limit of a plan

	// QuotaPlanUnknown labels the rejections whose plan is not resolved on the
	// rejection path (public event quota: resolving the owner's plan would add a
	// database read to every rejected request).
	QuotaPlanUnknown = "unknown"
)

var quotaRejections = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "becounted_quota_rejections_total",
		Help: "Creations and events refused by a quota, by plan tier and quota kind",
	},
	[]string{"plan", "kind"},
)

// RecordQuotaRejection counts n refusals. plan is a domain.PlanTier or
// QuotaPlanUnknown; kind is a QuotaKind* constant. Any other value is folded
// into a fixed bucket so the label set stays bounded.
func RecordQuotaRejection(plan domain.PlanTier, kind string, n int) {
	if n <= 0 {
		return
	}
	p := string(plan)
	if !plan.IsValid() {
		p = QuotaPlanUnknown
	}
	switch kind {
	case QuotaKindPublicEvents, QuotaKindTriggers, QuotaKindTenants:
	default:
		kind = "other"
	}
	quotaRejections.WithLabelValues(p, kind).Add(float64(n))
}

var (
	descAccounts = prometheus.NewDesc("becounted_accounts",
		"Accounts not pending deletion, by plan tier (free, premium, enterprise, admin). Refreshed by the periodic collector.",
		[]string{"plan"}, nil)
	descAccountsPendingDeletion = prometheus.NewDesc("becounted_accounts_pending_deletion",
		"Accounts whose deletion was requested and not yet purged",
		nil, nil)
	descTriggers = prometheus.NewDesc("becounted_triggers",
		"Triggers", nil, nil)
	descTriggersByVisibility = prometheus.NewDesc("becounted_triggers_by_visibility",
		"Triggers by visibility (private, public)",
		[]string{"visibility"}, nil)
	descGroups = prometheus.NewDesc("becounted_groups",
		"Trigger groups", nil, nil)
	descTenants = prometheus.NewDesc("becounted_tenants",
		"Tenants", nil, nil)
	descTenantMembers = prometheus.NewDesc("becounted_tenant_members",
		"Tenant memberships (one per account and tenant)", nil, nil)
	descInvitationsPending = prometheus.NewDesc("becounted_invitations_pending",
		"Tenant and trigger invitations neither used nor expired", nil, nil)
	descAPIKeys = prometheus.NewDesc("becounted_api_keys",
		"API keys", nil, nil)
	descActiveSessions = prometheus.NewDesc("becounted_auth_active_sessions",
		"Live refresh tokens (not expired, revoked or rotated away): one per signed-in session",
		nil, nil)
	descEventsLast24h = prometheus.NewDesc("becounted_events_last_24h",
		"Events of the last 24 hours (hour buckets of the events_hourly aggregate, so the window is hour-aligned)",
		nil, nil)
	descCAGGLag = prometheus.NewDesc("becounted_cagg_events_hourly_lag_seconds",
		"Seconds since the last successful refresh of the events_hourly continuous aggregate policy. Absent when the job does not exist, never succeeded, or TimescaleDB is not installed.",
		nil, nil)
	descCollectorLastSuccess = prometheus.NewDesc("becounted_metrics_collector_last_success_timestamp_seconds",
		"Unix time of the last successful business counts collection (absent until the first one)",
		nil, nil)
)

// snapshotCollector exposes values written by the periodic collector. A scrape
// only reads the last stored snapshot: it never queries the database, and a
// collection that fails simply does not call the setters, so the previous
// values keep being served.
type snapshotCollector struct {
	mu          sync.RWMutex
	counts      *domain.BusinessCounts
	lastSuccess time.Time
	lag         time.Duration
	lagKnown    bool
}

func newSnapshotCollector() *snapshotCollector {
	return &snapshotCollector{}
}

// Describe implements prometheus.Collector.
func (c *snapshotCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		descAccounts, descAccountsPendingDeletion, descTriggers, descTriggersByVisibility,
		descGroups, descTenants, descTenantMembers, descInvitationsPending,
		descAPIKeys, descActiveSessions, descEventsLast24h, descCAGGLag, descCollectorLastSuccess,
	} {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (c *snapshotCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.counts != nil {
		gauge := func(d *prometheus.Desc, v int64, labels ...string) {
			ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, float64(v), labels...)
		}
		for plan, n := range c.counts.AccountsByPlan {
			gauge(descAccounts, n, string(plan))
		}
		gauge(descAccountsPendingDeletion, c.counts.AccountsPendingDeletion)
		gauge(descTriggers, c.counts.Triggers)
		for visibility, n := range c.counts.TriggersByVisibility {
			gauge(descTriggersByVisibility, n, string(visibility))
		}
		gauge(descGroups, c.counts.Groups)
		gauge(descTenants, c.counts.Tenants)
		gauge(descTenantMembers, c.counts.TenantMembers)
		gauge(descInvitationsPending, c.counts.InvitationsPending)
		gauge(descAPIKeys, c.counts.APIKeys)
		gauge(descActiveSessions, c.counts.ActiveSessions)
		gauge(descEventsLast24h, c.counts.EventsLast24h)
		ch <- prometheus.MustNewConstMetric(descCollectorLastSuccess, prometheus.GaugeValue,
			float64(c.lastSuccess.UnixNano())/1e9)
	}
	if c.lagKnown {
		ch <- prometheus.MustNewConstMetric(descCAGGLag, prometheus.GaugeValue, c.lag.Seconds())
	}
}

func (c *snapshotCollector) setCounts(counts *domain.BusinessCounts, at time.Time) {
	cp := *counts
	cp.AccountsByPlan = make(map[domain.PlanTier]int64, len(counts.AccountsByPlan))
	for k, v := range counts.AccountsByPlan {
		cp.AccountsByPlan[k] = v
	}
	cp.TriggersByVisibility = make(map[domain.TriggerVisibility]int64, len(counts.TriggersByVisibility))
	for k, v := range counts.TriggersByVisibility {
		cp.TriggersByVisibility[k] = v
	}

	c.mu.Lock()
	c.counts = &cp
	c.lastSuccess = at
	c.mu.Unlock()
}

func (c *snapshotCollector) setLag(lag time.Duration, known bool) {
	c.mu.Lock()
	c.lag = lag
	c.lagKnown = known
	c.mu.Unlock()
}

// snapshot is the process-wide collector behind /metrics.
var snapshot = newSnapshotCollector()

func init() {
	prometheus.MustRegister(snapshot)
}

// SetBusinessCounts publishes a fresh set of business gauges (replaces the
// previous snapshot as a whole).
func SetBusinessCounts(counts *domain.BusinessCounts) {
	snapshot.setCounts(counts, time.Now())
}

// SetEventsHourlyLag publishes the refresh lag of the events_hourly aggregate.
// known=false removes the series: there is nothing to measure.
func SetEventsHourlyLag(lag time.Duration, known bool) {
	snapshot.setLag(lag, known)
}
