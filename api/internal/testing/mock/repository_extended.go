package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// MockPublicEventQuotaRepository implements port.PublicEventQuotaRepository for testing
type MockPublicEventQuotaRepository struct {
	mu     sync.RWMutex
	quotas map[uuid.UUID]*domain.PublicEventQuota

	// Error injection
	GetByTriggerIDErr       error
	GetByTriggerIDsErr      error
	UpsertErr               error
	IncrementAndCheckErr    error
	IncrementByNAndCheckErr error
	DeleteErr               error
}

func NewMockPublicEventQuotaRepository() *MockPublicEventQuotaRepository {
	return &MockPublicEventQuotaRepository{
		quotas: make(map[uuid.UUID]*domain.PublicEventQuota),
	}
}

func (m *MockPublicEventQuotaRepository) GetByTriggerID(ctx context.Context, triggerID uuid.UUID) (*domain.PublicEventQuota, error) {
	if m.GetByTriggerIDErr != nil {
		return nil, m.GetByTriggerIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if quota, ok := m.quotas[triggerID]; ok {
		return quota, nil
	}
	return nil, nil
}

func (m *MockPublicEventQuotaRepository) GetByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]*domain.PublicEventQuota, error) {
	if m.GetByTriggerIDsErr != nil {
		return nil, m.GetByTriggerIDsErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make(map[uuid.UUID]*domain.PublicEventQuota)
	for _, id := range triggerIDs {
		if quota, ok := m.quotas[id]; ok {
			result[id] = quota
		}
	}
	return result, nil
}

func (m *MockPublicEventQuotaRepository) Upsert(ctx context.Context, quota *domain.PublicEventQuota) error {
	if m.UpsertErr != nil {
		return m.UpsertErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quotas[quota.TriggerID] = quota
	return nil
}

func (m *MockPublicEventQuotaRepository) IncrementAndCheck(ctx context.Context, triggerID uuid.UUID) (bool, error) {
	if m.IncrementAndCheckErr != nil {
		return false, m.IncrementAndCheckErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	quota, ok := m.quotas[triggerID]
	if !ok {
		return true, nil // No quota = unlimited
	}
	if quota.CanAcceptEvent() {
		quota.Increment()
		return true, nil
	}
	return false, nil
}

func (m *MockPublicEventQuotaRepository) IncrementByNAndCheck(ctx context.Context, triggerID uuid.UUID, n int) (int, error) {
	if m.IncrementByNAndCheckErr != nil {
		return 0, m.IncrementByNAndCheckErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	quota, ok := m.quotas[triggerID]
	if !ok {
		return n, nil // No quota = all accepted
	}
	accepted := 0
	for i := 0; i < n; i++ {
		if quota.CanAcceptEvent() {
			quota.Increment()
			accepted++
		} else {
			break
		}
	}
	return accepted, nil
}

func (m *MockPublicEventQuotaRepository) Delete(ctx context.Context, triggerID uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.quotas, triggerID)
	return nil
}

func (m *MockPublicEventQuotaRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quotas = make(map[uuid.UUID]*domain.PublicEventQuota)
	m.GetByTriggerIDErr = nil
	m.GetByTriggerIDsErr = nil
	m.UpsertErr = nil
	m.IncrementAndCheckErr = nil
	m.IncrementByNAndCheckErr = nil
	m.DeleteErr = nil
}

// MockAPIKeyRepository implements port.APIKeyRepository for testing
type MockAPIKeyRepository struct {
	mu     sync.RWMutex
	keys   map[string]*domain.APIKey
	byHash map[string]*domain.APIKey

	// Error injection
	CreateErr         error
	GetByIDErr        error
	GetByHashErr      error
	GetByAccountIDErr error
	UpdateLastUsedErr error
	DeleteErr         error
}

func NewMockAPIKeyRepository() *MockAPIKeyRepository {
	return &MockAPIKeyRepository{
		keys:   make(map[string]*domain.APIKey),
		byHash: make(map[string]*domain.APIKey),
	}
}

func (m *MockAPIKeyRepository) Create(ctx context.Context, key *domain.APIKey) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys[key.ID] = key
	m.byHash[key.KeyHash] = key
	return nil
}

func (m *MockAPIKeyRepository) GetByID(ctx context.Context, id string) (*domain.APIKey, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if key, ok := m.keys[id]; ok {
		return key, nil
	}
	return nil, nil
}

func (m *MockAPIKeyRepository) GetByHash(ctx context.Context, hash string) (*domain.APIKey, error) {
	if m.GetByHashErr != nil {
		return nil, m.GetByHashErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if key, ok := m.byHash[hash]; ok {
		return key, nil
	}
	return nil, nil
}

func (m *MockAPIKeyRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.APIKey, error) {
	if m.GetByAccountIDErr != nil {
		return nil, m.GetByAccountIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.APIKey, 0)
	for _, key := range m.keys {
		if key.AccountID == accountID {
			result = append(result, key)
		}
	}
	return result, nil
}

func (m *MockAPIKeyRepository) UpdateLastUsed(ctx context.Context, id string) error {
	if m.UpdateLastUsedErr != nil {
		return m.UpdateLastUsedErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if key, ok := m.keys[id]; ok {
		key.UpdateLastUsed()
	}
	return nil
}

func (m *MockAPIKeyRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if key, ok := m.keys[id]; ok {
		delete(m.byHash, key.KeyHash)
		delete(m.keys, id)
	}
	return nil
}

func (m *MockAPIKeyRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys = make(map[string]*domain.APIKey)
	m.byHash = make(map[string]*domain.APIKey)
	m.CreateErr = nil
	m.GetByIDErr = nil
	m.GetByHashErr = nil
	m.GetByAccountIDErr = nil
	m.UpdateLastUsedErr = nil
	m.DeleteErr = nil
}

// MockEventRepository implements port.EventRepository for testing
type MockEventRepository struct {
	mu     sync.RWMutex
	events []*domain.Event

	// Error injection
	BulkInsertErr   error
	GetStatsErr     error
	GetEventsErr    error
	ExportEventsErr error
	// ExportBlock, when set, makes ExportEvents wait on it (or ctx) after streaming.
	ExportBlock      chan struct{}
	GetGeoStatsErr   error
	GetFacetsErr     error
	DeleteExpiredErr error

	// For stats mocking
	StatsResult  *port.StatsResult
	EventsResult *port.EventsResult
	GeoResult    *port.GeoStatsResult
	FacetResult  *port.FacetResult

	// For metadata schema mocking
	MetadataSchema []port.MetadataField
	MetadataTotal  int64
	// MetadataSchemaErr fails every GetMetadataSchema call; MetadataSchemaErrFor
	// fails the given triggers only.
	MetadataSchemaErr    error
	MetadataSchemaErrFor map[uuid.UUID]error

	// Last queries received, for filter forwarding assertions
	LastStatsQuery  port.StatsQuery
	LastEventsQuery port.EventsQuery
	LastGeoQuery    port.GeoQuery
	LastFacetQuery  port.FacetQuery
}

func NewMockEventRepository() *MockEventRepository {
	return &MockEventRepository{
		events: make([]*domain.Event, 0),
	}
}

func (m *MockEventRepository) BulkInsert(ctx context.Context, events []*domain.Event) error {
	if m.BulkInsertErr != nil {
		return m.BulkInsertErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, events...)
	return nil
}

func (m *MockEventRepository) GetStats(ctx context.Context, query port.StatsQuery) (*port.StatsResult, error) {
	m.LastStatsQuery = query
	if m.GetStatsErr != nil {
		return nil, m.GetStatsErr
	}
	if m.StatsResult != nil {
		return m.StatsResult, nil
	}
	// Return empty stats
	return &port.StatsResult{
		TriggerID: query.TriggerID,
		From:      query.From,
		To:        query.To,
		Total:     0,
		Buckets:   []port.StatsBucket{},
	}, nil
}

func (m *MockEventRepository) GetEvents(ctx context.Context, query port.EventsQuery) (*port.EventsResult, error) {
	m.LastEventsQuery = query
	if m.GetEventsErr != nil {
		return nil, m.GetEventsErr
	}
	if m.EventsResult != nil {
		return m.EventsResult, nil
	}
	// Return empty events list
	return &port.EventsResult{
		TriggerID:  query.TriggerID,
		Events:     []*domain.Event{},
		NextCursor: nil,
		HasMore:    false,
	}, nil
}

// ExportEvents streams the seeded EventsResult to fn, then returns ExportEventsErr
// (so a failure can be injected mid-stream). A fn error or a cancelled ctx stops it.
func (m *MockEventRepository) ExportEvents(ctx context.Context, query port.EventsQuery, fn func(*domain.Event) error) error {
	m.LastEventsQuery = query
	if m.EventsResult != nil {
		for _, e := range m.EventsResult.Events {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(e); err != nil {
				return err
			}
		}
	}
	if m.ExportBlock != nil {
		select {
		case <-m.ExportBlock:
		case <-ctx.Done():
		}
	}
	return m.ExportEventsErr
}

func (m *MockEventRepository) DeleteExpired(ctx context.Context) (int64, error) {
	if m.DeleteExpiredErr != nil {
		return 0, m.DeleteExpiredErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var count int64
	remaining := make([]*domain.Event, 0)
	for _, event := range m.events {
		if event.ExpiresAt.After(now) {
			remaining = append(remaining, event)
		} else {
			count++
		}
	}
	m.events = remaining
	return count, nil
}

func (m *MockEventRepository) CountByAccountIDInPeriod(ctx context.Context, accountID uuid.UUID, from, to time.Time) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// For mock, we don't have account association, just return count of events in the time period
	var count int64
	for _, event := range m.events {
		if event.Time.After(from) && event.Time.Before(to) {
			count++
		}
	}
	return count, nil
}

func (m *MockEventRepository) CountByTriggerID(ctx context.Context, triggerID uuid.UUID) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var count int64
	for _, event := range m.events {
		if event.TriggerID == triggerID {
			count++
		}
	}
	return count, nil
}

func (m *MockEventRepository) CountByTriggerIDs(ctx context.Context, triggerIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	counts := make(map[uuid.UUID]int64)
	for _, event := range m.events {
		for _, id := range triggerIDs {
			if event.TriggerID == id {
				counts[id]++
			}
		}
	}
	return counts, nil
}

func (m *MockEventRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = make([]*domain.Event, 0)
	m.BulkInsertErr = nil
	m.GetStatsErr = nil
	m.GetEventsErr = nil
	m.GetGeoStatsErr = nil
	m.DeleteExpiredErr = nil
	m.StatsResult = nil
	m.EventsResult = nil
	m.GeoResult = nil
	m.GetFacetsErr = nil
	m.FacetResult = nil
}

func (m *MockEventRepository) GetAllEvents() []*domain.Event {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.events
}

func (m *MockEventRepository) GetMetadataSchema(ctx context.Context, triggerID uuid.UUID) ([]port.MetadataField, int64, error) {
	if err := m.MetadataSchemaErrFor[triggerID]; err != nil {
		return nil, 0, err
	}
	if m.MetadataSchemaErr != nil {
		return nil, 0, m.MetadataSchemaErr
	}
	if m.MetadataSchema != nil {
		return m.MetadataSchema, m.MetadataTotal, nil
	}
	// Return empty schema by default for tests
	return []port.MetadataField{}, 0, nil
}

// GetMetadataSchemaWithStats serves the same fixtures as GetMetadataSchema.
func (m *MockEventRepository) GetMetadataSchemaWithStats(ctx context.Context, triggerID uuid.UUID) ([]port.MetadataField, int64, error) {
	return m.GetMetadataSchema(ctx, triggerID)
}

func (m *MockEventRepository) GetGeoStats(ctx context.Context, query port.GeoQuery) (*port.GeoStatsResult, error) {
	m.LastGeoQuery = query
	if m.GetGeoStatsErr != nil {
		return nil, m.GetGeoStatsErr
	}
	if m.GeoResult != nil {
		return m.GeoResult, nil
	}
	return &port.GeoStatsResult{
		Countries: map[string]int64{},
		Cities:    []port.GeoCityCount{},
	}, nil
}

func (m *MockEventRepository) GetStatsByTriggerIDs(ctx context.Context, query port.GroupStatsQuery) (*port.GroupStatsResult, error) {
	return &port.GroupStatsResult{
		From:    query.From,
		To:      query.To,
		Total:   0,
		Buckets: []port.StatsBucket{},
	}, nil
}

// MockTriggerAccessRepository implements port.TriggerAccessRepository for testing
type MockTriggerAccessRepository struct {
	mu       sync.RWMutex
	accesses map[uuid.UUID]*domain.TriggerAccess

	// Error injection
	GrantErr           error
	RevokeErr          error
	RevokeByIDErr      error
	GetByIDErr         error
	GetByTriggerErr    error
	GetBySubjectErr    error
	CheckPermissionErr error
	GetAccessErr       error
}

func NewMockTriggerAccessRepository() *MockTriggerAccessRepository {
	return &MockTriggerAccessRepository{
		accesses: make(map[uuid.UUID]*domain.TriggerAccess),
	}
}

func (m *MockTriggerAccessRepository) Grant(ctx context.Context, access *domain.TriggerAccess) error {
	if m.GrantErr != nil {
		return m.GrantErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accesses[access.ID] = access
	return nil
}

func (m *MockTriggerAccessRepository) Revoke(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) error {
	if m.RevokeErr != nil {
		return m.RevokeErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, access := range m.accesses {
		if access.TriggerID == triggerID && access.SubjectType == subjectType && access.SubjectID == subjectID {
			delete(m.accesses, id)
			break
		}
	}
	return nil
}

func (m *MockTriggerAccessRepository) RevokeByID(ctx context.Context, id uuid.UUID) error {
	if m.RevokeByIDErr != nil {
		return m.RevokeByIDErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.accesses, id)
	return nil
}

func (m *MockTriggerAccessRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TriggerAccess, error) {
	if m.GetByIDErr != nil {
		return nil, m.GetByIDErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if access, ok := m.accesses[id]; ok {
		return access, nil
	}
	return nil, nil
}

func (m *MockTriggerAccessRepository) GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerAccess, error) {
	if m.GetByTriggerErr != nil {
		return nil, m.GetByTriggerErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TriggerAccess, 0)
	for _, access := range m.accesses {
		if access.TriggerID == triggerID {
			result = append(result, access)
		}
	}
	return result, nil
}

func (m *MockTriggerAccessRepository) GetBySubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]*domain.TriggerAccess, error) {
	if m.GetBySubjectErr != nil {
		return nil, m.GetBySubjectErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TriggerAccess, 0)
	for _, access := range m.accesses {
		if access.SubjectType == subjectType && access.SubjectID == subjectID {
			result = append(result, access)
		}
	}
	return result, nil
}

func (m *MockTriggerAccessRepository) CheckPermission(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID, permission string) (bool, error) {
	if m.CheckPermissionErr != nil {
		return false, m.CheckPermissionErr
	}
	access, err := m.GetAccess(ctx, triggerID, subjectType, subjectID)
	if err != nil {
		return false, err
	}
	if access == nil {
		return false, nil
	}
	return access.HasPermission(permission), nil
}

func (m *MockTriggerAccessRepository) GetAccess(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) (*domain.TriggerAccess, error) {
	if m.GetAccessErr != nil {
		return nil, m.GetAccessErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, access := range m.accesses {
		if access.TriggerID == triggerID && access.SubjectType == subjectType && access.SubjectID == subjectID {
			return access, nil
		}
	}
	return nil, nil
}

func (m *MockTriggerAccessRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accesses = make(map[uuid.UUID]*domain.TriggerAccess)
	m.GrantErr = nil
	m.RevokeErr = nil
	m.RevokeByIDErr = nil
	m.GetByIDErr = nil
	m.GetByTriggerErr = nil
	m.GetBySubjectErr = nil
	m.CheckPermissionErr = nil
	m.GetAccessErr = nil
}

// MockTriggerInvitationRepository implements port.TriggerInvitationRepository for testing
type MockTriggerInvitationRepository struct {
	mu          sync.RWMutex
	invitations map[uuid.UUID]*domain.TriggerInvitation
	byToken     map[string]*domain.TriggerInvitation

	// Error injection
	CreateErr        error
	GetByTokenErr    error
	GetByTriggerErr  error
	MarkUsedErr      error
	DeleteErr        error
	DeleteExpiredErr error
}

func NewMockTriggerInvitationRepository() *MockTriggerInvitationRepository {
	return &MockTriggerInvitationRepository{
		invitations: make(map[uuid.UUID]*domain.TriggerInvitation),
		byToken:     make(map[string]*domain.TriggerInvitation),
	}
}

func (m *MockTriggerInvitationRepository) Create(ctx context.Context, invitation *domain.TriggerInvitation) error {
	if m.CreateErr != nil {
		return m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invitations[invitation.ID] = invitation
	m.byToken[invitation.Token] = invitation
	return nil
}

func (m *MockTriggerInvitationRepository) GetByToken(ctx context.Context, token string) (*domain.TriggerInvitation, error) {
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

func (m *MockTriggerInvitationRepository) GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerInvitation, error) {
	if m.GetByTriggerErr != nil {
		return nil, m.GetByTriggerErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*domain.TriggerInvitation, 0)
	for _, invitation := range m.invitations {
		if invitation.TriggerID == triggerID {
			result = append(result, invitation)
		}
	}
	return result, nil
}

func (m *MockTriggerInvitationRepository) MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error {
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

func (m *MockTriggerInvitationRepository) Delete(ctx context.Context, triggerID, id uuid.UUID) error {
	if m.DeleteErr != nil {
		return m.DeleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	invitation, ok := m.invitations[id]
	if !ok || invitation.TriggerID != triggerID {
		return port.ErrInvitationNotFound
	}
	delete(m.byToken, invitation.Token)
	delete(m.invitations, id)
	return nil
}

func (m *MockTriggerInvitationRepository) DeleteExpired(ctx context.Context) (int64, error) {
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

func (m *MockTriggerInvitationRepository) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.invitations = make(map[uuid.UUID]*domain.TriggerInvitation)
	m.byToken = make(map[string]*domain.TriggerInvitation)
	m.CreateErr = nil
	m.GetByTokenErr = nil
	m.GetByTriggerErr = nil
	m.MarkUsedErr = nil
	m.DeleteErr = nil
	m.DeleteExpiredErr = nil
}

// Ensure interface compliance
var _ port.PublicEventQuotaRepository = (*MockPublicEventQuotaRepository)(nil)
var _ port.APIKeyRepository = (*MockAPIKeyRepository)(nil)
var _ port.EventRepository = (*MockEventRepository)(nil)
var _ port.TriggerAccessRepository = (*MockTriggerAccessRepository)(nil)
var _ port.TriggerInvitationRepository = (*MockTriggerInvitationRepository)(nil)

func (m *MockEventRepository) GetMetadataFacets(ctx context.Context, query port.FacetQuery) (*port.FacetResult, error) {
	m.LastFacetQuery = query
	if m.GetFacetsErr != nil {
		return nil, m.GetFacetsErr
	}
	if m.FacetResult != nil {
		return m.FacetResult, nil
	}
	return &port.FacetResult{Top: []port.FacetValue{}}, nil
}
