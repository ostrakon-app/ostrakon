package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

const (
	// healthCheckInterval is how often the degraded limiter pings Redis.
	healthCheckInterval = 30 * time.Second
	// recoveryThreshold is the number of consecutive successful pings
	// required before switching back from in-memory to Redis.
	recoveryThreshold = 3
)

// RateLimiter handles rate limiting with Redis or in-memory fallback
type RateLimiter struct {
	redis         *redis.Client
	inMemory      *inMemoryLimiter
	mu            sync.RWMutex
	degraded      bool
	recoverCount  int
	stopHealthCh  chan struct{}
	healthStopped chan struct{}
	// plansDisabled skips the per-plan limits of the authenticated endpoints
	// (community edition). The IP-based public limiter is a separate type.
	plansDisabled bool
}

// WithPlansDisabled makes the per-account middlewares pass every request.
func (r *RateLimiter) WithPlansDisabled() *RateLimiter {
	r.plansDisabled = true
	return r
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(redisClient *redis.Client) *RateLimiter {
	r := &RateLimiter{
		redis:         redisClient,
		inMemory:      newInMemoryLimiter(),
		degraded:      false,
		stopHealthCh:  make(chan struct{}),
		healthStopped: make(chan struct{}),
	}
	if redisClient != nil {
		go r.healthCheck()
	} else {
		// No health-check goroutine; close immediately so Stop() does not block.
		close(r.healthStopped)
	}
	return r
}

// Middleware returns a rate limiting middleware
func (r *RateLimiter) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil || r.plansDisabled {
			// No auth context, or no plans: skip rate limiting
			return c.Next()
		}

		limits := domain.GetPlanLimits(auth.Plan)
		if limits.IsUnlimited {
			// Admin plan, no limits
			return c.Next()
		}

		// Determine if this is a read or write operation
		isWrite := c.Method() != fiber.MethodGet

		var key string
		var limit int
		var limitType string

		if isWrite {
			key = fmt.Sprintf("ratelimit:write:%s:%d", auth.AccountID.String(), time.Now().Unix()/60)
			limit = limits.WriteRPM
			limitType = "write"
		} else {
			key = fmt.Sprintf("ratelimit:read:%s:%d", auth.AccountID.String(), time.Now().Unix()/60)
			limit = limits.ReadRPM
			limitType = "read"
		}

		current, err := r.increment(c.Context(), key)
		if err != nil {
			// On error, allow the request but log
			// In production, you might want to be more strict
			return c.Next()
		}

		// Set rate limit headers
		c.Set("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, limit-current)))
		c.Set("X-RateLimit-Reset", strconv.FormatInt((time.Now().Unix()/60+1)*60, 10))
		c.Set("X-RateLimit-Type", limitType)

		if current > limit {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("%s rate limit of %d requests per minute exceeded", limitType, limit),
			})
		}

		return c.Next()
	}
}

// setHeaders sets the standard rate limit response headers
func (r *RateLimiter) setHeaders(c *fiber.Ctx, limit, current int, limitType string) {
	c.Set("X-RateLimit-Limit", strconv.Itoa(limit))
	c.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, limit-current)))
	c.Set("X-RateLimit-Reset", strconv.FormatInt((time.Now().Unix()/60+1)*60, 10))
	c.Set("X-RateLimit-Type", limitType)
}

// StatsMiddleware returns a rate limiting middleware for stats endpoints (more permissive)
func (r *RateLimiter) StatsMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil || r.plansDisabled {
			return c.Next()
		}

		limits := domain.GetPlanLimits(auth.Plan)
		if limits.IsUnlimited {
			return c.Next()
		}

		key := fmt.Sprintf("ratelimit:stats:%s:%d", auth.AccountID.String(), time.Now().Unix()/60)
		current, err := r.increment(c.Context(), key)
		if err != nil {
			return c.Next()
		}

		r.setHeaders(c, limits.StatsRPM, current, "stats")

		if current > limits.StatsRPM {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("stats rate limit of %d requests per minute exceeded", limits.StatsRPM),
			})
		}

		return c.Next()
	}
}

