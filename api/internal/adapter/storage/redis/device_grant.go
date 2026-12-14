package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

const (
	deviceCodePrefix = "device:code:"
	deviceUserPrefix = "device:user:"
	devicePollPrefix = "device:poll:"
)

var _ port.DeviceGrantStore = (*DeviceGrantStore)(nil)

// DeviceGrantStore keeps pending device grants in Redis.
type DeviceGrantStore struct {
	client *redis.Client
}

// NewDeviceGrantStore creates a device grant store on a Redis client.
func NewDeviceGrantStore(client *redis.Client) *DeviceGrantStore {
	return &DeviceGrantStore{client: client}
}

func (s *DeviceGrantStore) Create(ctx context.Context, deviceHash, userHash string, grant port.DeviceGrant, ttl time.Duration) error {
	data, err := json.Marshal(grant)
	if err != nil {
		return fmt.Errorf("failed to marshal device grant: %w", err)
	}
	pipe := s.client.TxPipeline()
	pipe.Set(ctx, deviceCodePrefix+deviceHash, data, ttl)
	pipe.Set(ctx, deviceUserPrefix+userHash, deviceHash, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("failed to save device grant: %w", err)
	}
	return nil
}

func (s *DeviceGrantStore) PeekByUserCode(ctx context.Context, userHash string) (*port.DeviceGrant, error) {
	deviceHash, err := s.client.Get(ctx, deviceUserPrefix+userHash).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read device user code: %w", err)
	}
	data, err := s.client.Get(ctx, deviceCodePrefix+deviceHash).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read device grant: %w", err)
	}
	return decodeDeviceGrant(data)
}

func (s *DeviceGrantStore) Decide(ctx context.Context, userHash string, status port.DeviceStatus, accountID uuid.UUID) (bool, error) {
	// GETDEL makes the decision single: a second approve or deny finds nothing.
	deviceHash, err := s.client.GetDel(ctx, deviceUserPrefix+userHash).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("failed to take device user code: %w", err)
	}
	key := deviceCodePrefix + deviceHash
	data, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("failed to read device grant: %w", err)
	}
	grant, err := decodeDeviceGrant(data)
	if err != nil {
		return false, err
	}
	grant.Status = status
	if status == port.DeviceStatusApproved {
		grant.AccountID = accountID
	}
	updated, err := json.Marshal(grant)
	if err != nil {
		return false, fmt.Errorf("failed to marshal device grant: %w", err)
	}
	// XX KEEPTTL: never resurrect an expired grant, never extend its life.
	err = s.client.SetArgs(ctx, key, updated, redis.SetArgs{Mode: "XX", KeepTTL: true}).Err()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("failed to save device decision: %w", err)
	}
	return true, nil
}

func (s *DeviceGrantStore) Poll(ctx context.Context, deviceHash string, interval time.Duration) (*port.DeviceGrant, bool, error) {
	key := deviceCodePrefix + deviceHash
	data, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("failed to read device grant: %w", err)
	}
	grant, err := decodeDeviceGrant(data)
	if err != nil {
		return nil, false, err
	}
	if grant.Status != port.DeviceStatusPending {
		// Decided: hand it over once.
		taken, err := s.client.GetDel(ctx, key).Bytes()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				return nil, false, nil
			}
			return nil, false, fmt.Errorf("failed to take device grant: %w", err)
		}
		got, err := decodeDeviceGrant(taken)
		return got, false, err
	}
	// SET NX: the key is there while the poller must wait.
	fresh, err := s.client.SetNX(ctx, devicePollPrefix+deviceHash, "1", interval).Result()
	if err != nil {
		return nil, false, fmt.Errorf("failed to mark device poll: %w", err)
	}
	return grant, !fresh, nil
}

func decodeDeviceGrant(data []byte) (*port.DeviceGrant, error) {
	var grant port.DeviceGrant
	if err := json.Unmarshal(data, &grant); err != nil {
		return nil, fmt.Errorf("failed to unmarshal device grant: %w", err)
	}
	return &grant, nil
}
