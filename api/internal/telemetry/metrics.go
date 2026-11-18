package telemetry

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// HTTP metrics
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "becounted_http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "becounted_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		},
		[]string{"method", "path"},
	)

	// Buffer metrics
	bufferSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "becounted_event_buffer_size",
			Help: "Current number of events in the buffer",
		},
	)

	bufferCapacity = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "becounted_event_buffer_capacity",
			Help: "Maximum capacity of the event buffer",
		},
	)

	eventsIngested = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_events_ingested_total",
			Help: "Total number of events ingested",
		},
	)

	eventsFlushed = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_events_flushed_total",
			Help: "Total number of events flushed to database",
		},
	)

	eventsDropped = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_events_dropped_total",
			Help: "Total number of events dropped due to buffer full",
		},
	)

	eventsLostShutdown = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_events_lost_shutdown_total",
			Help: "Total number of accepted events still queued or in flight when the shutdown timeout fired",
		},
	)

	eventsFlushFailed = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_events_flush_failed_total",
			Help: "Total number of events in batches whose insert failed after all retries",
		},
	)

	// Auth metrics
	authAttempts = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "becounted_auth_attempts_total",
			Help: "Total number of authentication attempts",
		},
		[]string{"type", "result"},
	)

	// Rate limit metrics
	rateLimitHits = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_rate_limit_hits_total",
			Help: "Total number of rate limit hits",
		},
	)

	// Database metrics
	dbQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "becounted_db_query_duration_seconds",
			Help:    "Database query duration in seconds",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
		},
		[]string{"operation"},
	)

	// SSE metrics
	sseActiveConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "becounted_sse_active_connections",
			Help: "Current number of active SSE connections",
		},
	)

	sseMessagesSent = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_sse_messages_sent_total",
			Help: "Total number of SSE messages sent",
		},
	)

	sseMessagesDropped = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "becounted_sse_messages_dropped_total",
			Help: "Total number of SSE messages dropped due to slow consumers",
		},
	)

	sseSubscriptionsByTrigger = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "becounted_sse_subscriptions_by_trigger",
			Help: "Number of SSE subscriptions per trigger",
		},
		[]string{"trigger_id"},
	)
)

// Metrics holds metric recording functions
type Metrics struct{}

// NewMetrics creates a new metrics instance
func NewMetrics() *Metrics {
	return &Metrics{}
}

// Middleware returns a Fiber middleware for HTTP metrics
func (m *Metrics) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		// c.Method() is a zero-copy view of a reused fasthttp buffer: clone it, the
		// metric vector keeps label strings for the lifetime of the series.
		method := strings.Clone(c.Method())

		err := c.Next()
		if err != nil {
			// A returned error has not hit the app error handler yet, so the response
			// status is still 200: resolve it now (same approach as the logger middleware).
			if herr := c.App().ErrorHandler(c, err); herr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
			err = nil
		}

		// Read the route after Next: before it, c.Route() is this app.Use entry (path "/").
		path := routeLabel(c.Route(), c.Path())

		duration := time.Since(start).Seconds()
		status := strconv.Itoa(c.Response().StatusCode())

		httpRequestsTotal.WithLabelValues(method, path, status).Inc()
		httpRequestDuration.WithLabelValues(method, path).Observe(duration)

		return err
	}
}

// MetricsHandler returns a handler for the /metrics endpoint
func (m *Metrics) Handler() fiber.Handler {
	return adaptor.HTTPHandler(promhttp.Handler())
}

// RecordBufferSize records the current buffer size
func RecordBufferSize(size int) {
	bufferSize.Set(float64(size))
}

// SetBufferCapacity sets the buffer capacity metric
func SetBufferCapacity(capacity int) {
	bufferCapacity.Set(float64(capacity))
}

// RecordEventIngested increments the events ingested counter
func RecordEventIngested() {
	eventsIngested.Inc()
}

// RecordEventsFlushed increments the events flushed counter
func RecordEventsFlushed(count int) {
	eventsFlushed.Add(float64(count))
}

// RecordEventDropped increments the events dropped counter
func RecordEventDropped() {
	eventsDropped.Inc()
}

// RecordEventsLostShutdown adds events still pending when the shutdown timeout fired
func RecordEventsLostShutdown(count int) {
	eventsLostShutdown.Add(float64(count))
}

// RecordEventsFlushFailed adds the events of a batch whose insert failed after all retries
func RecordEventsFlushFailed(count int) {
	eventsFlushFailed.Add(float64(count))
}

// RecordAuthAttempt records an authentication attempt
func RecordAuthAttempt(authType string, success bool) {
	result := "success"
	if !success {
		result = "failure"
	}
	authAttempts.WithLabelValues(authType, result).Inc()
}

// RecordRateLimitHit records a rate limit hit
func RecordRateLimitHit() {
	rateLimitHits.Inc()
}

// RecordDBQuery records a database query duration
func RecordDBQuery(operation string, duration time.Duration) {
	dbQueryDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

// RecordSSEConnection increments/decrements the active SSE connections gauge
func RecordSSEConnection(delta int) {
	sseActiveConnections.Add(float64(delta))
}

// RecordSSEMessageSent increments the SSE messages sent counter
func RecordSSEMessageSent() {
	sseMessagesSent.Inc()
}

// RecordSSEMessageDropped increments the SSE messages dropped counter
func RecordSSEMessageDropped() {
	sseMessagesDropped.Inc()
}

// RecordSSESubscription updates the subscription count for a trigger
func RecordSSESubscription(triggerID string, count int) {
	sseSubscriptionsByTrigger.WithLabelValues(triggerID).Set(float64(count))
}

// unmatchedPath is the single path label for requests that reached no route
// handler (404s, or rejected by a Use middleware), keeping cardinality bounded.
const unmatchedPath = "unmatched"

// routeLabel returns the route template (e.g. /api/v1/triggers/:id), never the raw path.
//
// After c.Next() c.Route() is the last route entry that ran. When no handler
// matched (404) that is the root app.Use entry: Fiber copies Use entries per HTTP
// method, so it is indistinguishable from a real route except by its path "/",
// which cannot match a request path other than "/". A Group.Use entry keeps its
// literal prefix, which is bounded.
func routeLabel(route *fiber.Route, reqPath string) string {
	if route == nil || (route.Path == "/" && reqPath != "/") {
		return unmatchedPath
	}
	return strings.Clone(route.Path)
}

var sseBroadcastPanics = promauto.NewCounter(
	prometheus.CounterOpts{
		Name: "becounted_sse_broadcast_panics_total",
		Help: "Total number of panics recovered in the async SSE broadcast after a flush",
	},
)

// RecordSSEBroadcastPanic increments the recovered broadcast panics counter
func RecordSSEBroadcastPanic() {
	sseBroadcastPanics.Inc()
}
