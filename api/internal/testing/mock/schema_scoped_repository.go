package mock

import (
	"context"
	"sync"

	"github.com/hoka/becounted/internal/core/port"
)

// MockScopedMetadataRepository is an in-memory port.ScopedMetadataRepository.
type MockScopedMetadataRepository struct {
	mu sync.Mutex
	// Schema and Facets are returned as is.
	Schema port.ScopedSchemaResult
	Facets port.FacetResult
	// Err, when set, is returned by both methods.
	Err error
	// SchemaCalls and FacetCalls count the queries; the Last* fields are the latest.
	SchemaCalls     int
	FacetCalls      int
	LastSchemaQuery port.ScopedSchemaQuery
	LastFacetQuery  port.ScopedFacetQuery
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
