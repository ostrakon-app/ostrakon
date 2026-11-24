package mock

import (
	"context"
	"sort"
	"sync"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockLoginEventRepository implements port.LoginEventRepository for testing.
type MockLoginEventRepository struct {
	mu     sync.RWMutex
	events []*domain.LoginEvent

	// Error injection
	CreateErr           error
	ListByAccountIDErr  error
	PruneByAccountIDErr error
}

func NewMockLoginEventRepository() *MockLoginEventRepository {
	return &MockLoginEventRepository{}
}

func (m *MockLoginEventRepository) Create(ctx context.Context, event *domain.LoginEvent) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	clone := *event
	m.events = append(m.events, &clone)
	return nil
}

func (m *MockLoginEventRepository) ListByAccountID(ctx context.Context, accountID uuid.UUID, limit int, cursor *domain.LoginEventCursor) ([]*domain.LoginEvent, error) {
	if m.ListByAccountIDErr != nil {
		return nil, m.ListByAccountIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*domain.LoginEvent, 0)
	for _, event := range m.events {
		if event.AccountID != accountID {
			continue
		}
		if cursor != nil && !loginEventBefore(event, cursor) {
			continue
		}
		clone := *event
		result = append(result, &clone)
	}
	sort.Slice(result, func(i, j int) bool {
		return loginEventAfter(result[i], result[j])
	})
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

// loginEventBefore reports whether event sorts before the cursor in
// (created_at desc, id desc) order.
func loginEventBefore(event *domain.LoginEvent, cursor *domain.LoginEventCursor) bool {
	if !event.CreatedAt.Equal(cursor.CreatedAt) {
		return event.CreatedAt.Before(cursor.CreatedAt)
	}
	return event.ID.String() < cursor.ID.String()
}

// loginEventAfter reports whether a sorts before b in (created_at desc, id desc)
// order, i.e. a is newer.
func loginEventAfter(a, b *domain.LoginEvent) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	return a.ID.String() > b.ID.String()
}

func (m *MockLoginEventRepository) PruneByAccountID(ctx context.Context, accountID uuid.UUID, keep int) (int64, error) {
	if m.PruneByAccountIDErr != nil {
		return 0, m.PruneByAccountIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	kept := make([]*domain.LoginEvent, 0, len(m.events))
	account := make([]*domain.LoginEvent, 0)
	for _, event := range m.events {
		if event.AccountID == accountID {
			account = append(account, event)
		} else {
			kept = append(kept, event)
		}
	}
	sort.Slice(account, func(i, j int) bool {
		if account[i].CreatedAt.Equal(account[j].CreatedAt) {
			return account[i].ID.String() > account[j].ID.String()
		}
		return account[i].CreatedAt.After(account[j].CreatedAt)
	})

	var deleted int64
	if len(account) > keep {
		deleted = int64(len(account) - keep)
		account = account[:keep]
	}
	m.events = append(kept, account...)
	return deleted, nil
}

func (m *MockLoginEventRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = nil
	m.CreateErr = nil
	m.ListByAccountIDErr = nil
	m.PruneByAccountIDErr = nil
}

// Ensure interface compliance
var _ port.LoginEventRepository = (*MockLoginEventRepository)(nil)
