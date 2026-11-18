package mock

import (
	"context"
	"sync"
)

// MockSystemInfoRepository implements port.SystemInfoRepository for testing.
type MockSystemInfoRepository struct {
	mu sync.Mutex

	Applied   uint
	Dirty     bool
	Expected  uint
	Timescale string

	// Error injection
	MigrationStatusErr    error
	ExpectedMigrationErr  error
	TimescaleDBVersionErr error

	// TimescaleCalls counts TimescaleDBVersion invocations.
	TimescaleCalls int
}

func NewMockSystemInfoRepository() *MockSystemInfoRepository {
	return &MockSystemInfoRepository{}
}

func (m *MockSystemInfoRepository) MigrationStatus(ctx context.Context) (uint, bool, error) {
	if m.MigrationStatusErr != nil {
		return 0, false, m.MigrationStatusErr
	}
	return m.Applied, m.Dirty, nil
}

func (m *MockSystemInfoRepository) ExpectedMigration() (uint, error) {
	if m.ExpectedMigrationErr != nil {
		return 0, m.ExpectedMigrationErr
	}
	return m.Expected, nil
}

func (m *MockSystemInfoRepository) TimescaleDBVersion(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.TimescaleCalls++
	if m.TimescaleDBVersionErr != nil {
		return "", m.TimescaleDBVersionErr
	}
	return m.Timescale, nil
}
