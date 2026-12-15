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

// The scripts below build the device key from ARGV or from a stored value, which is
// not Redis Cluster safe (keys must be declared in KEYS). Single node Redis only.

// decideScript records the single decision of a user code in one step: it needs a
// pending grant, sets its status (and the approver) keeping the TTL, and drops the
// user key only then, so a failure never burns the code. KEYS[1] user key,
// ARGV[1] device key prefix, ARGV[2] status, ARGV[3] account id ("" for a denial).
var decideScript = redis.NewScript(`
local dev = redis.call('GET', KEYS[1])
if not dev then return 0 end
local key = ARGV[1] .. dev
local data = redis.call('GET', key)
if not data then
  redis.call('DEL', KEYS[1])
  return 0
end
local grant = cjson.decode(data)
if grant.status ~= 'pending' then
  redis.call('DEL', KEYS[1])
  return 0
end
grant.status = ARGV[2]
if ARGV[3] ~= '' then grant.account_id = ARGV[3] end
redis.call('SET', key, cjson.encode(grant), 'KEEPTTL')
redis.call('DEL', KEYS[1])
return 1
`)

// pollScript reads a grant for the token endpoint. A denied grant is deleted and
// returned once. An approved one is marked issuing (so only one poller mints the
// session) and returned with its approved status. Anything else is returned as is.
var pollScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then return false end
local grant = cjson.decode(data)
if grant.status == 'denied' then
  redis.call('DEL', KEYS[1])
elseif grant.status == 'approved' then
  grant.status = 'issuing'
  redis.call('SET', KEYS[1], cjson.encode(grant), 'KEEPTTL')
end
return data
`)

// releaseScript puts an issuing grant back to approved after a failed mint.
var releaseScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then return 0 end
local grant = cjson.decode(data)
if grant.status ~= 'issuing' then return 0 end
grant.status = 'approved'
redis.call('SET', KEYS[1], cjson.encode(grant), 'KEEPTTL')
return 1
`)

func (s *DeviceGrantStore) Decide(ctx context.Context, userHash string, status port.DeviceStatus, accountID uuid.UUID) (bool, error) {
	account := ""
	if status == port.DeviceStatusApproved {
		account = accountID.String()
	}
	n, err := decideScript.Run(ctx, s.client, []string{deviceUserPrefix + userHash}, deviceCodePrefix, string(status), account).Int()
	if err != nil {
		return false, fmt.Errorf("failed to save device decision: %w", err)
	}
	return n == 1, nil
}

func (s *DeviceGrantStore) Poll(ctx context.Context, deviceHash string, interval time.Duration) (*port.DeviceGrant, bool, error) {
	raw, err := pollScript.Run(ctx, s.client, []string{deviceCodePrefix + deviceHash}).Text()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("failed to read device grant: %w", err)
	}
	grant, err := decodeDeviceGrant([]byte(raw))
	if err != nil {
		return nil, false, err
	}
	if grant.Status == port.DeviceStatusApproved || grant.Status == port.DeviceStatusDenied {
		return grant, false, nil
	}
	// SET NX: the key is there while the poller must wait.
	fresh, err := s.client.SetNX(ctx, devicePollPrefix+deviceHash, "1", interval).Result()
	if err != nil {
		return nil, false, fmt.Errorf("failed to mark device poll: %w", err)
	}
	return grant, !fresh, nil
}

func (s *DeviceGrantStore) Finish(ctx context.Context, deviceHash string) error {
	if err := s.client.Del(ctx, deviceCodePrefix+deviceHash).Err(); err != nil {
		return fmt.Errorf("failed to delete device grant: %w", err)
	}
	return nil
}

func (s *DeviceGrantStore) Release(ctx context.Context, deviceHash string) error {
	if err := releaseScript.Run(ctx, s.client, []string{deviceCodePrefix + deviceHash}).Err(); err != nil {
		return fmt.Errorf("failed to release device grant: %w", err)
	}
	return nil
}

func decodeDeviceGrant(data []byte) (*port.DeviceGrant, error) {
	var grant port.DeviceGrant
	if err := json.Unmarshal(data, &grant); err != nil {
		return nil, fmt.Errorf("failed to unmarshal device grant: %w", err)
	}
	return &grant, nil
}
