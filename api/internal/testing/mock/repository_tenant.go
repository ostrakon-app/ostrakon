package mock

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockTenantRepository implements port.TenantRepository for testing
type MockTenantRepository struct {
	mu      sync.RWMutex
	tenants map[uuid.UUID]*domain.Tenant
	bySlug  map[string]*domain.Tenant
	// memberOf lists, per account, tenants it belongs to without owning them
	// (the real GetByAccountID joins tenant_members).
	memberOf map[uuid.UUID][]uuid.UUID

	// GetByIDCalls counts GetByID invocations, to assert the absence of a
	// per-tenant lookup.
	GetByIDCalls int

	// Error injection
	CreateErr             error
	GetByIDErr            error
	GetBySlugErr          error
	GetByOwnerIDErr       error
	GetByAccountIDErr     error
	CountByOwnerIDErr     error
	HasTenantOnPlansErr   error
	UpdateErr             error
	DeleteErr             error
	DeleteWithTriggersErr error

	// Deletion is what DeleteWithTriggers reports; DeleteWithTriggersCalls records
	// its invocations.
	Deletion                *port.TenantDeletion
	DeleteWithTriggersCalls []DeleteWithTriggersCall
}

func NewMockTenantRepository() *MockTenantRepository {
	return &MockTenantRepository{
		tenants: make(map[uuid.UUID]*domain.Tenant),
		bySlug:  make(map[string]*domain.Tenant),

		memberOf: make(map[uuid.UUID][]uuid.UUID),
	}
}

// AddMembership makes GetByAccountID return the tenant for a non-owner account.
func (m *MockTenantRepository) AddMembership(accountID, tenantID uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.memberOf[accountID] = append(m.memberOf[accountID], tenantID)
}

func (m *MockTenantRepository) Create(ctx context.Context, tenant *domain.Tenant) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tenants[tenant.ID] = tenant
	m.bySlug[tenant.Slug] = tenant
	return nil
}

func (m *MockTenantRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	m.mu.Lock()
	m.GetByIDCalls++
	m.mu.Unlock()
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if tenant, ok := m.tenants[id]; ok {
		return tenant, nil
	}
	return nil, nil
}