// IngestMiddleware returns a rate limiting middleware for event ingestion endpoints
func (r *RateLimiter) IngestMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := GetAuthContext(c)
		if auth == nil || r.plansDisabled {
			return c.Next()
		}

		limits := domain.GetPlanLimits(auth.Plan)
		if limits.IsUnlimited {
			return c.Next()
		}

		key := fmt.Sprintf("ratelimit:ingest:%s:%d", auth.AccountID.String(), time.Now().Unix()/60)
		current, err := r.increment(c.Context(), key)
		if err != nil {
			return c.Next()
		}

		r.setHeaders(c, limits.IngestRPM, current, "ingest")

		if current > limits.IngestRPM {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("event ingestion rate limit of %d requests per minute exceeded", limits.IngestRPM),
			})
		}

		return c.Next()
	}
}

func (r *RateLimiter) increment(ctx context.Context, key string) (int, error) {
	r.mu.RLock()
	degraded := r.degraded
	r.mu.RUnlock()

	if degraded || r.redis == nil {
		return r.inMemory.increment(key)
	}

	count, err := redisIncrExpire(ctx, r.redis, key)
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpRateLimit)
		r.mu.Lock()
		r.degraded = true
		r.recoverCount = 0
		r.mu.Unlock()
		return r.inMemory.increment(key)
	}

	return count, nil
}

// SetDegraded manually sets degraded mode
func (r *RateLimiter) SetDegraded(degraded bool) {
	r.mu.Lock()
	r.degraded = degraded
	if degraded {
		r.recoverCount = 0
	}
	r.mu.Unlock()
}

// IsDegraded returns whether rate limiter is in degraded mode
func (r *RateLimiter) IsDegraded() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.degraded
}

// Stop terminates the health-check goroutine and the in-memory cleanup
// goroutine. Call during graceful shutdown.
func (r *RateLimiter) Stop() {
	// Stop health-check goroutine if it was started.
	select {
	case <-r.stopHealthCh:
		// Already closed (no Redis client was configured).
	default:
		close(r.stopHealthCh)
	}
	<-r.healthStopped

	// Stop in-memory cleanup goroutine
	r.inMemory.stop()
}

// healthCheck periodically pings Redis while in degraded mode. After
// recoveryThreshold consecutive successes it switches back to Redis.
func (r *RateLimiter) healthCheck() {
	defer close(r.healthStopped)
	ticker := time.NewTicker(healthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopHealthCh:
			return
		case <-ticker.C:
			r.mu.RLock()
			degraded := r.degraded
			r.mu.RUnlock()

			if !degraded {
				continue
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := r.redis.Ping(ctx).Err()
			cancel()

			r.mu.Lock()
			if err != nil {
				r.recoverCount = 0
			} else {
				r.recoverCount++
				if r.recoverCount >= recoveryThreshold {
					r.degraded = false
					r.recoverCount = 0
					slog.Info("rate limiter recovered from degraded mode, switching back to Redis")
				}
			}
			r.mu.Unlock()
		}
	}
}

