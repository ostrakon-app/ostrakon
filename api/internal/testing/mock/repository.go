package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockAccountRepository implements port.AccountRepository for testing
type MockAccountRepository struct {
	mu           sync.RWMutex
	accounts     map[uuid.UUID]*domain.Account
	byBlindIndex map[string]*domain.Account

	// Error injection
	CreateErr            error
	GetByIDErr           error
	GetByBlindIndexErr   error
	GetAllErr            error
	HasAccountOnPlansErr error
	UpdatePlanErr        error
	UpdatePassphraseErr  error
	UpdateDisplayNameErr error
	GetDisplayNamesErr   error
	RotatePassphraseErr  error
	DeleteErr            error
	RequestDeletionErr   error
	PurgeErr             error

	// LinkedRefreshTokens, when set, lets RotatePassphrase delete the account's
	// refresh tokens atomically, like the postgres transaction.
	LinkedRefreshTokens *MockRefreshTokenRepository

	// BlindIndexLookups records every blind index value queried via GetByBlindIndex,
	// in order. Useful for asserting which lookup path a service took.
	BlindIndexLookups []string

	// DeletionRequestedIDs records every RequestDeletion call, in order.
	DeletionRequestedIDs []uuid.UUID
	// PurgedAccountIDs records every account PurgeAccount erased, in order.
	PurgedAccountIDs []uuid.UUID
}

func NewMockAccountRepository() *MockAccountRepository {
	return &MockAccountRepository{
		accounts:     make(map[uuid.UUID]*domain.Account),
		byBlindIndex: make(map[string]*domain.Account),
	}
}

func (m *MockAccountRepository) Create(ctx context.Context, account *domain.Account) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts[account.ID] = account
	if account.PassphraseBlindIndex != nil {
		m.byBlindIndex[*account.PassphraseBlindIndex] = account
	}
	return nil
}

// HasAccountOnPlans reports whether a stored account (not the system one) is on one of the plans.
func (m *MockAccountRepository) HasAccountOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error) {
	if m.HasAccountOnPlansErr != nil {
		return false, m.HasAccountOnPlansErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for id, a := range m.accounts {
		if id == uuid.Nil {
			continue
		}
		for _, p := range plans {
			if a.Plan == p {
				return true, nil
			}
		}
	}
	return false, nil
}

// CreateBootstrap stores the account with the admin plan when the repository is
// empty, like the postgres implementation.
func (m *MockAccountRepository) CreateBootstrap(ctx context.Context, account *domain.Account) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	empty := true
	for id := range m.accounts {
		if id != uuid.Nil { // the reserved system account does not count
			empty = false
		}
	}
	if empty {
		account.Plan = domain.PlanAdmin
	}
	m.accounts[account.ID] = account
	if account.PassphraseBlindIndex != nil {
		m.byBlindIndex[*account.PassphraseBlindIndex] = account
	}
	return nil
}

func (m *MockAccountRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if account, ok := m.accounts[id]; ok {
		return account, nil
	}
	return nil, nil
}

