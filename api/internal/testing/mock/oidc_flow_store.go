package mock

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockOIDCFlowStore implements port.OIDCFlowStore in memory. Expiry is not
// simulated: tests call ExpireStepUp.
type MockOIDCFlowStore struct {
	mu     sync.Mutex
	flows  map[string]port.OIDCFlow
	stepUp map[uuid.UUID]bool

	// Error injection
	SaveFlowErr   error
	TakeFlowErr   error
	MarkStepUpErr error
	HasStepUpErr  error
}

func NewMockOIDCFlowStore() *MockOIDCFlowStore {
	return &MockOIDCFlowStore{flows: map[string]port.OIDCFlow{}, stepUp: map[uuid.UUID]bool{}}
}

func (m *MockOIDCFlowStore) SaveFlow(ctx context.Context, state string, flow port.OIDCFlow, ttl time.Duration) error {
	if m.SaveFlowErr != nil {
		return m.SaveFlowErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flows[state] = flow
	return nil
}

func (m *MockOIDCFlowStore) TakeFlow(ctx context.Context, state string) (*port.OIDCFlow, error) {
	if m.TakeFlowErr != nil {
		return nil, m.TakeFlowErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	flow, ok := m.flows[state]
	if !ok {
		return nil, nil
	}
	delete(m.flows, state)
	return &flow, nil
}

func (m *MockOIDCFlowStore) MarkStepUp(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	if m.MarkStepUpErr != nil {
		return m.MarkStepUpErr
	}
	if sessionID == uuid.Nil {
		return errors.New("step-up needs a session id")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stepUp[sessionID] = true
	return nil
}

func (m *MockOIDCFlowStore) HasStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	if m.HasStepUpErr != nil {
		return false, m.HasStepUpErr
	}
	if sessionID == uuid.Nil {
		return false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stepUp[sessionID], nil
}

// ExpireStepUp drops the step-up mark of a session, like its TTL would.
func (m *MockOIDCFlowStore) ExpireStepUp(sessionID uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.stepUp, sessionID)
}

// Flows returns how many flows are pending.
func (m *MockOIDCFlowStore) Flows() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.flows)
}
