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
	oidcStatePrefix  = "oidc:state:"
	oidcStepUpPrefix = "oidc:stepup:"
)

var _ port.OIDCFlowStore = (*OIDCFlowStore)(nil)

// OIDCFlowStore keeps pending OIDC flows and step-up marks in Redis.
type OIDCFlowStore struct {
	client *redis.Client
}

// NewOIDCFlowStore creates a flow store on a Redis client.
func NewOIDCFlowStore(client *redis.Client) *OIDCFlowStore {
	return &OIDCFlowStore{client: client}
}

func (s *OIDCFlowStore) SaveFlow(ctx context.Context, state string, flow port.OIDCFlow, ttl time.Duration) error {
	data, err := json.Marshal(flow)
	if err != nil {
		return fmt.Errorf("failed to marshal oidc flow: %w", err)
	}
	if err := s.client.Set(ctx, oidcStatePrefix+state, data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to save oidc flow: %w", err)
	}
	return nil
}

// TakeFlow reads and deletes the flow with GETDEL, so a state works once.
func (s *OIDCFlowStore) TakeFlow(ctx context.Context, state string) (*port.OIDCFlow, error) {
	data, err := s.client.GetDel(ctx, oidcStatePrefix+state).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to take oidc flow: %w", err)
	}
	var flow port.OIDCFlow
	if err := json.Unmarshal(data, &flow); err != nil {
		return nil, fmt.Errorf("failed to unmarshal oidc flow: %w", err)
	}
	return &flow, nil
}

func (s *OIDCFlowStore) MarkStepUp(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	if sessionID == uuid.Nil {
		return errors.New("step-up needs a session id")
	}
	if err := s.client.Set(ctx, oidcStepUpPrefix+sessionID.String(), "1", ttl).Err(); err != nil {
		return fmt.Errorf("failed to mark step-up: %w", err)
	}
	return nil
}

func (s *OIDCFlowStore) HasStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	if sessionID == uuid.Nil {
		return false, nil
	}
	n, err := s.client.Exists(ctx, oidcStepUpPrefix+sessionID.String()).Result()
	if err != nil {
		return false, fmt.Errorf("failed to check step-up: %w", err)
	}
	return n > 0, nil
}
