package mock

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockScopedStatsRepository is an in-memory port.ScopedStatsRepository.
type MockScopedStatsRepository struct {
	mu sync.Mutex
	// Buckets is returned for the triggers of a query that have an entry.
	Buckets map[uuid.UUID][]port.StatsBucket
	// Err, when set, is returned by GetStatsByTrigger.
	Err error
	// Calls counts the queries; LastQuery is the latest.
	Calls     int
	LastQuery port.ScopedStatsQuery
}

func NewMockScopedStatsRepository() *MockScopedStatsRepository {
	return &MockScopedStatsRepository{Buckets: map[uuid.UUID][]port.StatsBucket{}}
}

func (m *MockScopedStatsRepository) GetStatsByTrigger(ctx context.Context, query port.ScopedStatsQuery) (map[uuid.UUID][]port.StatsBucket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Calls++
	m.LastQuery = query
	if m.Err != nil {
		return nil, m.Err
	}
	out := make(map[uuid.UUID][]port.StatsBucket)
	for _, id := range query.TriggerIDs {
		if b, ok := m.Buckets[id]; ok {
			out[id] = b
		}
	}
	return out, nil
}
