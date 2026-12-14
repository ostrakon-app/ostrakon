package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

const (
	apiKeyCachePrefix     = "cache:apikey:"
	apiKeyCacheTTL        = 5 * time.Minute
	accountDenylistPrefix = "denylist:account:"
	sessionDenylistPrefix = "revoked:sid:"
)

// CachedAPIKey represents cached API key data
type CachedAPIKey struct {
	ID        string          `json:"id"`
	AccountID uuid.UUID       `json:"account_id"`
	Plan      domain.PlanTier `json:"plan"`
	Scopes    []string        `json:"scopes"`
}

// Cache handles Redis caching operations
type Cache struct {
	client *redis.Client
}

// NewCache creates a new cache instance
func NewCache(client *redis.Client) *Cache {
	return &Cache{client: client}
}

// GetAPIKey retrieves a cached API key by its hash
func (c *Cache) GetAPIKey(ctx context.Context, keyHash string) (*CachedAPIKey, error) {
	key := apiKeyCachePrefix + keyHash

	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil // Cache miss
		}
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return nil, fmt.Errorf("failed to get cached API key: %w", err)
	}

	var cached CachedAPIKey
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cached API key: %w", err)
	}

	return &cached, nil
}

// SetAPIKey caches an API key
func (c *Cache) SetAPIKey(ctx context.Context, keyHash string, apiKey *CachedAPIKey) error {
	key := apiKeyCachePrefix + keyHash

	data, err := json.Marshal(apiKey)
	if err != nil {
		return fmt.Errorf("failed to marshal API key: %w", err)
	}

	if err := c.client.Set(ctx, key, data, apiKeyCacheTTL).Err(); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return fmt.Errorf("failed to cache API key: %w", err)
	}

	return nil
}

// InvalidateAPIKey removes an API key from cache
func (c *Cache) InvalidateAPIKey(ctx context.Context, keyHash string) error {
	key := apiKeyCachePrefix + keyHash

	if err := c.client.Del(ctx, key).Err(); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return fmt.Errorf("failed to invalidate cached API key: %w", err)
	}

	return nil
}

// InvalidateAPIKeyByID removes an API key from cache by its ID prefix
// Uses SCAN instead of KEYS to avoid blocking Redis on large keyspaces
func (c *Cache) InvalidateAPIKeyByPattern(ctx context.Context, pattern string) error {
	matchPattern := apiKeyCachePrefix + pattern + "*"
	var cursor uint64
	const batchSize = 100

	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, matchPattern, batchSize).Result()
		if err != nil {
			telemetry.RecordRedisError(telemetry.RedisOpCache)
			return fmt.Errorf("failed to scan cache keys: %w", err)
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				telemetry.RecordRedisError(telemetry.RedisOpCache)
				return fmt.Errorf("failed to delete cache keys: %w", err)
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}

// InvalidateAPIKeysByAccount removes every cached API key belonging to the
// account. Account deletion removes the key rows, so their hashes cannot be
// looked up anymore: the entries are found by scanning the cache and comparing
// the account ID they carry. Uses SCAN instead of KEYS to avoid blocking Redis.
//
// Keys are collected across the whole scan and deleted once at the end: a DEL
// during the scan can make SCAN skip keys, and a deleted account's key must not
// survive in the cache.
func (c *Cache) InvalidateAPIKeysByAccount(ctx context.Context, accountID uuid.UUID) error {
	var cursor uint64
	const batchSize = 100
	var stale []string

	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, apiKeyCachePrefix+"*", batchSize).Result()
		if err != nil {
			telemetry.RecordRedisError(telemetry.RedisOpCache)
			return fmt.Errorf("failed to scan cached API keys: %w", err)
		}

		if len(keys) > 0 {
			values, err := c.client.MGet(ctx, keys...).Result()
			if err != nil {
				telemetry.RecordRedisError(telemetry.RedisOpCache)
				return fmt.Errorf("failed to read cached API keys: %w", err)
			}

			for i, raw := range values {
				data, ok := raw.(string)
				if !ok {
					continue
				}
				var cached CachedAPIKey
				if err := json.Unmarshal([]byte(data), &cached); err != nil {
					continue
				}
				if cached.AccountID == accountID {
					stale = append(stale, keys[i])
				}
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	if len(stale) > 0 {
		if err := c.client.Del(ctx, stale...).Err(); err != nil {
			telemetry.RecordRedisError(telemetry.RedisOpCache)
			return fmt.Errorf("failed to delete cached API keys: %w", err)
		}
	}

	return nil
}

// DenyAccount marks every JWT of the account as revoked for ttl. The entry is
// keyed by account, so a single write covers every token issued before the
// deletion; ttl should be the JWT lifetime, after which no token can be valid.
func (c *Cache) DenyAccount(ctx context.Context, accountID uuid.UUID, ttl time.Duration) error {
	key := accountDenylistPrefix + accountID.String()

	if err := c.client.Set(ctx, key, "1", ttl).Err(); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return fmt.Errorf("failed to deny account: %w", err)
	}

	return nil
}

// IsAccountDenied reports whether the account's JWTs are revoked.
func (c *Cache) IsAccountDenied(ctx context.Context, accountID uuid.UUID) (bool, error) {
	key := accountDenylistPrefix + accountID.String()

	n, err := c.client.Exists(ctx, key).Result()
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return false, fmt.Errorf("failed to check account denylist: %w", err)
	}

	return n > 0, nil
}

// DenySession marks the access tokens bound to a session (their sid claim, the
// refresh token family id) as revoked for ttl. ttl should be the access token
// lifetime, after which no token issued for the session can be valid.
func (c *Cache) DenySession(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	key := sessionDenylistPrefix + sessionID.String()

	if err := c.client.Set(ctx, key, "1", ttl).Err(); err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return fmt.Errorf("failed to deny session: %w", err)
	}

	return nil
}

// IsSessionDenied reports whether the session's access tokens are revoked. It
// costs one EXISTS.
func (c *Cache) IsSessionDenied(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	key := sessionDenylistPrefix + sessionID.String()

	n, err := c.client.Exists(ctx, key).Result()
	if err != nil {
		telemetry.RecordRedisError(telemetry.RedisOpCache)
		return false, fmt.Errorf("failed to check session denylist: %w", err)
	}

	return n > 0, nil
}

// Health checks Redis connection
func (c *Cache) Health(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}