// GetCurrentUsage retrieves the current rate limit counters for an account
// Returns read, write, stats, ingest request counts for the current minute
func (r *RateLimiter) GetCurrentUsage(ctx context.Context, accountID uuid.UUID) (read, write, stats, ingest int, err error) {
	minute := time.Now().Unix() / 60
	accountStr := accountID.String()

	keys := []string{
		fmt.Sprintf("ratelimit:read:%s:%d", accountStr, minute),
		fmt.Sprintf("ratelimit:write:%s:%d", accountStr, minute),
		fmt.Sprintf("ratelimit:stats:%s:%d", accountStr, minute),
		fmt.Sprintf("ratelimit:ingest:%s:%d", accountStr, minute),
	}

	r.mu.RLock()
	degraded := r.degraded
	r.mu.RUnlock()

	if degraded || r.redis == nil {
		// In-memory fallback
		read = r.inMemory.getCount(keys[0])
		write = r.inMemory.getCount(keys[1])
		stats = r.inMemory.getCount(keys[2])
		ingest = r.inMemory.getCount(keys[3])
		return read, write, stats, ingest, nil
	}

	// Get from Redis using MGet
	results, err := r.redis.MGet(ctx, keys...).Result()
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpRateLimit)
		// Fall back to in-memory on error
		read = r.inMemory.getCount(keys[0])
		write = r.inMemory.getCount(keys[1])
		stats = r.inMemory.getCount(keys[2])
		ingest = r.inMemory.getCount(keys[3])
		return read, write, stats, ingest, nil
	}

	parseResult := func(i int) int {
		if results[i] == nil {
			return 0
		}
		if s, ok := results[i].(string); ok {
			v, _ := strconv.Atoi(s)
			return v
		}
		return 0
	}

	return parseResult(0), parseResult(1), parseResult(2), parseResult(3), nil
}

// In-memory fallback limiter
type inMemoryLimiter struct {
	counters map[string]*counter
	mu       sync.RWMutex
	stopCh   chan struct{}
}

type counter struct {
	count     int
	expiresAt time.Time
}

func newInMemoryLimiter() *inMemoryLimiter {
	l := &inMemoryLimiter{
		counters: make(map[string]*counter),
		stopCh:   make(chan struct{}),
	}
	go l.cleanup()
	return l
}

func (l *inMemoryLimiter) increment(key string) (int, error) {
	return l.incrementTTL(key, 2*time.Minute)
}

func (l *inMemoryLimiter) incrementTTL(key string, ttl time.Duration) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	c, exists := l.counters[key]

	if !exists || now.After(c.expiresAt) {
		l.counters[key] = &counter{
			count:     1,
			expiresAt: now.Add(ttl),
		}
		return 1, nil
	}

	c.count++
	return c.count, nil
}

func (l *inMemoryLimiter) getCount(key string) int {
	l.mu.RLock()
	defer l.mu.RUnlock()

	c, exists := l.counters[key]
	if !exists || time.Now().After(c.expiresAt) {
		return 0
	}
	return c.count
}

func (l *inMemoryLimiter) cleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	for {
		select {
		case <-l.stopCh:
			ticker.Stop()
			return
		case <-ticker.C:
			l.mu.Lock()
			now := time.Now()
			for key, c := range l.counters {
				if now.After(c.expiresAt) {
					delete(l.counters, key)
				}
			}
			l.mu.Unlock()
		}
	}
}

// stop signals the cleanup goroutine to exit.
func (l *inMemoryLimiter) stop() {
	select {
	case <-l.stopCh:
		// Already closed.
	default:
		close(l.stopCh)
	}
}

// redisIncrExpire atomically increments a key and sets TTL on first write.
// Uses a Lua script to prevent the race between INCR and EXPIRE.
var incrExpireScript = redis.NewScript(`
	local count = redis.call('INCR', KEYS[1])
	if count == 1 then
		redis.call('EXPIRE', KEYS[1], ARGV[1])
	end
	return count
`)

func redisIncrExpire(ctx context.Context, rdb *redis.Client, key string) (int, error) {
	return redisIncrExpireTTL(ctx, rdb, key, 120)
}

func redisIncrExpireTTL(ctx context.Context, rdb *redis.Client, key string, ttlSeconds int) (int, error) {
	result, err := incrExpireScript.Run(ctx, rdb, []string{key}, ttlSeconds).Int()
	if err != nil {
		return 0, err
	}
	return result, nil
}

// allowNFallback counts AllowN calls when Redis is nil or fails. It is created
// on first use, with the process.
var allowNFallback = sync.OnceValue(newInMemoryLimiter)

