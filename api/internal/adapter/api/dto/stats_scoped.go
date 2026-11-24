package dto

import "github.com/google/uuid"

// ScopedStatsRequest represents the query parameters of GET /stats. Exactly one of
// owner, scope, group_id and trigger_ids selects the triggers; by=trigger is required.
type ScopedStatsRequest struct {
	Owner      string `query:"owner" example:"tenant:550e8400-e29b-41d4-a716-446655440000"` // "personal" or "tenant:<id>"
	Scope      string `query:"scope" example:"all" enums:"all"`
	GroupID    string `query:"group_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
	By         string `query:"by" example:"trigger" enums:"trigger"`
	From       string `query:"from" example:"now-24h"`
	To         string `query:"to" example:"now"`
	Interval   string `query:"interval" example:"1h"`
	Filter     string `query:"filter" example:"{\"source\":\"web\"}"` // JSON string
}

// PublicScopedStatsRequest represents the query parameters of GET /public/stats.
type PublicScopedStatsRequest struct {
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
	From       string `query:"from" example:"now-24h"`
	To         string `query:"to" example:"now"`
	Interval   string `query:"interval" example:"1h"`
	Filter     string `query:"filter" example:"{\"source\":\"web\"}"` // JSON string, keys starting with _ refused
}

// TriggerBucketsResponse is the buckets of one trigger.
type TriggerBucketsResponse struct {
	// Buckets holds only the time buckets that contain events, in time order.
	Buckets []BucketResponse `json:"buckets"`
}

// ScopedStatsResponse is the stats of a scope of triggers, by trigger.
type ScopedStatsResponse struct {
	// Triggers is keyed by trigger ID. A readable trigger without events has empty buckets.
	Triggers map[string]TriggerBucketsResponse `json:"triggers"`
	// SkippedTriggerIDs lists the requested trigger_ids that do not exist or that the
	// caller may not read (the two cases are not told apart). Empty for the other scopes.
	SkippedTriggerIDs []uuid.UUID `json:"skipped_trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	// Truncated is true when the scope holds more readable triggers than the cap
	// (10000 for scope=all, 500 otherwise): only the oldest ones are read.
	Truncated bool `json:"truncated" example:"false"`
}