func (m *MockAccountRepository) GetByBlindIndex(ctx context.Context, blindIndex string) (*domain.Account, error) {
	if m.GetByBlindIndexErr != nil {
		return nil, m.GetByBlindIndexErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.BlindIndexLookups = append(m.BlindIndexLookups, blindIndex)
	if account, ok := m.byBlindIndex[blindIndex]; ok {
		return account, nil
	}
	return nil, nil
}

func (m *MockAccountRepository) GetAll(ctx context.Context) ([]*domain.Account, error) {
	if m.GetAllErr != nil {
		return nil, m.GetAllErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Account, 0, len(m.accounts))
	for _, account := range m.accounts {
		result = append(result, account)
	}
	return result, nil
}

func (m *MockAccountRepository) UpdatePlan(ctx context.Context, id uuid.UUID, plan domain.PlanTier) error {
	if m.UpdatePlanErr != nil {
		return m.UpdatePlanErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if account, ok := m.accounts[id]; ok {
		account.Plan = plan
	}
	return nil
}

func (m *MockAccountRepository) UpdatePassphraseHash(ctx context.Context, id uuid.UUID, hash string, blindIndex *string) error {
	if m.UpdatePassphraseErr != nil {
		return m.UpdatePassphraseErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if account, ok := m.accounts[id]; ok {
		// Remove old blind index
		if account.PassphraseBlindIndex != nil {
			delete(m.byBlindIndex, *account.PassphraseBlindIndex)
		}
		account.PassphraseHash = hash
		account.PassphraseBlindIndex = blindIndex
		if blindIndex != nil {
			m.byBlindIndex[*blindIndex] = account
		}
	}
	return nil
}

// RotatePassphrase mimics the postgres transaction: when the token deletion
// fails, the passphrase is left untouched.
func (m *MockAccountRepository) UpdateDisplayName(ctx context.Context, id uuid.UUID, name *string) error {
	if m.UpdateDisplayNameErr != nil {
		return m.UpdateDisplayNameErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if account, ok := m.accounts[id]; ok {
		account.DisplayName = name
	}
	return nil
}

func (m *MockAccountRepository) GetDisplayNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if m.GetDisplayNamesErr != nil {
		return nil, m.GetDisplayNamesErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make(map[uuid.UUID]string)
	for _, id := range ids {
		if account, ok := m.accounts[id]; ok && account.DisplayName != nil {
			names[id] = *account.DisplayName
		}
	}
	return names, nil
}

func (m *MockAccountRepository) RotatePassphrase(ctx context.Context, id uuid.UUID, hash, blindIndex string) error {
	if m.RotatePassphraseErr != nil {
		return m.RotatePassphraseErr
	}
	if m.LinkedRefreshTokens != nil {
		if err := m.LinkedRefreshTokens.DeleteByAccountID(ctx, id); err != nil {
			return err
		}
	}
	return m.UpdatePassphraseHash(ctx, id, hash, &blindIndex)
}

func (m *MockAccountRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if account, ok := m.accounts[id]; ok {
		if account.PassphraseBlindIndex != nil {
			delete(m.byBlindIndex, *account.PassphraseBlindIndex)
		}
		delete(m.accounts, id)
	}
	return nil
}

// RequestDeletion stamps the account as pending deletion. Owned rows live in
// other repositories, which this mock cannot reach.
func (m *MockAccountRepository) RequestDeletion(ctx context.Context, id uuid.UUID) error {
	if m.RequestDeletionErr != nil {
		return m.RequestDeletionErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DeletionRequestedIDs = append(m.DeletionRequestedIDs, id)
	if account, ok := m.accounts[id]; ok && account.DeletionRequestedAt == nil {
		now := time.Now()
		account.DeletionRequestedAt = &now
	}
	return nil
}

func (m *MockAccountRepository) ListPendingDeletion(ctx context.Context, limit int) ([]uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []uuid.UUID
	for id, account := range m.accounts {
		if account.IsPendingDeletion() {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// PurgeAccount removes the account row when it is pending deletion.
func (m *MockAccountRepository) PurgeAccount(ctx context.Context, id uuid.UUID) (bool, error) {
	if m.PurgeErr != nil {
		return false, m.PurgeErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[id]
	if !ok {
		return true, nil
	}
	if !account.IsPendingDeletion() {
		return false, nil
	}
	if account.PassphraseBlindIndex != nil {
		delete(m.byBlindIndex, *account.PassphraseBlindIndex)
	}
	delete(m.accounts, id)
	m.PurgedAccountIDs = append(m.PurgedAccountIDs, id)
	return true, nil
}

func (m *MockAccountRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts = make(map[uuid.UUID]*domain.Account)
	m.byBlindIndex = make(map[string]*domain.Account)
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByBlindIndexErr = nil
	m.GetAllErr = nil
	m.UpdatePlanErr = nil
	m.UpdatePassphraseErr = nil
	m.DeleteErr = nil
	m.RequestDeletionErr = nil
	m.PurgeErr = nil
	m.BlindIndexLookups = nil
	m.DeletionRequestedIDs = nil
	m.PurgedAccountIDs = nil
}

// MockRefreshTokenRepository implements port.RefreshTokenRepository for testing
type MockRefreshTokenRepository struct {
	mu     sync.RWMutex
	tokens map[uuid.UUID]*domain.RefreshToken
	byHash map[string]*domain.RefreshToken

	// Error injection
	CreateErr                error
	GetByHashErr             error
	DeleteByIDErr            error
	DeleteByAccountIDErr     error
	DeleteExpiredErr         error
	RotateErr                error
	GetByFamilyGenerationErr error
	RevokeFamilyErr          error
	DeleteOldRotatedErr      error
}

// cloneRefreshToken deep-copies the pointer fields so callers never share memory
// with the mock's stored values.
func cloneRefreshToken(t *domain.RefreshToken) *domain.RefreshToken {
	if t == nil {
		return nil
	}
	c := *t
	if t.RotatedAt != nil {
		v := *t.RotatedAt
		c.RotatedAt = &v
	}
	if t.RevokedAt != nil {
		v := *t.RevokedAt
		c.RevokedAt = &v
	}
	return &c
}

func NewMockRefreshTokenRepository() *MockRefreshTokenRepository {
	return &MockRefreshTokenRepository{
		tokens: make(map[uuid.UUID]*domain.RefreshToken),
		byHash: make(map[string]*domain.RefreshToken),
	}
}

func (m *MockRefreshTokenRepository) Create(ctx context.Context, token *domain.RefreshToken) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored := cloneRefreshToken(token)
	m.tokens[stored.ID] = stored
	m.byHash[stored.TokenHash] = stored
	return nil
}

func (m *MockRefreshTokenRepository) GetByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	if m.GetByHashErr != nil {
		return nil, m.GetByHashErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if token, ok := m.byHash[hash]; ok {
		return cloneRefreshToken(token), nil
	}
	return nil, nil
}

func (m *MockRefreshTokenRepository) GetByFamilyGeneration(ctx context.Context, familyID uuid.UUID, generation int) (*domain.RefreshToken, error) {
	if m.GetByFamilyGenerationErr != nil {
		return nil, m.GetByFamilyGenerationErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	// Newest first, like the postgres implementation, so a forked generation
	// resolves deterministically.
	var newest *domain.RefreshToken
	for _, token := range m.tokens {
		if token.FamilyID == familyID && token.Generation == generation &&
			(newest == nil || token.CreatedAt.After(newest.CreatedAt)) {
			newest = token
		}
	}
	return cloneRefreshToken(newest), nil
}

func (m *MockRefreshTokenRepository) DeleteByID(ctx context.Context, id uuid.UUID) error {
	if m.DeleteByIDErr != nil {
		return m.DeleteByIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if token, ok := m.tokens[id]; ok {
		delete(m.byHash, token.TokenHash)
		delete(m.tokens, id)
	}
	return nil
}

func (m *MockRefreshTokenRepository) DeleteByAccountID(ctx context.Context, accountID uuid.UUID) error {
	if m.DeleteByAccountIDErr != nil {
		return m.DeleteByAccountIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, token := range m.tokens {
		if token.AccountID == accountID {
			delete(m.byHash, token.TokenHash)
			delete(m.tokens, id)
		}
	}
	return nil
}

func (m *MockRefreshTokenRepository) DeleteExpired(ctx context.Context) (int64, error) {
	if m.DeleteExpiredErr != nil {
		return 0, m.DeleteExpiredErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	now := time.Now()
	for id, token := range m.tokens {
		if token.ExpiresAt.Before(now) {
			delete(m.byHash, token.TokenHash)
			delete(m.tokens, id)
			count++
		}
	}
	return count, nil
}

func (m *MockRefreshTokenRepository) Rotate(ctx context.Context, id uuid.UUID, child *domain.RefreshToken) (bool, error) {
	if m.RotateErr != nil {
		return false, m.RotateErr
	}
	if m.CreateErr != nil {
		return false, m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	token, ok := m.tokens[id]
	if !ok || token.RotatedAt != nil || token.RevokedAt != nil {
		return false, nil
	}
	// Replace rather than mutate: readers hold copies, never the stored pointer.
	now := time.Now()
	rotated := cloneRefreshToken(token)
	rotated.RotatedAt = &now
	m.tokens[id] = rotated
	m.byHash[rotated.TokenHash] = rotated
	storedChild := cloneRefreshToken(child)
	m.tokens[storedChild.ID] = storedChild
	m.byHash[storedChild.TokenHash] = storedChild
	return true, nil
}

func (m *MockRefreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	if m.RevokeFamilyErr != nil {
		return m.RevokeFamilyErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, token := range m.tokens {
		if token.FamilyID == familyID {
			revoked := cloneRefreshToken(token)
			revoked.RevokedAt = &now
			m.tokens[id] = revoked
			m.byHash[revoked.TokenHash] = revoked
		}
	}
	return nil
}

func (m *MockRefreshTokenRepository) DeleteOldRotated(ctx context.Context) (int64, error) {
	if m.DeleteOldRotatedErr != nil {
		return 0, m.DeleteOldRotatedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for id, token := range m.tokens {
		if token.RotatedAt != nil {
			delete(m.byHash, token.TokenHash)
			delete(m.tokens, id)
			count++
		}
	}
	return count, nil
}

// Mutate applies fn to a copy of the stored token under the lock and swaps it in,
// so tests can age or revoke a row without racing readers. It reports whether
// the token exists.
func (m *MockRefreshTokenRepository) Mutate(id uuid.UUID, fn func(*domain.RefreshToken)) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	token, ok := m.tokens[id]
	if !ok {
		return false
	}
	delete(m.byHash, token.TokenHash)
	updated := cloneRefreshToken(token)
	fn(updated)
	m.tokens[id] = updated
	m.byHash[updated.TokenHash] = updated
	return true
}

func (m *MockRefreshTokenRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens = make(map[uuid.UUID]*domain.RefreshToken)
	m.byHash = make(map[string]*domain.RefreshToken)
	m.CreateErr = nil
	m.GetByHashErr = nil
	m.DeleteByIDErr = nil
	m.DeleteByAccountIDErr = nil
	m.DeleteExpiredErr = nil
	m.RotateErr = nil
	m.GetByFamilyGenerationErr = nil
	m.RevokeFamilyErr = nil
	m.DeleteOldRotatedErr = nil
}

// MockTriggerRepository implements port.TriggerRepository for testing
type MockTriggerRepository struct {
	mu       sync.RWMutex
	triggers map[uuid.UUID]*domain.Trigger

	// Error injection
	CreateErr                      error
	GetByIDErr                     error
	GetByIDsErr                    error
	GetByAccountIDErr              error
	GetByAccountIDWithQuotasErr    error
	GetByAccountIDWithTagsErr      error
	GetByAccountIDAndNameErr       error
	GetByOwnerAndNameErr           error
	CountByAccountIDErr            error
	CountByOwnerErr                error
	UpdateErr                      error
	DeleteErr                      error
	GetByOwnerErr                  error
	GetByOwnerAndGroupErr          error
	GetByAccessSetErr              error
	GetPublicByIDErr               error
	ListPublicErr                  error
	ListPublicFilteredErr          error
	CountPublicErr                 error
	CountPublicFilteredErr         error
	ListPublicWithCountErr         error
	ListPublicFilteredWithCountErr error
	GetPublicBySlugErr             error
	SlugExistsErr                  error
}

func NewMockTriggerRepository() *MockTriggerRepository {
	return &MockTriggerRepository{
		triggers: make(map[uuid.UUID]*domain.Trigger),
	}
}

func (m *MockTriggerRepository) Create(ctx context.Context, trigger *domain.Trigger) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.triggers[trigger.ID] = trigger
	return nil
}

func (m *MockTriggerRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if trigger, ok := m.triggers[id]; ok {
		return trigger, nil
	}
	return nil, nil
}

func (m *MockTriggerRepository) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Trigger, error) {
	if m.GetByIDsErr != nil {
		return nil, m.GetByIDsErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, id := range ids {
		if trigger, ok := m.triggers[id]; ok {
			result = append(result, trigger)
		}
	}
	return result, nil
}

func (m *MockTriggerRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, error) {
	if m.GetByAccountIDErr != nil {
		return nil, m.GetByAccountIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, trigger := range m.triggers {
		if trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == accountID {
			result = append(result, trigger)
		}
	}
	return result, nil
}

func (m *MockTriggerRepository) GetByAccountIDWithQuotas(ctx context.Context, accountID uuid.UUID) ([]*domain.Trigger, map[uuid.UUID]*domain.PublicEventQuota, error) {
	if m.GetByAccountIDWithQuotasErr != nil {
		return nil, nil, m.GetByAccountIDWithQuotasErr
	}
	triggers, err := m.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, nil, err
	}
	// Return empty quotas map for mock
	return triggers, make(map[uuid.UUID]*domain.PublicEventQuota), nil
}

func (m *MockTriggerRepository) GetByAccountIDWithTags(ctx context.Context, accountID uuid.UUID, tags []string) ([]*domain.Trigger, error) {
	if m.GetByAccountIDWithTagsErr != nil {
		return nil, m.GetByAccountIDWithTagsErr
	}
	triggers, err := m.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	// Filter by tags
	result := make([]*domain.Trigger, 0)
	for _, trigger := range triggers {
		for _, tag := range tags {
			for _, triggerTag := range trigger.Tags {
				if tag == triggerTag {
					result = append(result, trigger)
					break
				}
			}
		}
	}
	return result, nil
}

func (m *MockTriggerRepository) GetByAccountIDAndName(ctx context.Context, accountID uuid.UUID, name string) (*domain.Trigger, error) {
	if m.GetByAccountIDAndNameErr != nil {
		return nil, m.GetByAccountIDAndNameErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, trigger := range m.triggers {
		if trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == accountID && trigger.Name == name {
			return trigger, nil
		}
	}
	return nil, nil
}

func (m *MockTriggerRepository) GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Trigger, error) {
	if m.GetByOwnerAndNameErr != nil {
		return nil, m.GetByOwnerAndNameErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, trigger := range m.triggers {
		if string(trigger.OwnerType) == ownerType && trigger.OwnerID == ownerID && trigger.Name == name {
			return trigger, nil
		}
	}
	return nil, nil
}

func (m *MockTriggerRepository) CountByAccountID(ctx context.Context, accountID uuid.UUID) (int, error) {
	if m.CountByAccountIDErr != nil {
		return 0, m.CountByAccountIDErr
	}
	triggers, err := m.GetByAccountID(ctx, accountID)
	if err != nil {
		return 0, err
	}
	return len(triggers), nil
}

func (m *MockTriggerRepository) CountByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) (int, error) {
	if m.CountByOwnerErr != nil {
		return 0, m.CountByOwnerErr
	}
	triggers, err := m.GetByOwner(ctx, ownerType, ownerID)
	if err != nil {
		return 0, err
	}
	return len(triggers), nil
}

func (m *MockTriggerRepository) Update(ctx context.Context, trigger *domain.Trigger) error {
	if m.UpdateErr != nil {
		return m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.triggers[trigger.ID] = trigger
	return nil
}

func (m *MockTriggerRepository) UpdateIfUnmodified(ctx context.Context, trigger *domain.Trigger, version time.Time) error {
	if m.UpdateErr != nil {
		return m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.triggers[trigger.ID]
	if !ok || !stored.UpdatedAt.Equal(version) {
		return port.ErrTriggerStale
	}
	trigger.UpdatedAt = version.Add(time.Microsecond)
	m.triggers[trigger.ID] = trigger
	return nil
}

func (m *MockTriggerRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.triggers, id)
	return nil
}

func (m *MockTriggerRepository) GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Trigger, error) {
	if m.GetByOwnerErr != nil {
		return nil, m.GetByOwnerErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, trigger := range m.triggers {
		if string(trigger.OwnerType) == ownerType && trigger.OwnerID == ownerID {
			result = append(result, trigger)
		}
	}
	return result, nil
}

func (m *MockTriggerRepository) GetByAccessSet(ctx context.Context, accountID uuid.UUID, tenantIDs []uuid.UUID, ids []uuid.UUID) ([]*domain.Trigger, error) {
	if m.GetByAccessSetErr != nil {
		return nil, m.GetByAccessSetErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, trigger := range m.triggers {
		match := trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == accountID
		for _, id := range tenantIDs {
			match = match || (trigger.OwnerType == domain.OwnerTypeTenant && trigger.OwnerID == id)
		}
		for _, id := range ids {
			match = match || trigger.ID == id
		}
		if match {
			result = append(result, trigger)
		}
	}
	return result, nil
}

func (m *MockTriggerRepository) GetByOwnerAndGroup(ctx context.Context, ownerType string, ownerID uuid.UUID, groupID uuid.UUID) ([]*domain.Trigger, error) {
	if m.GetByOwnerAndGroupErr != nil {
		return nil, m.GetByOwnerAndGroupErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, trigger := range m.triggers {
		if string(trigger.OwnerType) == ownerType && trigger.OwnerID == ownerID && trigger.GroupID != nil && *trigger.GroupID == groupID {
			result = append(result, trigger)
		}
	}
	return result, nil
}

// publicTrigger mirrors the postgres repository's owner resolution on public
// reads: account-owned triggers report a short form of the account id and
// system-owned triggers report the product name. The mock has no tenant table,
// so tenant-owned triggers without an explicit OwnerName get a deterministic
// synthetic label instead of the real tenant name.
func publicTrigger(t *domain.Trigger) *domain.Trigger {
	if t.OwnerName != "" {
		return t
	}
	clone := *t
	switch t.OwnerType {
	case domain.OwnerTypeTenant:
		clone.OwnerName = "tenant-" + t.OwnerID.String()[:8]
	case domain.OwnerTypeSystem:
		clone.OwnerName = "Ostrakon"
	default:
		clone.OwnerName = t.OwnerID.String()[:8]
	}
	return &clone
}

func (m *MockTriggerRepository) GetPublicByID(ctx context.Context, id uuid.UUID) (*domain.Trigger, error) {
	if m.GetPublicByIDErr != nil {
		return nil, m.GetPublicByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if trigger, ok := m.triggers[id]; ok && trigger.IsPublic() {
		return publicTrigger(trigger), nil
	}
	return nil, nil
}

func (m *MockTriggerRepository) ListPublic(ctx context.Context, limit, offset int) ([]*domain.Trigger, error) {
	if m.ListPublicErr != nil {
		return nil, m.ListPublicErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Trigger, 0)
	for _, trigger := range m.triggers {
		if trigger.IsPublic() {
			result = append(result, publicTrigger(trigger))
		}
	}
	// Apply pagination
	if offset >= len(result) {
		return []*domain.Trigger{}, nil
	}
	end := offset + limit
	if end > len(result) {
		end = len(result)
	}
	return result[offset:end], nil
}

func (m *MockTriggerRepository) ListPublicFiltered(ctx context.Context, filters port.PublicTriggerFilters) ([]*domain.Trigger, error) {
	if m.ListPublicFilteredErr != nil {
		return nil, m.ListPublicFilteredErr
	}
	triggers, err := m.ListPublic(ctx, filters.Limit, filters.Offset)
	if err != nil {
		return nil, err
	}
	// Apply additional filters (simplified)
	return triggers, nil
}

func (m *MockTriggerRepository) CountPublic(ctx context.Context) (int, error) {
	if m.CountPublicErr != nil {
		return 0, m.CountPublicErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, trigger := range m.triggers {
		if trigger.IsPublic() {
			count++
		}
	}
	return count, nil
}

func (m *MockTriggerRepository) CountPublicFiltered(ctx context.Context, filters port.PublicTriggerFilters) (int, error) {
	if m.CountPublicFilteredErr != nil {
		return 0, m.CountPublicFilteredErr
	}
	return m.CountPublic(ctx)
}

func (m *MockTriggerRepository) ListPublicWithCount(ctx context.Context, limit, offset int) ([]*domain.Trigger, int, error) {
	if m.ListPublicWithCountErr != nil {
		return nil, 0, m.ListPublicWithCountErr
	}
	triggers, err := m.ListPublic(ctx, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	count, err := m.CountPublic(ctx)
	if err != nil {
		return nil, 0, err
	}
	return triggers, count, nil
}

func (m *MockTriggerRepository) ListPublicFilteredWithCount(ctx context.Context, filters port.PublicTriggerFilters) ([]*domain.Trigger, int, error) {
	if m.ListPublicFilteredWithCountErr != nil {
		return nil, 0, m.ListPublicFilteredWithCountErr
	}
	triggers, err := m.ListPublicFiltered(ctx, filters)
	if err != nil {
		return nil, 0, err
	}
	count, err := m.CountPublicFiltered(ctx, filters)
	if err != nil {
		return nil, 0, err
	}
	return triggers, count, nil
}

func (m *MockTriggerRepository) GetPublicBySlug(ctx context.Context, slug string) (*domain.Trigger, error) {
	if m.GetPublicBySlugErr != nil {
		return nil, m.GetPublicBySlugErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	// First look for global triggers (system-owned), then per-owner
	for _, t := range m.triggers {
		if t.Slug != nil && *t.Slug == slug && t.Visibility == domain.VisibilityPublic {
			if t.OwnerType == domain.OwnerTypeSystem {
				return publicTrigger(t), nil // Global takes precedence
			}
		}
	}
	// If no global found, return any matching public trigger
	for _, t := range m.triggers {
		if t.Slug != nil && *t.Slug == slug && t.Visibility == domain.VisibilityPublic {
			return publicTrigger(t), nil
		}
	}
	return nil, nil
}

func (m *MockTriggerRepository) SlugExists(ctx context.Context, slug string, ownerType string, ownerID uuid.UUID) (bool, error) {
	if m.SlugExistsErr != nil {
		return false, m.SlugExistsErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, t := range m.triggers {
		if t.Slug != nil && *t.Slug == slug &&
			string(t.OwnerType) == ownerType && t.OwnerID == ownerID {
			return true, nil
		}
	}
	return false, nil
}

func (m *MockTriggerRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.triggers = make(map[uuid.UUID]*domain.Trigger)
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByIDsErr = nil
	m.GetByAccountIDErr = nil
	m.GetByAccountIDWithQuotasErr = nil
	m.GetByAccountIDWithTagsErr = nil
	m.GetByAccountIDAndNameErr = nil
	m.GetByOwnerAndNameErr = nil
	m.CountByAccountIDErr = nil
	m.CountByOwnerErr = nil
	m.UpdateErr = nil
	m.DeleteErr = nil
	m.GetByOwnerErr = nil
	m.GetByOwnerAndGroupErr = nil
	m.GetPublicByIDErr = nil
	m.ListPublicErr = nil
	m.ListPublicFilteredErr = nil
	m.CountPublicErr = nil
	m.CountPublicFilteredErr = nil
	m.ListPublicWithCountErr = nil
	m.ListPublicFilteredWithCountErr = nil
	m.GetPublicBySlugErr = nil
	m.SlugExistsErr = nil
}

// Ensure interface compliance
var _ port.AccountRepository = (*MockAccountRepository)(nil)
var _ port.RefreshTokenRepository = (*MockRefreshTokenRepository)(nil)
var _ port.TriggerRepository = (*MockTriggerRepository)(nil)