// AllowN counts one call under key and reports whether it stays within limit
// calls per ttl. Like the other limiters it fails open: without Redis, or when
// Redis errors, it counts in memory instead.
func AllowN(ctx context.Context, client *redis.Client, key string, limit int, ttl time.Duration) (bool, error) {
	ttlSeconds := int(ttl.Seconds())
	if client != nil {
		count, err := redisIncrExpireTTL(ctx, client, key, ttlSeconds)
		if err == nil {
			return count <= limit, nil
		}
		telemetry.RecordRedisError(telemetry.RedisOpRateLimit)
	}
	count, err := allowNFallback().incrementTTL(key, ttl)
	if err != nil {
		return true, err
	}
	return count <= limit, nil
}

// AllowN is the package AllowN on the limiter's Redis client. A nil limiter
// counts in memory.
func (r *RateLimiter) AllowN(ctx context.Context, key string, limit int, ttl time.Duration) (bool, error) {
	if r == nil {
		return AllowN(ctx, nil, key, limit, ttl)
	}
	r.mu.RLock()
	degraded := r.degraded
	r.mu.RUnlock()
	if degraded {
		return AllowN(ctx, nil, key, limit, ttl)
	}
	return AllowN(ctx, r.redis, key, limit, ttl)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// PublicRateLimiter handles rate limiting for public (anonymous) access by IP
type PublicRateLimiter struct {
	redis         *redis.Client
	inMemory      *inMemoryLimiter
	maxRPM        int  // Maximum requests per minute per IP (general)
	statsRPM      int  // Maximum requests per minute per IP (stats endpoints)
	registerRPH   int  // Maximum registrations per hour per IP
	registerLimit bool // Whether registration rate limiting is enabled
	mu            sync.RWMutex
	degraded      bool
	recoverCount  int
	stopHealthCh  chan struct{}
	healthStopped chan struct{}
}

// NewPublicRateLimiter creates a new public rate limiter with specified max RPM
func NewPublicRateLimiter(redisClient *redis.Client, maxRPM, statsRPM int) *PublicRateLimiter {
	r := &PublicRateLimiter{
		redis:         redisClient,
		inMemory:      newInMemoryLimiter(),
		maxRPM:        maxRPM,
		statsRPM:      statsRPM,
		registerRPH:   5,
		registerLimit: true,
		degraded:      false,
		stopHealthCh:  make(chan struct{}),
		healthStopped: make(chan struct{}),
	}
	if redisClient != nil {
		go r.healthCheck()
	} else {
		// No health-check goroutine; close immediately so Stop() does not block.
		close(r.healthStopped)
	}
	return r
}

// WithRegisterLimit configures the registration rate limit (requests per hour per IP).
// Set to 0 to disable.
func (r *PublicRateLimiter) WithRegisterLimit(rph int) *PublicRateLimiter {
	if rph <= 0 {
		r.registerLimit = false
	} else {
		r.registerRPH = rph
		r.registerLimit = true
	}
	return r
}

// Middleware returns a rate limiting middleware for public routes
func (r *PublicRateLimiter) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Rate limit by IP address
		ip := GetClientIP(c)
		key := fmt.Sprintf("public_ratelimit:%s:%d", ip, time.Now().Unix()/60)

		current, err := r.increment(c.Context(), key)
		if err != nil {
			// On error, allow the request
			return c.Next()
		}

		// Set rate limit headers
		c.Set("X-RateLimit-Limit", strconv.Itoa(r.maxRPM))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, r.maxRPM-current)))
		c.Set("X-RateLimit-Reset", strconv.FormatInt((time.Now().Unix()/60+1)*60, 10))

		if current > r.maxRPM {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("public access rate limit of %d requests per minute exceeded", r.maxRPM),
			})
		}

		return c.Next()
	}
}

