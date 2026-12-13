package mock

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockAuthIdentityRepository implements port.AuthIdentityRepository for testing.
// It shares the account repository so account creation and the password check of
// DeleteGuarded see the same accounts as the rest of a test.
type MockAuthIdentityRepository struct {
	mu         sync.Mutex
	accounts   *MockAccountRepository
	identities []*domain.AuthIdentity

	// Error injection
	GetByProviderSubjectErr error
	ListByAccountErr        error
	CreateErr               error
	CreateWithAccountErr    error
	DeleteGuardedErr        error
}

func NewMockAuthIdentityRepository(accounts *MockAccountRepository) *MockAuthIdentityRepository {
	return &MockAuthIdentityRepository{accounts: accounts}
}

func (m *MockAuthIdentityRepository) GetByProviderSubject(ctx context.Context, provider, subject string) (*domain.AuthIdentity, error) {
	if m.GetByProviderSubjectErr != nil {
		return nil, m.GetByProviderSubjectErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.identities {
		if id.Provider == provider && id.Subject == subject {
			clone := *id
			return &clone, nil
		}
	}
	return nil, nil
}

func (m *MockAuthIdentityRepository) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]domain.AuthIdentity, error) {
	if m.ListByAccountErr != nil {
		return nil, m.ListByAccountErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []domain.AuthIdentity
	for _, id := range m.identities {
		if id.AccountID == accountID {
			result = append(result, *id)
		}
	}
	return result, nil
}

func (m *MockAuthIdentityRepository) checkUniqueLocked(identity *domain.AuthIdentity) error {
	for _, id := range m.identities {
		if id.Provider == identity.Provider && id.Subject == identity.Subject {
			return port.ErrIdentityTaken
		}
		if id.Provider == identity.Provider && id.AccountID == identity.AccountID {
			return port.ErrProviderAlreadyLinked
		}
	}
	return nil
}

func (m *MockAuthIdentityRepository) Create(ctx context.Context, identity *domain.AuthIdentity) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkUniqueLocked(identity); err != nil {
		return err
	}
	clone := *identity
	m.identities = append(m.identities, &clone)
	return nil
}

func (m *MockAuthIdentityRepository) CreateAccountWithIdentity(ctx context.Context, account *domain.Account, identity *domain.AuthIdentity) error {
	if m.CreateWithAccountErr != nil {
		return m.CreateWithAccountErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkUniqueLocked(identity); err != nil {
		return err
	}
	if err := m.accounts.CreateBootstrap(ctx, account); err != nil {
		return err
	}
	clone := *identity
	m.identities = append(m.identities, &clone)
	return nil
}

func (m *MockAuthIdentityRepository) DeleteGuarded(ctx context.Context, accountID uuid.UUID, provider string, usableProviders []string) error {
	if m.DeleteGuardedErr != nil {
		return m.DeleteGuardedErr
	}
	account, err := m.accounts.GetByID(ctx, accountID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if account == nil {
		return port.ErrIdentityNotFound
	}
	idx := slices.IndexFunc(m.identities, func(id *domain.AuthIdentity) bool {
		return id.AccountID == accountID && id.Provider == provider
	})
	if idx < 0 {
		return port.ErrIdentityNotFound
	}
	if account.PasswordHash == nil {
		others := 0
		for _, id := range m.identities {
			if id.AccountID == accountID && id.Provider != provider && slices.Contains(usableProviders, id.Provider) {
				others++
			}
		}
		if others < 1 {
			return port.ErrLastLoginMethod
		}
	}
	m.identities = slices.Delete(m.identities, idx, idx+1)
	return nil
}
