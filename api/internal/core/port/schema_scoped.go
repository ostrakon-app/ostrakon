package port

import (
	"context"

	"github.com/google/uuid"
)

// SchemaSamplePerTrigger is the number of most recent events read per trigger to
// discover its metadata fields, the same sample as GET /triggers/:id/metadata.
const SchemaSamplePerTrigger = 1000

// ScopedSchemaQuery is the metadata schema of several triggers in one query.
type ScopedSchemaQuery struct {
	TriggerIDs []uuid.UUID
	// Since is the oldest event time sampled (absolute, RFC3339): the service
	// bounds it to the last 30 days.
	Since string
}

// ScopedSchemaResult is the merged schema of a scope: the union of the fields of
// every trigger sample. A key whose type differs between events or triggers gets
// the smallest type in alphabetical order (array, boolean, null, number, object,
// string), the rule GET /triggers/:id/metadata applies inside one trigger.
type ScopedSchemaResult struct {
	Fields []MetadataField
	// SampledEvents is the number of events read, at most SchemaSamplePerTrigger
	// per trigger.
	SampledEvents int64
}

// ScopedFacetQuery is the facets of one metadata field over several triggers.
type ScopedFacetQuery struct {
	TriggerIDs []uuid.UUID
	Field      string
	// From and To are absolute and already bounded by the service.
	From   string
	To     string
	Filter map[string]interface{}
	Limit  int // Top values, already bounded by the service; 0 skips them
}

// ScopedMetadataRepository reads the metadata schema and facets of many triggers
// at once.
type ScopedMetadataRepository interface {
	// GetScopedMetadataSchema returns the merged schema of the triggers in one query.
	GetScopedMetadataSchema(ctx context.Context, query ScopedSchemaQuery) (*ScopedSchemaResult, error)
	// GetScopedMetadataFacets returns the top values, coverage and numeric range of
	// one key over every event of the triggers within the range and filter. Counts
	// are exact sums over the whole scope, grouped by value before the top N is
	// taken, never a merge of per-trigger top values.
	GetScopedMetadataFacets(ctx context.Context, query ScopedFacetQuery) (*FacetResult, error)
}
