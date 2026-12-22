package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// ScopedSchemaRequest represents the query parameters of GET /events/schema.
// Exactly one of owner, scope, group_id and trigger_ids selects the triggers.
type ScopedSchemaRequest struct {
	Owner      string `query:"owner" example:"tenant:550e8400-e29b-41d4-a716-446655440000"` // "personal" or "tenant:<id>"
	Scope      string `query:"scope" example:"all" enums:"all"`
	GroupID    string `query:"group_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
}

// ScopedFacetsRequest represents the query parameters of GET /events/facets.
type ScopedFacetsRequest struct {
	Owner      string `query:"owner" example:"tenant:550e8400-e29b-41d4-a716-446655440000"` // "personal" or "tenant:<id>"
	Scope      string `query:"scope" example:"all" enums:"all"`
	GroupID    string `query:"group_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
	Field      string `query:"field" example:"country"`
	From       string `query:"from" example:"now-24h"`
	To         string `query:"to" example:"now"`
	Filter     string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
	Limit      *int   `query:"limit" example:"5"`                     // nil: default, 0: no top values
}

// ScopedFieldStats is the coverage and cardinality of one key over the sampled events.
type ScopedFieldStats struct {
	// Present is the number of sampled events holding the key.
	Present int64 `json:"present" example:"14000"`
	// Distinct is the number of distinct values of the key, at most 1000.
	Distinct int64 `json:"distinct" example:"12"`
	// DistinctCapped is true when the key has more than 1000 distinct values:
	// distinct is then the cap.
	DistinctCapped bool `json:"distinct_capped" example:"false"`
}

// ScopedSchemaResponse is the metadata schema merged over a scope of triggers.
type ScopedSchemaResponse struct {
	// Fields maps each key found in the sampled events to its type; a key seen
	// with several types keeps the smallest one in alphabetical order.
	Fields map[string]string `json:"fields" swaggertype:"object,string" example:"page:string,count:number"`
	// FieldStats maps each key of fields to its coverage and cardinality over the
	// same sampled events as total_events_analyzed. Absent when the scope holds a
	// trigger read only because it is public.
	FieldStats map[string]ScopedFieldStats `json:"field_stats" validate:"optional"`
	// TotalEventsAnalyzed is the number of events sampled (at most 1000 per trigger,
	// last 30 days), not the number of events of the triggers.
	TotalEventsAnalyzed int64 `json:"total_events_analyzed" example:"15234"`
	// SkippedTriggerIDs lists the requested trigger_ids that do not exist or that the
	// caller may not read (the two cases are not told apart). Empty for the other scopes.
	SkippedTriggerIDs []uuid.UUID `json:"skipped_trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	// Truncated is true when the scope holds more readable triggers than the cap
	// (10000 for scope=all, 500 otherwise): only the oldest ones are read.
	Truncated bool `json:"truncated" example:"false"`
}

// NewScopedSchemaResponse creates a scoped schema response.
func NewScopedSchemaResponse(fields []port.MetadataField, sampled int64, skipped []uuid.UUID, truncated bool) *ScopedSchemaResponse {
	fieldMap := make(map[string]string, len(fields))
	stats := make(map[string]ScopedFieldStats, len(fields))
	for _, f := range fields {
		fieldMap[f.Key] = f.Type
		stats[f.Key] = ScopedFieldStats{Present: f.Present, Distinct: f.Distinct, DistinctCapped: f.DistinctCapped}
	}
	if skipped == nil {
		skipped = []uuid.UUID{}
	}
	return &ScopedSchemaResponse{Fields: fieldMap, FieldStats: stats, TotalEventsAnalyzed: sampled, SkippedTriggerIDs: skipped, Truncated: truncated}
}

// ScopedFacetsResponse is the facets of one metadata field over a scope of triggers.
type ScopedFacetsResponse struct {
	Field       string              `json:"field" example:"country"`
	From        string              `json:"from" example:"2026-01-15T10:30:00Z"`
	To          string              `json:"to" example:"2026-01-16T10:30:00Z"`
	TotalEvents int64               `json:"total_events" example:"15234"`
	Present     int64               `json:"present" example:"14000"`
	Top         []MetadataFacetItem `json:"top"`
	Min         *float64            `json:"min,omitempty" example:"1"`
	Max         *float64            `json:"max,omitempty" example:"99"`
	// SkippedTriggerIDs lists the requested trigger_ids that do not exist or that the
	// caller may not read (the two cases are not told apart). Empty for the other scopes.
	SkippedTriggerIDs []uuid.UUID `json:"skipped_trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	// Truncated is true when the scope holds more readable triggers than the cap
	// (10000 for scope=all, 500 otherwise): only the oldest ones are read.
	Truncated bool `json:"truncated" example:"false"`
}

// NewScopedFacetsResponse creates a scoped facets response from the repository result.
func NewScopedFacetsResponse(field string, result *port.FacetResult, skipped []uuid.UUID, truncated bool) *ScopedFacetsResponse {
	top := make([]MetadataFacetItem, len(result.Top))
	for i, v := range result.Top {
		top[i] = MetadataFacetItem{Value: v.Value, Count: v.Count}
	}
	if skipped == nil {
		skipped = []uuid.UUID{}
	}
	return &ScopedFacetsResponse{
		Field:             field,
		From:              result.From.Format(time.RFC3339),
		To:                result.To.Format(time.RFC3339),
		TotalEvents:       result.TotalEvents,
		Present:           result.Present,
		Top:               top,
		Min:               result.Min,
		Max:               result.Max,
		SkippedTriggerIDs: skipped,
		Truncated:         truncated,
	}
}

// PublicScopedSchemaResponse is ScopedSchemaResponse for a scope holding a trigger
// read through its public visibility alone: it has no field_stats.
type PublicScopedSchemaResponse struct {
	Fields              map[string]string `json:"fields" swaggertype:"object,string" example:"page:string,userId:string,count:number"`
	TotalEventsAnalyzed int64             `json:"total_events_analyzed" example:"15234"`
	SkippedTriggerIDs   []uuid.UUID       `json:"skipped_trigger_ids"`
	Truncated           bool              `json:"truncated" example:"false"`
}

// NewPublicScopedSchemaResponse drops the field stats of a scoped schema response.
func NewPublicScopedSchemaResponse(r *ScopedSchemaResponse) *PublicScopedSchemaResponse {
	return &PublicScopedSchemaResponse{
		Fields:              r.Fields,
		TotalEventsAnalyzed: r.TotalEventsAnalyzed,
		SkippedTriggerIDs:   r.SkippedTriggerIDs,
		Truncated:           r.Truncated,
	}
}
