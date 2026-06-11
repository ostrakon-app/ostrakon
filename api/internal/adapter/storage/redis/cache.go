package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/hoka/becounted/internal/core/domain"
)

const (
	apiKeyCachePrefix = "cache:apikey:"
	apiKeyCacheTTL    = 5 * time.Minute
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
		return fmt.Errorf("failed to cache API key: %w", err)
	}

	return nil
}

// InvalidateAPIKey removes an API key from cache
func (c *Cache) InvalidateAPIKey(ctx context.Context, keyHash string) error {
	key := apiKeyCachePrefix + keyHash

	if err := c.client.Del(ctx, key).Err(); err != nil {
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
			return fmt.Errorf("failed to scan cache keys: %w", err)
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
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

// Health checks Redis connection
func (c *Cache) Health(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}
