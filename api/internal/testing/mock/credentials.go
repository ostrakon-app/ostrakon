package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// DeniedAccount records a DenyAccount call and the TTL it was given.
type DeniedAccount struct {
	AccountID uuid.UUID
	TTL       time.Duration
}

// DeniedSession records a DenySession call and the TTL it was given.
type DeniedSession struct {
	SessionID uuid.UUID
	TTL       time.Duration
}

// MockCredentialCache implements port.APIKeyCache and port.AccountDenylist for
// testing. It records every revocation so a test can assert that deleting an
// account purges its cached API keys and denies its JWTs.
type MockCredentialCache struct {
	mu                    sync.Mutex
	invalidatedAccountIDs []uuid.UUID
	deniedAccounts        []DeniedAccount
	denied                map[uuid.UUID]bool
	deniedSessions        []DeniedSession
	sessionDenied         map[uuid.UUID]bool

	// Error injection
	InvalidateAPIKeyErr    error
	InvalidateByAccountErr error
	DenyAccountErr         error
	IsAccountDeniedErr     error
	DenySessionErr         error
	IsSessionDeniedErr     error
}

func NewMockCredentialCache() *MockCredentialCache {
	return &MockCredentialCache{
		denied:        make(map[uuid.UUID]bool),
		sessionDenied: make(map[uuid.UUID]bool),
	}
}

// InvalidateAPIKey implements the single-key invalidation of port.APIKeyCache.
func (m *MockCredentialCache) InvalidateAPIKey(ctx context.Context, keyHash string) error {
	return m.InvalidateAPIKeyErr
}

// InvalidateAPIKeysByAccount records an account-wide API key purge.
func (m *MockCredentialCache) InvalidateAPIKeysByAccount(ctx context.Context, accountID uuid.UUID) error {
	if m.InvalidateByAccountErr != nil {
		return m.InvalidateByAccountErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invalidatedAccountIDs = append(m.invalidatedAccountIDs, accountID)
	return nil
}

// DenyAccount records a JWT denylist write.
func (m *MockCredentialCache) DenyAccount(ctx context.Context, accountID uuid.UUID, ttl time.Duration) error {
	if m.DenyAccountErr != nil {
		return m.DenyAccountErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deniedAccounts = append(m.deniedAccounts, DeniedAccount{AccountID: accountID, TTL: ttl})
	m.denied[accountID] = true
	return nil
}

// IsAccountDenied reports whether the account was denied.
func (m *MockCredentialCache) IsAccountDenied(ctx context.Context, accountID uuid.UUID) (bool, error) {
	if m.IsAccountDeniedErr != nil {
		return false, m.IsAccountDeniedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.denied[accountID], nil
}

// InvalidatedAccountIDs returns the accounts whose cached keys were purged.
func (m *MockCredentialCache) InvalidatedAccountIDs() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]uuid.UUID(nil), m.invalidatedAccountIDs...)
}

// DeniedAccounts returns the denylist writes, in order.
func (m *MockCredentialCache) DeniedAccounts() []DeniedAccount {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DeniedAccount(nil), m.deniedAccounts...)
}

// TriggerSubscription records a subscription update pushed to an account's
// live streams.
type TriggerSubscription struct {
	AccountID uuid.UUID
	TriggerID uuid.UUID
	OwnerType domain.OwnerType
	OwnerID   uuid.UUID
}

// TenantStreamClose records a close of an account's tenant-scoped streams.
type TenantStreamClose struct {
	AccountID uuid.UUID
	TenantID  uuid.UUID
}

// TriggerRevocation records a trigger access revocation after an owner change.
type TriggerRevocation struct {
	TriggerID uuid.UUID
	OwnerType domain.OwnerType
	OwnerID   uuid.UUID
}

// MockStreamRegistry implements port.StreamRegistry and
// port.StreamSubscriptions for testing. It records which accounts had their
// streams closed and which trigger subscriptions were pushed.
type MockStreamRegistry struct {
	mu               sync.Mutex
	closedAccountIDs []uuid.UUID
	closedTenants    []TenantStreamClose
	subscribed       []TriggerSubscription
	unsubscribed     []TriggerSubscription
	revoked          []TriggerRevocation
}

func NewMockStreamRegistry() *MockStreamRegistry {
	return &MockStreamRegistry{}
}

// CloseAccountStreams records the account and reports one closed stream.
func (m *MockStreamRegistry) CloseAccountStreams(accountID uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closedAccountIDs = append(m.closedAccountIDs, accountID)
	return 1
}

// CloseTenantStreams records the account and tenant and reports one closed
// stream.
func (m *MockStreamRegistry) CloseTenantStreams(accountID, tenantID uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closedTenants = append(m.closedTenants, TenantStreamClose{AccountID: accountID, TenantID: tenantID})
	return 1
}

// RevokeTriggerAccess records the revocation and reports one updated stream.
func (m *MockStreamRegistry) RevokeTriggerAccess(triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revoked = append(m.revoked, TriggerRevocation{TriggerID: triggerID, OwnerType: ownerType, OwnerID: ownerID})
	return 1
}

// SubscribeAccountToTrigger records the subscription push and reports one
// updated stream.
func (m *MockStreamRegistry) SubscribeAccountToTrigger(accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subscribed = append(m.subscribed, TriggerSubscription{AccountID: accountID, TriggerID: triggerID, OwnerType: ownerType, OwnerID: ownerID})
	return 1
}

// UnsubscribeAccountFromTrigger records the subscription removal and reports
// one updated stream.
func (m *MockStreamRegistry) UnsubscribeAccountFromTrigger(accountID, triggerID uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unsubscribed = append(m.unsubscribed, TriggerSubscription{AccountID: accountID, TriggerID: triggerID})
	return 1
}

// Revocations returns the trigger access revocations, in order.
func (m *MockStreamRegistry) Revocations() []TriggerRevocation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]TriggerRevocation(nil), m.revoked...)
}

// ClosedAccountIDs returns the accounts whose streams were closed, in order.
func (m *MockStreamRegistry) ClosedAccountIDs() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]uuid.UUID(nil), m.closedAccountIDs...)
}

// ClosedTenants returns the account/tenant pairs whose scoped streams were
// closed, in order.
func (m *MockStreamRegistry) ClosedTenants() []TenantStreamClose {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]TenantStreamClose(nil), m.closedTenants...)
}

// Subscribed returns the subscription pushes, in order.
func (m *MockStreamRegistry) Subscribed() []TriggerSubscription {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]TriggerSubscription(nil), m.subscribed...)
}

// Unsubscribed returns the subscription removals, in order.
func (m *MockStreamRegistry) Unsubscribed() []TriggerSubscription {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]TriggerSubscription(nil), m.unsubscribed...)
}

// DenySession records an access token denylist write for a session.
func (m *MockCredentialCache) DenySession(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	if m.DenySessionErr != nil {
		return m.DenySessionErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deniedSessions = append(m.deniedSessions, DeniedSession{SessionID: sessionID, TTL: ttl})
	m.sessionDenied[sessionID] = true
	return nil
}

// IsSessionDenied reports whether the session was denied.
func (m *MockCredentialCache) IsSessionDenied(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	if m.IsSessionDeniedErr != nil {
		return false, m.IsSessionDeniedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessionDenied[sessionID], nil
}

// DeniedSessions returns the session denylist writes, in order.
func (m *MockCredentialCache) DeniedSessions() []DeniedSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DeniedSession(nil), m.deniedSessions...)
}
