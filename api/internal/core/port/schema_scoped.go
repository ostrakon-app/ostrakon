package port

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SchemaSamplePerTrigger is the number of most recent events read per trigger to
// discover its metadata fields, the same sample as GET /triggers/:id/metadata.
const SchemaSamplePerTrigger = 1000

// MaxScopedDistinct caps the distinct values counted per key in the scoped schema:
// past it, Distinct equals the cap and DistinctCapped is true.
const MaxScopedDistinct = 1000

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
	// BoundedTriggerIDs are the triggers of the query whose events older than
	// BoundedSince are left out; the others keep the whole window.
	BoundedTriggerIDs []uuid.UUID
	BoundedSince      time.Time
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
	// GetScopedBreakdown counts the events of the triggers per value of one axis (or
	// per pair of axes) within the range and filter, in one query over the whole
	// scope. Counts are exact: values are grouped before the limit is applied.
	GetScopedBreakdown(ctx context.Context, query ScopedBreakdownQuery) (*ScopedBreakdownResult, error)
}

// Builtin breakdown axes derived from the event time rather than from metadata.
const (
	BreakdownHour    = "hour"    // hour of the day, 0-23
	BreakdownWeekday = "weekday" // ISO day of the week, 1 (Monday) to 7 (Sunday)
)

// ScopedBreakdownQuery is the count of events per value of one axis (Dimension),
// or per pair of values when Cross is set, over several triggers.
type ScopedBreakdownQuery struct {
	TriggerIDs []uuid.UUID
	// Dimension and Cross are BreakdownHour, BreakdownWeekday or a metadata key.
	Dimension string
	Cross     string
	// From and To are absolute and already bounded by the service.
	From   string
	To     string
	Filter map[string]interface{}
	// Timezone is a valid IANA name; hour and weekday are read in it.
	Timezone string
	// Limit bounds the values kept per metadata axis (hour and weekday keep their
	// natural axis); already bounded by the service.
	Limit int
	// SumKey, when set, sums that numeric metadata key per value instead of counting
	// every event: only the events whose value is a JSON number are read, always
	// from raw events (never the hourly aggregate), and values are ranked by sum.
	SumKey string
	// BoundedTriggerIDs are the triggers of the query whose events older than
	// BoundedSince are left out; the others keep the whole window.
	BoundedTriggerIDs []uuid.UUID
	BoundedSince      time.Time
}

// BreakdownBucket is the count of events for one value of the dimension. Value is
// the sum of the measured key, nil unless the query set SumKey (Count is then the
// number of events summed).
type BreakdownBucket struct {
	Key   string
	Count int64
	Value *float64
}

// BreakdownPair is the count of events for one (dimension, cross) pair. A nil
// CrossKey gathers the cross values beyond the Limit.
type BreakdownPair struct {
	Key      string
	CrossKey *string
	Count    int64
	Value    *float64 // sum of the measured key, nil unless the query set SumKey
}

// ScopedBreakdownResult is the breakdown of a scope. Without Cross, Buckets holds
// the top values (natural order for hour and weekday, by count then value
// otherwise) and Total counts every event that carries the dimension, so
// Total - sum(Buckets) is what the limit cut. With Cross, Pairs holds the pairs of
// the top dimension values (events lacking either value are not counted).
type ScopedBreakdownResult struct {
	Buckets []BreakdownBucket
	Total   int64
	// TotalValue is the sum behind Total; nil unless the query set SumKey.
	TotalValue *float64
	Pairs      []BreakdownPair
}
