package mock

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// MockGroupRepository implements port.GroupRepository for testing
type MockGroupRepository struct {
	mu     sync.RWMutex
	groups map[uuid.UUID]*domain.Group

	// Error injection
	CreateErr            error
	GetByIDErr           error
	GetByOwnerErr        error
	GetByOwnerAndNameErr error
	UpdateErr            error
	DeleteErr            error
}

func NewMockGroupRepository() *MockGroupRepository {
	return &MockGroupRepository{
		groups: make(map[uuid.UUID]*domain.Group),
	}
}

func (m *MockGroupRepository) Create(ctx context.Context, group *domain.Group) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups[group.ID] = group
	return nil
}

func (m *MockGroupRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Group, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if group, ok := m.groups[id]; ok {
		return group, nil
	}
	return nil, nil
}

func (m *MockGroupRepository) GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Group, error) {
	if m.GetByOwnerErr != nil {
		return nil, m.GetByOwnerErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Group, 0)
	for _, group := range m.groups {
		if string(group.OwnerType) == ownerType && group.OwnerID == ownerID {
			result = append(result, group)
		}
	}
	return result, nil
}

func (m *MockGroupRepository) GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Group, error) {
	if m.GetByOwnerAndNameErr != nil {
		return nil, m.GetByOwnerAndNameErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, group := range m.groups {
		if string(group.OwnerType) == ownerType && group.OwnerID == ownerID && group.Name == name {
			return group, nil
		}
	}
	return nil, nil
}

func (m *MockGroupRepository) Update(ctx context.Context, group *domain.Group) error {
	if m.UpdateErr != nil {
		return m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.groups[group.ID]; ok {
		m.groups[group.ID] = group
	}
	return nil
}

func (m *MockGroupRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.groups, id)
	return nil
}

func (m *MockGroupRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups = make(map[uuid.UUID]*domain.Group)
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByOwnerErr = nil
	m.GetByOwnerAndNameErr = nil
	m.UpdateErr = nil
	m.DeleteErr = nil
}

// Ensure interface compliance
var _ port.GroupRepository = (*MockGroupRepository)(nil)
