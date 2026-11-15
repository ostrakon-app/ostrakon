package mock

import (
	"context"
	"sort"
	"sync"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

// MockPaneRepository implements port.PaneRepository for testing.
//
// Every read and write returns a deep copy so tests exercise real persistence:
// mutating a returned pane does not mutate the stored one, and removing a write
// from the implementation makes persistence assertions fail.
type MockPaneRepository struct {
	mu    sync.RWMutex
	panes map[uuid.UUID]*domain.Pane

	// Error injection
	CreateErr              error
	ListByScopeErr         error
	GetErr                 error
	UpdateErr              error
	DeleteErr              error
	SetPinnedErr           error
	ListPinnedByAccountErr error
}

func NewMockPaneRepository() *MockPaneRepository {
	return &MockPaneRepository{
		panes: make(map[uuid.UUID]*domain.Pane),
	}
}

func (m *MockPaneRepository) Create(ctx context.Context, pane *domain.Pane) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.panes[pane.ID] = clonePane(pane)
	return nil
}

func (m *MockPaneRepository) ListByScope(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) ([]*domain.Pane, error) {
	if m.ListByScopeErr != nil {
		return nil, m.ListByScopeErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Pane, 0)
	for _, pane := range m.panes {
		if pane.AccountID == accountID && string(pane.ScopeType) == scopeType && pane.ScopeID == scopeID {
			result = append(result, clonePane(pane))
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Pinned != result[j].Pinned {
			return result[i].Pinned
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (m *MockPaneRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Pane, error) {
	if m.GetErr != nil {
		return nil, m.GetErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if pane, ok := m.panes[id]; ok {
		return clonePane(pane), nil
	}
	return nil, nil
}

func (m *MockPaneRepository) Update(ctx context.Context, id uuid.UUID, accountID uuid.UUID, update port.PaneUpdate) (*domain.Pane, error) {
	if m.UpdateErr != nil {
		return nil, m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	stored, ok := m.panes[id]
	if !ok || stored.AccountID != accountID {
		return nil, nil
	}

	updated := clonePane(stored)
	if update.Name != nil {
		updated.Name = *update.Name
	}
	if update.Config != nil {
		updated.Config = clonePaneConfig(*update.Config)
	}
	if update.Pinned != nil {
		updated.Pinned = *update.Pinned
	}
	m.panes[id] = updated
	return clonePane(updated), nil
}

func (m *MockPaneRepository) Delete(ctx context.Context, id uuid.UUID, accountID uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if stored, ok := m.panes[id]; ok && stored.AccountID == accountID {
		delete(m.panes, id)
	}
	return nil
}

func (m *MockPaneRepository) SetPinned(ctx context.Context, id uuid.UUID, accountID uuid.UUID, pinned *bool) (*domain.Pane, error) {
	if m.SetPinnedErr != nil {
		return nil, m.SetPinnedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	stored, ok := m.panes[id]
	if !ok || stored.AccountID != accountID {
		return nil, nil
	}

	updated := clonePane(stored)
	if pinned != nil {
		updated.Pinned = *pinned
	} else {
		updated.Pinned = !updated.Pinned
	}
	m.panes[id] = updated
	return clonePane(updated), nil
}

func (m *MockPaneRepository) ListPinnedByAccount(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error) {
	if m.ListPinnedByAccountErr != nil {
		return nil, m.ListPinnedByAccountErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Pane, 0)
	for _, pane := range m.panes {
		if pane.AccountID == accountID && pane.Pinned {
			result = append(result, clonePane(pane))
		}
	}
	return result, nil
}

func (m *MockPaneRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.panes = make(map[uuid.UUID]*domain.Pane)
	m.CreateErr = nil
	m.ListByScopeErr = nil
	m.GetErr = nil
	m.UpdateErr = nil
	m.DeleteErr = nil
	m.SetPinnedErr = nil
	m.ListPinnedByAccountErr = nil
}

func clonePane(pane *domain.Pane) *domain.Pane {
	if pane == nil {
		return nil
	}
	clone := *pane
	clone.Config = clonePaneConfig(pane.Config)
	return &clone
}

func clonePaneConfig(config domain.PaneConfig) domain.PaneConfig {
	clone := config
	if config.Filters != nil {
		clone.Filters = cloneJSONValue(config.Filters).(map[string]any)
	}
	return clone
}

func cloneJSONValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		clone := make(map[string]any, len(v))
		for key, child := range v {
			clone[key] = cloneJSONValue(child)
		}
		return clone
	case []any:
		clone := make([]any, len(v))
		for i, child := range v {
			clone[i] = cloneJSONValue(child)
		}
		return clone
	default:
		return value
	}
}

// Ensure interface compliance
var _ port.PaneRepository = (*MockPaneRepository)(nil)
