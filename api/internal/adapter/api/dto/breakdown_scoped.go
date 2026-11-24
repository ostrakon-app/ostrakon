package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// ScopedBreakdownRequest represents the query parameters of GET /events/breakdown.
type ScopedBreakdownRequest struct {
	Owner      string `query:"owner" example:"tenant:550e8400-e29b-41d4-a716-446655440000"` // "personal" or "tenant:<id>"
	Scope      string `query:"scope" example:"all" enums:"all"`
	GroupID    string `query:"group_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
	Dimension  string `query:"dimension" example:"hour"`                                                                        // hour, weekday, @country or a metadata key
	Cross      string `query:"cross" example:"weekday"`                                                                         // optional second axis, same values
	TZ         string `query:"tz" example:"Europe/Paris"`                                                                       // IANA name, default UTC
	Measure    string `query:"measure" example:"sum:cost_usd"`                                                                  // count (default) or sum:<metadata key>
	From       string `query:"from" example:"now-24h"`
	To         string `query:"to" example:"now"`
	Filter     string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
	Limit      *int   `query:"limit" example:"20"`                    // nil: default
}

// BreakdownBucketResponse is the count of events for one value of the dimension.
type BreakdownBucketResponse struct {
	Key string `json:"key" example:"/home"`
	// Count is the number of events (with measure=sum:<key>, of those carrying a numeric key).
	Count int64 `json:"count" example:"1234"`
	// Value is the sum of the key, present with measure=sum:<key> only.
	Value *float64 `json:"value,omitempty" example:"12.5"`
}

// BreakdownPairResponse is the count of events for one (dimension, cross) pair.
type BreakdownPairResponse struct {
	Key string `json:"key" example:"1"`
	// CrossKey is null for the cross values beyond the limit, gathered together.
	CrossKey *string `json:"cross_key" example:"/home"`
	Count    int64   `json:"count" example:"42"`
	// Value is the sum of the key, present with measure=sum:<key> only.
	Value *float64 `json:"value,omitempty" example:"3.2"`
}

// ScopedBreakdownResponse is the exact count of events per value of one axis, or
// per pair of axes, over a scope of triggers.
type ScopedBreakdownResponse struct {
	Dimension string `json:"dimension" example:"hour"`
	Cross     string `json:"cross,omitempty" example:"weekday"`
	// Measure is count, or sum:<key> when the request asked for a sum.
	Measure string `json:"measure" example:"sum:cost_usd"`
	From    string `json:"from" example:"2026-01-15T10:30:00Z"`
	To      string `json:"to" example:"2026-01-16T10:30:00Z"`
	// Total is the number of events carrying the dimension, over the whole scope and
	// window; Total minus the sum of Buckets is what the limit cut. Zero with cross.
	Total int64 `json:"total" example:"15234"`
	// TotalValue is the sum behind Total, present with measure=sum:<key> only.
	TotalValue *float64 `json:"total_value,omitempty" example:"812.4"`
	// Buckets is empty with cross.
	Buckets []BreakdownBucketResponse `json:"buckets"`
	// Pairs is empty without cross.
	Pairs []BreakdownPairResponse `json:"pairs"`
	// SkippedTriggerIDs lists the requested trigger_ids that do not exist or that the
	// caller may not read (the two cases are not told apart). Empty for the other scopes.
	SkippedTriggerIDs []uuid.UUID `json:"skipped_trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	// Truncated is true when the scope holds more readable triggers than the cap
	// (10000 for scope=all, 500 otherwise): only the oldest ones are read.
	Truncated bool `json:"truncated" example:"false"`
}

// NewScopedBreakdownResponse creates a scoped breakdown response from the service result.
func NewScopedBreakdownResponse(b *service.ScopedBreakdown) *ScopedBreakdownResponse {
	buckets := make([]BreakdownBucketResponse, len(b.Result.Buckets))
	for i, v := range b.Result.Buckets {
		buckets[i] = BreakdownBucketResponse{Key: v.Key, Count: v.Count, Value: v.Value}
	}
	pairs := make([]BreakdownPairResponse, len(b.Result.Pairs))
	for i, v := range b.Result.Pairs {
		pairs[i] = BreakdownPairResponse{Key: v.Key, CrossKey: v.CrossKey, Count: v.Count, Value: v.Value}
	}
	skipped := b.SkippedTriggerIDs
	if skipped == nil {
		skipped = []uuid.UUID{}
	}
	return &ScopedBreakdownResponse{
		Dimension:         b.Dimension,
		Cross:             b.Cross,
		Measure:           b.Measure,
		From:              b.From.Format(time.RFC3339),
		To:                b.To.Format(time.RFC3339),
		Total:             b.Result.Total,
		TotalValue:        b.Result.TotalValue,
		Buckets:           buckets,
		Pairs:             pairs,
		SkippedTriggerIDs: skipped,
		Truncated:         b.Truncated,
	}
}