func (m *MockTenantRepository) GetBySlug(ctx context.Context, slug string) (*domain.Tenant, error) {
	if m.GetBySlugErr != nil {
		return nil, m.GetBySlugErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if tenant, ok := m.bySlug[slug]; ok {
		return tenant, nil
	}
	return nil, nil
}

func (m *MockTenantRepository) GetByOwnerID(ctx context.Context, ownerID uuid.UUID) ([]*domain.Tenant, error) {
	if m.GetByOwnerIDErr != nil {
		return nil, m.GetByOwnerIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.Tenant, 0)
	for _, tenant := range m.tenants {
		if tenant.OwnerID == ownerID {
			result = append(result, tenant)
		}
	}
	return result, nil
}

func (m *MockTenantRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Tenant, error) {
	if m.GetByAccountIDErr != nil {
		return nil, m.GetByAccountIDErr
	}
	// Owned tenants plus those registered with AddMembership; the real query
	// joins tenant_members.
	owned, err := m.GetByOwnerID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, id := range m.memberOf[accountID] {
		if tenant, ok := m.tenants[id]; ok {
			owned = append(owned, tenant)
		}
	}
	return owned, nil
}

func (m *MockTenantRepository) CountByOwnerID(ctx context.Context, ownerID uuid.UUID) (int, error) {
	if m.CountByOwnerIDErr != nil {
		return 0, m.CountByOwnerIDErr
	}
	tenants, err := m.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	return len(tenants), nil
}

// HasTenantOnPlans reports whether a stored tenant is on one of the plans.
func (m *MockTenantRepository) HasTenantOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error) {
	if m.HasTenantOnPlansErr != nil {
		return false, m.HasTenantOnPlansErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.tenants {
		for _, p := range plans {
			if t.Plan == p {
				return true, nil
			}
		}
	}
	return false, nil
}

func (m *MockTenantRepository) Update(ctx context.Context, tenant *domain.Tenant) error {
	if m.UpdateErr != nil {
		return m.UpdateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Update slug index if changed
	if existing, ok := m.tenants[tenant.ID]; ok {
		if existing.Slug != tenant.Slug {
			delete(m.bySlug, existing.Slug)
			m.bySlug[tenant.Slug] = tenant
		}
	}
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *MockTenantRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if tenant, ok := m.tenants[id]; ok {
		delete(m.bySlug, tenant.Slug)
		delete(m.tenants, id)
	}
	return nil
}

// DeleteWithTriggers records the call, fails with DeleteWithTriggersErr leaving
// the tenant in place (a rolled-back transaction), or removes the tenant and
// reports the configured Deletion. The mock holds no triggers: what is moved or
// deleted is checked by the postgres integration tests.
func (m *MockTenantRepository) DeleteWithTriggers(ctx context.Context, id uuid.UUID, transferTriggers bool) (*port.TenantDeletion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DeleteWithTriggersCalls = append(m.DeleteWithTriggersCalls, DeleteWithTriggersCall{TenantID: id, TransferTriggers: transferTriggers})
	if m.DeleteWithTriggersErr != nil {
		return nil, m.DeleteWithTriggersErr
	}
	if tenant, ok := m.tenants[id]; ok {
		delete(m.bySlug, tenant.Slug)
		delete(m.tenants, id)
	}
	if m.Deletion == nil {
		return &port.TenantDeletion{}, nil
	}
	return m.Deletion, nil
}

// DeleteWithTriggersCall is one recorded DeleteWithTriggers invocation.
type DeleteWithTriggersCall struct {
	TenantID         uuid.UUID
	TransferTriggers bool
}

func (m *MockTenantRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tenants = make(map[uuid.UUID]*domain.Tenant)
	m.bySlug = make(map[string]*domain.Tenant)
	m.memberOf = make(map[uuid.UUID][]uuid.UUID)
	m.GetByIDCalls = 0
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetBySlugErr = nil
	m.GetByOwnerIDErr = nil
	m.GetByAccountIDErr = nil
	m.CountByOwnerIDErr = nil
	m.HasTenantOnPlansErr = nil
	m.UpdateErr = nil
	m.DeleteErr = nil
	m.DeleteWithTriggersErr = nil
	m.Deletion = nil
	m.DeleteWithTriggersCalls = nil
}

// MockTenantMemberRepository implements port.TenantMemberRepository for testing
type MockTenantMemberRepository struct {
	mu      sync.RWMutex
	members map[uuid.UUID]*domain.TenantMember

	// GetByAccountIDCalls and GetMembershipCalls count invocations, to assert
	// a listing costs one batch query rather than one lookup per tenant.
	GetByAccountIDCalls int
	GetMembershipCalls  int

	// Error injection
	CreateErr                   error
	GetByIDErr                  error
	GetByTenantIDErr            error
	GetByAccountIDErr           error
	GetMembershipErr            error
	IsMemberErr                 error
	UpdateRoleErr               error
	DeleteErr                   error
	DeleteByTenantAndAccountErr error
}

func NewMockTenantMemberRepository() *MockTenantMemberRepository {
	return &MockTenantMemberRepository{
		members: make(map[uuid.UUID]*domain.TenantMember),
	}
}

func (m *MockTenantMemberRepository) Create(ctx context.Context, member *domain.TenantMember) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.members[member.ID] = member
	return nil
}

func (m *MockTenantMemberRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantMember, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if member, ok := m.members[id]; ok {
		return member, nil
	}
	return nil, nil
}

func (m *MockTenantMemberRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantMember, error) {
	if m.GetByTenantIDErr != nil {
		return nil, m.GetByTenantIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TenantMember, 0)
	for _, member := range m.members {
		if member.TenantID == tenantID {
			result = append(result, member)
		}
	}
	return result, nil
}

func (m *MockTenantMemberRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.TenantMember, error) {
	m.mu.Lock()
	m.GetByAccountIDCalls++
	m.mu.Unlock()
	if m.GetByAccountIDErr != nil {
		return nil, m.GetByAccountIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TenantMember, 0)
	for _, member := range m.members {
		if member.AccountID == accountID {
			result = append(result, member)
		}
	}
	return result, nil
}

func (m *MockTenantMemberRepository) GetMembership(ctx context.Context, tenantID, accountID uuid.UUID) (*domain.TenantMember, error) {
	m.mu.Lock()
	m.GetMembershipCalls++
	m.mu.Unlock()
	if m.GetMembershipErr != nil {
		return nil, m.GetMembershipErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, member := range m.members {
		if member.TenantID == tenantID && member.AccountID == accountID {
			return member, nil
		}
	}
	return nil, nil
}

func (m *MockTenantMemberRepository) IsMember(ctx context.Context, tenantID, accountID uuid.UUID) (bool, error) {
	if m.IsMemberErr != nil {
		return false, m.IsMemberErr
	}
	member, err := m.GetMembership(ctx, tenantID, accountID)
	if err != nil {
		return false, err
	}
	return member != nil, nil
}

func (m *MockTenantMemberRepository) UpdateRole(ctx context.Context, id uuid.UUID, role domain.TenantRole) error {
	if m.UpdateRoleErr != nil {
		return m.UpdateRoleErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if member, ok := m.members[id]; ok {
		member.Role = role
	}
	return nil
}

func (m *MockTenantMemberRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.members, id)
	return nil
}

func (m *MockTenantMemberRepository) DeleteByTenantAndAccount(ctx context.Context, tenantID, accountID uuid.UUID) error {
	if m.DeleteByTenantAndAccountErr != nil {
		return m.DeleteByTenantAndAccountErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, member := range m.members {
		if member.TenantID == tenantID && member.AccountID == accountID {
			delete(m.members, id)
			break
		}
	}
	return nil
}

func (m *MockTenantMemberRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.members = make(map[uuid.UUID]*domain.TenantMember)
	m.GetByAccountIDCalls = 0
	m.GetMembershipCalls = 0
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByTenantIDErr = nil
	m.GetByAccountIDErr = nil
	m.GetMembershipErr = nil
	m.IsMemberErr = nil
	m.UpdateRoleErr = nil
	m.DeleteErr = nil
	m.DeleteByTenantAndAccountErr = nil
}

// MockTenantInvitationRepository implements port.TenantInvitationRepository for testing
type MockTenantInvitationRepository struct {
	mu          sync.RWMutex
	invitations map[uuid.UUID]*domain.TenantInvitation
	byToken     map[string]*domain.TenantInvitation

	// Error injection
	CreateErr        error
	GetByIDErr       error
	GetByTokenErr    error
	GetByTenantIDErr error
	MarkUsedErr      error
	DeleteErr        error
	DeleteExpiredErr error
}

func NewMockTenantInvitationRepository() *MockTenantInvitationRepository {
	return &MockTenantInvitationRepository{
		invitations: make(map[uuid.UUID]*domain.TenantInvitation),
		byToken:     make(map[string]*domain.TenantInvitation),
	}
}

func (m *MockTenantInvitationRepository) Create(ctx context.Context, invitation *domain.TenantInvitation) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invitations[invitation.ID] = invitation
	m.byToken[invitation.Token] = invitation
	return nil
}

func (m *MockTenantInvitationRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantInvitation, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if invitation, ok := m.invitations[id]; ok {
		return invitation, nil
	}
	return nil, nil
}

func (m *MockTenantInvitationRepository) GetByToken(ctx context.Context, token string) (*domain.TenantInvitation, error) {
	if m.GetByTokenErr != nil {
		return nil, m.GetByTokenErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if invitation, ok := m.byToken[token]; ok {
		// Return a copy: MarkUsed mutates the stored value under the lock.
		cp := *invitation
		return &cp, nil
	}
	return nil, nil
}

func (m *MockTenantInvitationRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantInvitation, error) {
	if m.GetByTenantIDErr != nil {
		return nil, m.GetByTenantIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TenantInvitation, 0)
	for _, invitation := range m.invitations {
		if invitation.TenantID == tenantID {
			result = append(result, invitation)
		}
	}
	return result, nil
}

func (m *MockTenantInvitationRepository) MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error {
	if m.MarkUsedErr != nil {
		return m.MarkUsedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	invitation, ok := m.invitations[id]
	if !ok || invitation.IsUsed() || invitation.IsExpired() {
		return port.ErrInvitationUnavailable
	}
	invitation.MarkUsed(usedBy)
	return nil
}

func (m *MockTenantInvitationRepository) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if invitation, ok := m.invitations[id]; ok && invitation.TenantID == tenantID {
		delete(m.byToken, invitation.Token)
		delete(m.invitations, id)
	}
	return nil
}

func (m *MockTenantInvitationRepository) DeleteExpired(ctx context.Context) (int64, error) {
	if m.DeleteExpiredErr != nil {
		return 0, m.DeleteExpiredErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for id, invitation := range m.invitations {
		if invitation.IsExpired() && !invitation.IsUsed() {
			delete(m.byToken, invitation.Token)
			delete(m.invitations, id)
			count++
		}
	}
	return count, nil
}

func (m *MockTenantInvitationRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invitations = make(map[uuid.UUID]*domain.TenantInvitation)
	m.byToken = make(map[string]*domain.TenantInvitation)
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByTokenErr = nil
	m.GetByTenantIDErr = nil
	m.MarkUsedErr = nil
	m.DeleteErr = nil
	m.DeleteExpiredErr = nil
}

// Ensure interface compliance
var _ port.TenantRepository = (*MockTenantRepository)(nil)
var _ port.TenantMemberRepository = (*MockTenantMemberRepository)(nil)
var _ port.TenantInvitationRepository = (*MockTenantInvitationRepository)(nil)
