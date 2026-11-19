package mock

import (
	"context"
	"sync"

	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// MockScopedMetadataRepository is an in-memory port.ScopedMetadataRepository.
type MockScopedMetadataRepository struct {
	mu sync.Mutex
	// Schema, Facets and Breakdown are returned as is.
	Schema    port.ScopedSchemaResult
	Facets    port.FacetResult
	Breakdown port.ScopedBreakdownResult
	// Err, when set, is returned by both methods.
	Err error
	// SchemaCalls and FacetCalls count the queries; the Last* fields are the latest.
	SchemaCalls        int
	FacetCalls         int
	BreakdownCalls     int
	LastSchemaQuery    port.ScopedSchemaQuery
	LastFacetQuery     port.ScopedFacetQuery
	LastBreakdownQuery port.ScopedBreakdownQuery
}

func NewMockScopedMetadataRepository() *MockScopedMetadataRepository {
	return &MockScopedMetadataRepository{}
}

func (m *MockScopedMetadataRepository) GetScopedMetadataSchema(ctx context.Context, query port.ScopedSchemaQuery) (*port.ScopedSchemaResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SchemaCalls++
	m.LastSchemaQuery = query
	if m.Err != nil {
		return nil, m.Err
	}
	res := m.Schema
	return &res, nil
}

func (m *MockScopedMetadataRepository) GetScopedMetadataFacets(ctx context.Context, query port.ScopedFacetQuery) (*port.FacetResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.FacetCalls++
	m.LastFacetQuery = query
	if m.Err != nil {
		return nil, m.Err
	}
	res := m.Facets
	return &res, nil
}

func (m *MockScopedMetadataRepository) GetScopedBreakdown(ctx context.Context, query port.ScopedBreakdownQuery) (*port.ScopedBreakdownResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.BreakdownCalls++
	m.LastBreakdownQuery = query
	if m.Err != nil {
		return nil, m.Err
	}
	res := m.Breakdown
	return &res, nil
}
