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
	mu      sync.Mutex
	flows   map[string]port.OIDCFlow
	codes   map[string]port.OIDCCLICode
	pending map[string]port.OIDCCLIPending
	stepUp  map[uuid.UUID]bool

	// Error injection
	SaveFlowErr       error
	TakeFlowErr       error
	SaveCLICodeErr    error
	TakeCLICodeErr    error
	SavePendingCLIErr error
	GetPendingCLIErr  error
	TakePendingCLIErr error
	MarkStepUpErr     error
	HasStepUpErr      error
}

func NewMockOIDCFlowStore() *MockOIDCFlowStore {
	return &MockOIDCFlowStore{flows: map[string]port.OIDCFlow{}, codes: map[string]port.OIDCCLICode{}, pending: map[string]port.OIDCCLIPending{}, stepUp: map[uuid.UUID]bool{}}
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

func (m *MockOIDCFlowStore) SaveCLICode(ctx context.Context, codeHash string, code port.OIDCCLICode, ttl time.Duration) error {
	if m.SaveCLICodeErr != nil {
		return m.SaveCLICodeErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codes[codeHash] = code
	return nil
}

func (m *MockOIDCFlowStore) TakeCLICode(ctx context.Context, codeHash string) (*port.OIDCCLICode, error) {
	if m.TakeCLICodeErr != nil {
		return nil, m.TakeCLICodeErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	code, ok := m.codes[codeHash]
	if !ok {
		return nil, nil
	}
	delete(m.codes, codeHash)
	return &code, nil
}

func (m *MockOIDCFlowStore) SavePendingCLI(ctx context.Context, idHash string, p port.OIDCCLIPending, ttl time.Duration) error {
	if m.SavePendingCLIErr != nil {
		return m.SavePendingCLIErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending[idHash] = p
	return nil
}

func (m *MockOIDCFlowStore) GetPendingCLI(ctx context.Context, idHash string) (*port.OIDCCLIPending, error) {
	if m.GetPendingCLIErr != nil {
		return nil, m.GetPendingCLIErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pending[idHash]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (m *MockOIDCFlowStore) TakePendingCLI(ctx context.Context, idHash string) (*port.OIDCCLIPending, error) {
	if m.TakePendingCLIErr != nil {
		return nil, m.TakePendingCLIErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pending[idHash]
	if !ok {
		return nil, nil
	}
	delete(m.pending, idHash)
	return &p, nil
}

// ExpirePendingCLI drops every pending CLI approval, like their TTL would.
func (m *MockOIDCFlowStore) ExpirePendingCLI() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending = map[string]port.OIDCCLIPending{}
}

// ExpireCLICodes drops every pending CLI code, like their TTL would.
func (m *MockOIDCFlowStore) ExpireCLICodes() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codes = map[string]port.OIDCCLICode{}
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

// Codes returns how many CLI codes are pending.
func (m *MockOIDCFlowStore) Codes() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.codes)
}

// PendingCLI returns how many CLI approvals are pending.
func (m *MockOIDCFlowStore) PendingCLI() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pending)
}
