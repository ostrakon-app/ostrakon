package mock

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// mockSessionRevokedGrace mirrors the repository grace period.
const mockSessionRevokedGrace = 7 * 24 * time.Hour

// MockSessionRepository implements port.SessionRepository for testing.
//
// Reads and writes return deep copies so mutating a returned session does not
// mutate the stored one, and removing a write from the implementation makes
// persistence assertions fail. RefreshTokens is optional: when set, Revoke
// deletes the session's refresh token like the Postgres implementation does in
// its transaction.
type MockSessionRepository struct {
	mu            sync.RWMutex
	sessions      map[uuid.UUID]*domain.Session
	RefreshTokens *MockRefreshTokenRepository

	// Error injection
	CreateErr                   error
	GetByFamilyIDErr            error
	ListActiveByAccountIDErr    error
	RotateRefreshTokenErr       error
	RevokeErr                   error
	RevokeByRefreshTokenHashErr error
	RevokeByFamilyIDErr         error
	RevokeByAccountIDErr        error
	DeleteExpiredErr            error
}

func NewMockSessionRepository() *MockSessionRepository {
	return &MockSessionRepository{
		sessions: make(map[uuid.UUID]*domain.Session),
	}
}

// WithRefreshTokens wires the refresh token repository used by Revoke.
func (m *MockSessionRepository) WithRefreshTokens(repo *MockRefreshTokenRepository) *MockSessionRepository {
	m.RefreshTokens = repo
	return m
}

func (m *MockSessionRepository) Create(ctx context.Context, session *domain.Session) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = cloneSession(session)
	return nil
}

func (m *MockSessionRepository) GetByFamilyID(ctx context.Context, familyID uuid.UUID) (*domain.Session, error) {
	if m.GetByFamilyIDErr != nil {
		return nil, m.GetByFamilyIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, session := range m.sessions {
		if session.FamilyID == familyID {
			return cloneSession(session), nil
		}
	}
	return nil, nil
}

func (m *MockSessionRepository) ListActiveByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Session, error) {
	if m.ListActiveByAccountIDErr != nil {
		return nil, m.ListActiveByAccountIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Session, 0)
	for _, session := range m.sessions {
		if session.AccountID == accountID && session.RevokedAt == nil && time.Now().Before(session.ExpiresAt) {
			result = append(result, cloneSession(session))
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LastSeenAt.After(result[j].LastSeenAt)
	})
	return result, nil
}

func (m *MockSessionRepository) RotateRefreshToken(ctx context.Context, oldHash, newHash string, expiresAt, lastSeenAt time.Time) (bool, error) {
	if m.RotateRefreshTokenErr != nil {
		return false, m.RotateRefreshTokenErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, session := range m.sessions {
		if session.RefreshTokenHash == oldHash && session.RevokedAt == nil {
			session.RefreshTokenHash = newHash
			session.ExpiresAt = expiresAt
			session.LastSeenAt = lastSeenAt
			return true, nil
		}
	}
	return false, nil
}

func (m *MockSessionRepository) Revoke(ctx context.Context, id, accountID uuid.UUID) (*domain.Session, error) {
	if m.RevokeErr != nil {
		return nil, m.RevokeErr
	}
	m.mu.Lock()
	session, ok := m.sessions[id]
	if !ok || session.AccountID != accountID {
		m.mu.Unlock()
		return nil, nil
	}
	if session.RevokedAt == nil {
		now := time.Now()
		session.RevokedAt = &now
	}
	revoked := cloneSession(session)
	m.mu.Unlock()

	if m.RefreshTokens != nil {
		token, err := m.RefreshTokens.GetByHash(ctx, revoked.RefreshTokenHash)
		if err != nil {
			return nil, err
		}
		if token != nil {
			if err := m.RefreshTokens.DeleteByID(ctx, token.ID); err != nil {
				return nil, err
			}
		}
	}
	return revoked, nil
}

func (m *MockSessionRepository) RevokeByRefreshTokenHash(ctx context.Context, hash string) ([]uuid.UUID, error) {
	if m.RevokeByRefreshTokenHashErr != nil {
		return nil, m.RevokeByRefreshTokenHashErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var families []uuid.UUID
	for _, session := range m.sessions {
		if session.RefreshTokenHash == hash && session.RevokedAt == nil {
			session.RevokedAt = &now
			families = append(families, session.FamilyID)
		}
	}
	return families, nil
}

func (m *MockSessionRepository) RevokeByFamilyID(ctx context.Context, familyID uuid.UUID) error {
	if m.RevokeByFamilyIDErr != nil {
		return m.RevokeByFamilyIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for _, session := range m.sessions {
		if session.FamilyID == familyID && session.RevokedAt == nil {
			session.RevokedAt = &now
		}
	}
	return nil
}

func (m *MockSessionRepository) RevokeByAccountID(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	if m.RevokeByAccountIDErr != nil {
		return nil, m.RevokeByAccountIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var families []uuid.UUID
	for _, session := range m.sessions {
		if session.AccountID == accountID && session.RevokedAt == nil {
			session.RevokedAt = &now
			families = append(families, session.FamilyID)
		}
	}
	return families, nil
}

func (m *MockSessionRepository) DeleteExpired(ctx context.Context) (int64, error) {
	if m.DeleteExpiredErr != nil {
		return 0, m.DeleteExpiredErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var deleted int64
	for id, session := range m.sessions {
		expired := now.After(session.ExpiresAt)
		revokedLongAgo := session.RevokedAt != nil && now.Sub(*session.RevokedAt) > mockSessionRevokedGrace
		if expired || revokedLongAgo {
			delete(m.sessions, id)
			deleted++
		}
	}
	return deleted, nil
}

func (m *MockSessionRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = make(map[uuid.UUID]*domain.Session)
	m.CreateErr = nil
	m.GetByFamilyIDErr = nil
	m.ListActiveByAccountIDErr = nil
	m.RotateRefreshTokenErr = nil
	m.RevokeErr = nil
	m.RevokeByRefreshTokenHashErr = nil
	m.RevokeByFamilyIDErr = nil
	m.RevokeByAccountIDErr = nil
	m.DeleteExpiredErr = nil
}

func cloneSession(session *domain.Session) *domain.Session {
	if session == nil {
		return nil
	}
	clone := *session
	if session.RevokedAt != nil {
		revokedAt := *session.RevokedAt
		clone.RevokedAt = &revokedAt
	}
	return &clone
}

// Ensure interface compliance
var _ port.SessionRepository = (*MockSessionRepository)(nil)
