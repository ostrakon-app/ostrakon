package mock

import (
	"context"
	"sort"
	"sync"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockPaneRepository implements port.PaneRepository for testing.
//
// Every read and write returns a deep copy so tests exercise real persistence:
// mutating a returned pane does not mutate the stored one, and removing a write
// from the implementation makes persistence assertions fail.
type MockPaneRepository struct {
	mu    sync.RWMutex
	panes map[uuid.UUID]*domain.Pane
	// defaultsApplied is the pane_defaults_applied trace, keyed account|scope.
	defaultsApplied map[string]bool

	// Error injection
	CreateErr             error
	ListByScopeErr        error
	ListPublicErr         error
	GetErr                error
	UpdateErr             error
	DeleteErr             error
	ListByAccountErr      error
	HasDefaultsAppliedErr error
	ApplyDefaultsErr      error
	ReorderErr            error
}

func NewMockPaneRepository() *MockPaneRepository {
	return &MockPaneRepository{
		panes:           make(map[uuid.UUID]*domain.Pane),
		defaultsApplied: make(map[string]bool),
	}
}

func (m *MockPaneRepository) Create(ctx context.Context, pane *domain.Pane) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored := clonePane(pane)
	// Like the SQL repository: a new pane goes to the end of its scope.
	next := 0
	for _, other := range m.panes {
		if other.AccountID == pane.AccountID && other.ScopeType == pane.ScopeType && other.ScopeID == pane.ScopeID && other.Position >= next {
			next = other.Position + 1
		}
	}
	stored.Position = next
	m.panes[pane.ID] = stored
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
		if result[i].Position != result[j].Position {
			return result[i].Position < result[j].Position
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (m *MockPaneRepository) ListPublicByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.Pane, error) {
	if m.ListPublicErr != nil {
		return nil, m.ListPublicErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Pane, 0)
	for _, pane := range m.panes {
		if pane.ScopeType == domain.PaneScopeTrigger && pane.ScopeID == triggerID && pane.Public {
			result = append(result, clonePane(pane))
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Position != result[j].Position {
			return result[i].Position < result[j].Position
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
	if update.Width != nil {
		updated.Width = *update.Width
	}
	if update.Public != nil {
		updated.Public = *update.Public
	}
	m.panes[id] = updated
	return clonePane(updated), nil
}

func (m *MockPaneRepository) MakePrivate(ctx context.Context, id uuid.UUID) (*domain.Pane, error) {
	if m.UpdateErr != nil {
		return nil, m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.panes[id]
	if !ok || !stored.Public || stored.ScopeType != domain.PaneScopeTrigger {
		return nil, nil
	}
	updated := clonePane(stored)
	updated.Public = false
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

func (m *MockPaneRepository) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]*domain.Pane, error) {
	if m.ListByAccountErr != nil {
		return nil, m.ListByAccountErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Pane, 0)
	for _, pane := range m.panes {
		if pane.AccountID == accountID {
			result = append(result, clonePane(pane))
		}
	}
	return result, nil
}

func (m *MockPaneRepository) Reorder(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, ids []uuid.UUID) (bool, error) {
	if m.ReorderErr != nil {
		return false, m.ReorderErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		pane, ok := m.panes[id]
		if !ok || pane.AccountID != accountID || string(pane.ScopeType) != scopeType || pane.ScopeID != scopeID {
			return false, nil
		}
	}
	for i, id := range ids {
		m.panes[id].Position = i
	}
	return true, nil
}

func (m *MockPaneRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.panes = make(map[uuid.UUID]*domain.Pane)
	m.defaultsApplied = make(map[string]bool)
	m.HasDefaultsAppliedErr = nil
	m.ApplyDefaultsErr = nil
	m.CreateErr = nil
	m.ListByScopeErr = nil
	m.ListPublicErr = nil
	m.GetErr = nil
	m.UpdateErr = nil
	m.DeleteErr = nil
	m.ListByAccountErr = nil
	m.ReorderErr = nil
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

func defaultsKey(accountID uuid.UUID, scopeType string, scopeID uuid.UUID) string {
	return accountID.String() + "|" + scopeType + "|" + scopeID.String()
}

func (m *MockPaneRepository) HasDefaultsApplied(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID) (bool, error) {
	if m.HasDefaultsAppliedErr != nil {
		return false, m.HasDefaultsAppliedErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultsApplied[defaultsKey(accountID, scopeType, scopeID)], nil
}

func (m *MockPaneRepository) ApplyDefaults(ctx context.Context, accountID uuid.UUID, scopeType string, scopeID uuid.UUID, panes []*domain.Pane) (bool, error) {
	if m.ApplyDefaultsErr != nil {
		return false, m.ApplyDefaultsErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := defaultsKey(accountID, scopeType, scopeID)
	if m.defaultsApplied[key] {
		return false, nil
	}
	m.defaultsApplied[key] = true
	for _, pane := range panes {
		m.panes[pane.ID] = clonePane(pane)
	}
	return true, nil
}
