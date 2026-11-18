package telemetry

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Redis error ops. Closed set, one per call site family of adapter/storage/redis
// and its users.
const (
	RedisOpRateLimit = "rate_limit" // rate limiter counters (INCR script, MGET)
	RedisOpCache     = "cache"      // API key cache and account denylist
	RedisOpPubSub    = "pubsub"     // SSE publish and subscribe
)

// GeoIP lookup results. Closed set.
const (
	GeoIPHit   = "hit"   // the address resolved to a country or a city
	GeoIPMiss  = "miss"  // a valid address with no usable record
	GeoIPError = "error" // unparseable address, or the database read failed
)

var (
	redisErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "becounted_redis_errors_total",
			Help: "Failed Redis operations by op (rate_limit, cache, pubsub); a missing key is not an error",
		},
		[]string{"op"},
	)

	geoipLookups = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "becounted_geoip_lookups_total",
			Help: "GeoIP lookups by result (hit, miss, error); not counted when enrichment is disabled",
		},
		[]string{"result"},
	)
)

// RecordRedisError counts a failed Redis operation (RedisOp* constants).
func RecordRedisError(op string) {
	switch op {
	case RedisOpRateLimit, RedisOpCache, RedisOpPubSub:
	default:
		op = "other"
	}
	redisErrors.WithLabelValues(op).Inc()
}

// RecordGeoIPLookup counts a GeoIP lookup (GeoIP* constants).
func RecordGeoIPLookup(result string) {
	switch result {
	case GeoIPHit, GeoIPMiss:
	default:
		result = GeoIPError
	}
	geoipLookups.WithLabelValues(result).Inc()
}

// PoolStatter is the part of *pgxpool.Pool the pool collector reads.
type PoolStatter interface {
	Stat() *pgxpool.Stat
}

// dbPoolCollector exposes pgxpool.Stat() at scrape time. Gauges are the
// instantaneous pool state; the cumulative Stat counters are exposed as
// counters (const metrics holding the pool's own running totals), so rate()
// works on them.
type dbPoolCollector struct {
	pool PoolStatter

	acquired, idle, total, max, constructing *prometheus.Desc
	acquires, emptyAcquires, canceled        *prometheus.Desc
	acquireSeconds, emptyWaitSeconds         *prometheus.Desc
}

func newDBPoolCollector(pool PoolStatter) *dbPoolCollector {
	d := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc("becounted_db_pool_"+name, help, nil, nil)
	}
	return &dbPoolCollector{
		pool:             pool,
		acquired:         d("acquired_conns", "Connections currently checked out of the pool"),
		idle:             d("idle_conns", "Idle connections in the pool"),
		total:            d("total_conns", "Connections in the pool (acquired + idle + being opened)"),
		max:              d("max_conns", "Configured maximum pool size"),
		constructing:     d("constructing_conns", "Connections being opened"),
		acquires:         d("acquire_count", "Cumulative successful connection acquires"),
		emptyAcquires:    d("empty_acquires_total", "Cumulative acquires that had to wait because the pool was empty (saturation signal)"),
		canceled:         d("canceled_acquires_total", "Cumulative acquires canceled by their context while waiting"),
		acquireSeconds:   d("acquire_wait_seconds_total", "Cumulative time spent acquiring connections (waiting included), in seconds"),
		emptyWaitSeconds: d("empty_acquire_wait_seconds_total", "Cumulative time acquires waited on an empty pool, in seconds"),
	}
}

// RegisterDBPool exposes the connection pool statistics on /metrics.
func RegisterDBPool(pool PoolStatter) {
	prometheus.MustRegister(newDBPoolCollector(pool))
}

// Describe implements prometheus.Collector.
func (c *dbPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		c.acquired, c.idle, c.total, c.max, c.constructing,
		c.acquires, c.emptyAcquires, c.canceled, c.acquireSeconds, c.emptyWaitSeconds,
	} {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (c *dbPoolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	g := func(d *prometheus.Desc, v float64) { ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v) }
	k := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}

	g(c.acquired, float64(s.AcquiredConns()))
	g(c.idle, float64(s.IdleConns()))
	g(c.total, float64(s.TotalConns()))
	g(c.max, float64(s.MaxConns()))
	g(c.constructing, float64(s.ConstructingConns()))
	k(c.acquires, float64(s.AcquireCount()))
	k(c.emptyAcquires, float64(s.EmptyAcquireCount()))
	k(c.canceled, float64(s.CanceledAcquireCount()))
	k(c.acquireSeconds, s.AcquireDuration().Seconds())
	k(c.emptyWaitSeconds, s.EmptyAcquireWaitTime().Seconds())
}
