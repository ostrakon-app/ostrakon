package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockDeviceGrantStore implements port.DeviceGrantStore in memory. Expiry and the
// poll interval are not simulated: tests call Expire and ClearPoll.
type MockDeviceGrantStore struct {
	mu     sync.Mutex
	byDev  map[string]port.DeviceGrant
	byUser map[string]string // user hash -> device hash
	polled map[string]bool

	// Error injection
	Err error
}

func NewMockDeviceGrantStore() *MockDeviceGrantStore {
	return &MockDeviceGrantStore{
		byDev:  map[string]port.DeviceGrant{},
		byUser: map[string]string{},
		polled: map[string]bool{},
	}
}

func (m *MockDeviceGrantStore) Create(ctx context.Context, deviceHash, userHash string, grant port.DeviceGrant, ttl time.Duration) error {
	if m.Err != nil {
		return m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byDev[deviceHash] = grant
	m.byUser[userHash] = deviceHash
	return nil
}

func (m *MockDeviceGrantStore) PeekByUserCode(ctx context.Context, userHash string) (*port.DeviceGrant, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	dev, ok := m.byUser[userHash]
	if !ok {
		return nil, nil
	}
	grant, ok := m.byDev[dev]
	if !ok {
		return nil, nil
	}
	return &grant, nil
}

func (m *MockDeviceGrantStore) Decide(ctx context.Context, userHash string, status port.DeviceStatus, accountID uuid.UUID) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	dev, ok := m.byUser[userHash]
	if !ok {
		return false, nil
	}
	grant, ok := m.byDev[dev]
	if !ok || grant.Status != port.DeviceStatusPending {
		delete(m.byUser, userHash)
		return false, nil
	}
	delete(m.byUser, userHash)
	grant.Status = status
	if status == port.DeviceStatusApproved {
		grant.AccountID = accountID
	}
	m.byDev[dev] = grant
	return true, nil
}

func (m *MockDeviceGrantStore) Poll(ctx context.Context, deviceHash string, interval time.Duration) (*port.DeviceGrant, bool, error) {
	if m.Err != nil {
		return nil, false, m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	grant, ok := m.byDev[deviceHash]
	if !ok {
		return nil, false, nil
	}
	switch grant.Status {
	case port.DeviceStatusDenied:
		delete(m.byDev, deviceHash)
		return &grant, false, nil
	case port.DeviceStatusApproved:
		claimed := grant
		grant.Status = port.DeviceStatusIssuing
		m.byDev[deviceHash] = grant
		return &claimed, false, nil
	}
	slow := m.polled[deviceHash]
	m.polled[deviceHash] = true
	return &grant, slow, nil
}

func (m *MockDeviceGrantStore) Finish(ctx context.Context, deviceHash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.Err != nil {
		return m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.byDev, deviceHash)
	return nil
}

func (m *MockDeviceGrantStore) Release(ctx context.Context, deviceHash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.Err != nil {
		return m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if g, ok := m.byDev[deviceHash]; ok && g.Status == port.DeviceStatusIssuing {
		g.Status = port.DeviceStatusApproved
		m.byDev[deviceHash] = g
	}
	return nil
}

// ClearPoll forgets the poll marks, as if the interval had passed.
func (m *MockDeviceGrantStore) ClearPoll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.polled = map[string]bool{}
}

// Expire drops every grant, as if the ttl had passed.
func (m *MockDeviceGrantStore) Expire() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byDev = map[string]port.DeviceGrant{}
	m.byUser = map[string]string{}
}