// StatsMiddleware returns a rate limiting middleware for public stats endpoints (more permissive)
func (r *PublicRateLimiter) StatsMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		ip := GetClientIP(c)
		key := fmt.Sprintf("public_ratelimit:stats:%s:%d", ip, time.Now().Unix()/60)

		current, err := r.increment(c.Context(), key)
		if err != nil {
			return c.Next()
		}

		// Set rate limit headers
		c.Set("X-RateLimit-Limit", strconv.Itoa(r.statsRPM))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, r.statsRPM-current)))
		c.Set("X-RateLimit-Reset", strconv.FormatInt((time.Now().Unix()/60+1)*60, 10))
		c.Set("X-RateLimit-Type", "stats")

		if current > r.statsRPM {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("public stats rate limit of %d requests per minute exceeded", r.statsRPM),
			})
		}

		return c.Next()
	}
}

// RegisterMiddleware returns a rate limiting middleware for the registration endpoint.
// Registration triggers Argon2 hashing which is CPU-expensive, so this uses a much
// stricter limit (5 per hour per IP by default) to prevent abuse.
func (r *PublicRateLimiter) RegisterMiddleware() fiber.Handler {
	if !r.registerLimit {
		return func(c *fiber.Ctx) error { return c.Next() }
	}

	return func(c *fiber.Ctx) error {
		ip := GetClientIP(c)
		key := fmt.Sprintf("register_ratelimit:%s:%d", ip, time.Now().Unix()/3600)

		current, err := r.incrementTTL(c.Context(), key, 7200) // 2h TTL for hourly window
		if err != nil {
			return c.Next()
		}

		c.Set("X-RateLimit-Limit", strconv.Itoa(r.registerRPH))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, r.registerRPH-current)))
		c.Set("X-RateLimit-Reset", strconv.FormatInt((time.Now().Unix()/3600+1)*3600, 10))
		c.Set("X-RateLimit-Type", "register")

		if current > r.registerRPH {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Message: fmt.Sprintf("registration rate limit of %d requests per hour exceeded", r.registerRPH),
			})
		}

		return c.Next()
	}
}

func (r *PublicRateLimiter) increment(ctx context.Context, key string) (int, error) {
	return r.incrementTTL(ctx, key, 120)
}

func (r *PublicRateLimiter) incrementTTL(ctx context.Context, key string, ttlSeconds int) (int, error) {
	r.mu.RLock()
	degraded := r.degraded
	r.mu.RUnlock()

	if degraded || r.redis == nil {
		return r.inMemory.increment(key)
	}

	count, err := redisIncrExpireTTL(ctx, r.redis, key, ttlSeconds)
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpRateLimit)
		r.mu.Lock()
		r.degraded = true
		r.recoverCount = 0
		r.mu.Unlock()
		return r.inMemory.increment(key)
	}

	return count, nil
}

// Stop terminates the health-check goroutine and the in-memory cleanup
// goroutine. Call during graceful shutdown.
func (r *PublicRateLimiter) Stop() {
	select {
	case <-r.stopHealthCh:
		// Already closed.
	default:
		close(r.stopHealthCh)
	}
	<-r.healthStopped
	r.inMemory.stop()
}

// healthCheck periodically pings Redis while in degraded mode. After
// recoveryThreshold consecutive successes it switches back to Redis.
func (r *PublicRateLimiter) healthCheck() {
	defer close(r.healthStopped)
	ticker := time.NewTicker(healthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopHealthCh:
			return
		case <-ticker.C:
			r.mu.RLock()
			degraded := r.degraded
			r.mu.RUnlock()

			if !degraded {
				continue
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := r.redis.Ping(ctx).Err()
			cancel()

			r.mu.Lock()
			if err != nil {
				r.recoverCount = 0
			} else {
				r.recoverCount++
				if r.recoverCount >= recoveryThreshold {
					r.degraded = false
					r.recoverCount = 0
					slog.Info("public rate limiter recovered from degraded mode, switching back to Redis")
				}
			}
			r.mu.Unlock()
		}
	}
}
