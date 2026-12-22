package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// RegisterResponse represents the registration response
type RegisterResponse struct {
	AccountID    uuid.UUID `json:"account_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Username     string    `json:"username" example:"alice"`
	Email        string    `json:"email" example:"alice@example.com"`
	AccessToken  string    `json:"access_token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	RefreshToken string    `json:"refresh_token" example:"a1b2c3d4e5f6g7h8i9j0..."`
	ExpiresIn    int64     `json:"expires_in" example:"900"`
}

// LoginResponse represents the login response
type LoginResponse struct {
	AccessToken  string `json:"access_token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	RefreshToken string `json:"refresh_token,omitempty" example:"a1b2c3d4e5f6g7h8i9j0..."`
	ExpiresIn    int64  `json:"expires_in" example:"900"`
}

// AccountResponse represents the account info response
type AccountResponse struct {
	ID          uuid.UUID      `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Username    *string        `json:"username,omitempty" example:"alice"`
	Email       *string        `json:"email,omitempty" example:"alice@example.com"`
	HasPassword bool           `json:"has_password" example:"true"`
	Plan        string         `json:"plan" example:"free"`
	Limits      LimitsResponse `json:"limits"`
	CreatedAt   time.Time      `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
	// DisplayName is the optional name shown to tenant members; absent when unset.
	DisplayName *string `json:"display_name,omitempty" example:"Alice"`
	// Identities lists the linked OIDC identities; only GET /auth/me fills it.
	Identities []IdentityResponse `json:"identities,omitempty"`
}

// IdentityResponse is an OIDC identity linked to the account.
type IdentityResponse struct {
	Provider  string    `json:"provider" example:"keycloak"`
	Name      string    `json:"name" example:"Company SSO"`
	Email     *string   `json:"email,omitempty" example:"alice@example.com"`
	CreatedAt time.Time `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
}

// OIDCProviderResponse is a login provider the instance offers. The SPA links
// the sign-in button to StartURL.
type OIDCProviderResponse struct {
	ID       string `json:"id" example:"keycloak"`
	Name     string `json:"name" example:"Company SSO"`
	StartURL string `json:"start_url" example:"https://ostrakon.example.com/api/v1/auth/oidc/keycloak/start"`
}

// CLIConfirmLookupResponse describes a pending CLI login for its confirmation page.
type CLIConfirmLookupResponse struct {
	Username    string    `json:"username" example:"alice"`
	DisplayName string    `json:"display_name,omitempty" example:"Alice"`
	Provider    string    `json:"provider" example:"Company SSO"`
	Client      string    `json:"client" example:"ostra CLI"`
	CreatedAt   time.Time `json:"created_at"`
}

// CLIConfirmResponse is where the browser goes after the decision: the loopback
// URL of the CLI with code or error and state.
type CLIConfirmResponse struct {
	Redirect string `json:"redirect" example:"http://127.0.0.1:53412/?code=VQqz9Zl0&state=abc"`
}

// AuthorizationURLResponse carries the provider URL the browser must go to.
type AuthorizationURLResponse struct {
	AuthorizationURL string `json:"authorization_url" example:"https://sso.example.com/realms/ostrakon/protocol/openid-connect/auth?client_id=ostrakon"`
}

// LimitsResponse represents plan limits
type LimitsResponse struct {
	RPM         int    `json:"rpm" example:"600"`
	Retention   string `json:"retention" example:"7 days"`
	MaxTriggers int    `json:"max_triggers" example:"5"`
	IsUnlimited bool   `json:"is_unlimited" example:"false"`
}

// NewLimitsResponse creates a limits response from domain limits
func NewLimitsResponse(limits domain.PlanLimits) LimitsResponse {
	return LimitsResponse{
		RPM:         limits.GetUnifiedRPM(),
		Retention:   limits.FormatRetention(),
		MaxTriggers: limits.MaxTriggers,
		IsUnlimited: limits.IsUnlimited,
	}
}

// NewAccountResponse creates an account response from domain
func NewAccountResponse(account *domain.Account) *AccountResponse {
	hasPassword := account.HasPassword()
	return &AccountResponse{
		ID:          account.ID,
		Username:    account.Username,
		Email:       account.Email,
		HasPassword: hasPassword,
		Plan:        account.Plan.String(),
		Limits:      NewLimitsResponse(account.GetLimits()),
		CreatedAt:   account.CreatedAt,
		DisplayName: account.DisplayName,
	}
}

// PublicQuotaResponse represents public event quota settings for a trigger
type PublicQuotaResponse struct {
	HourlyLimit   int `json:"hourly_limit" example:"100"`
	DailyLimit    int `json:"daily_limit" example:"1000"`
	CurrentHourly int `json:"current_hourly" example:"42"`
	CurrentDaily  int `json:"current_daily" example:"523"`
}

// NewPublicQuotaResponse creates a quota response from domain
func NewPublicQuotaResponse(quota *domain.PublicEventQuota) *PublicQuotaResponse {
	if quota == nil {
		return nil
	}
	return &PublicQuotaResponse{
		HourlyLimit:   quota.HourlyLimit,
		DailyLimit:    quota.DailyLimit,
		CurrentHourly: quota.CurrentHourly,
		CurrentDaily:  quota.CurrentDaily,
	}
}

// TriggerResponse represents a trigger response
type TriggerResponse struct {
	ID                uuid.UUID            `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	AccountID         *uuid.UUID           `json:"account_id,omitempty" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	OwnerType         string               `json:"owner_type" enums:"account,tenant,system" example:"account"`
	OwnerID           *uuid.UUID           `json:"owner_id,omitempty" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Visibility        string               `json:"visibility" enums:"private,public" example:"private"`
	Name              string               `json:"name" example:"user-signups"`
	Slug              *string              `json:"slug,omitempty" example:"user-signups"`
	Tags              []string             `json:"tags" example:"production,critical"`
	Color             *string              `json:"color,omitempty" example:"#FF5733"`
	Description       *string              `json:"description,omitempty" example:"Tracks user signups"`
	AllowPublicEvents bool                 `json:"allow_public_events" example:"false"`
	EventMode         string               `json:"event_mode" example:"both"`
	MaxBatchSize      *int                 `json:"max_batch_size,omitempty" example:"50"`
	PublicQuota       *PublicQuotaResponse `json:"public_quota,omitempty"`
	GroupID           *uuid.UUID           `json:"group_id,omitempty" format:"uuid"`
	OwnerName         string               `json:"owner_name,omitempty" example:"Acme"` // organization name, only set by owner=all
	TotalEvents       *int64               `json:"total_events,omitempty" example:"15234"`
	CreatedAt         time.Time            `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
	UpdatedAt         time.Time            `json:"updated_at" example:"2024-01-15T10:30:00.123456Z" format:"date-time"` // version for optimistic locking on PATCH
}

// NewTriggerResponse creates a trigger response from domain
func NewTriggerResponse(trigger *domain.Trigger, quota *domain.PublicEventQuota, totalEvents *int64) *TriggerResponse {
	tags := trigger.Tags
	if tags == nil {
		tags = []string{}
	}
	return &TriggerResponse{
		ID:                trigger.ID,
		AccountID:         &trigger.AccountID,
		OwnerType:         string(trigger.OwnerType),
		OwnerID:           &trigger.OwnerID,
		Visibility:        string(trigger.Visibility),
		Name:              trigger.Name,
		Slug:              trigger.Slug,
		Tags:              tags,
		Color:             trigger.Color,
		Description:       trigger.Description,
		AllowPublicEvents: trigger.AllowPublicEvents,
		EventMode:         string(trigger.EventMode),
		MaxBatchSize:      trigger.MaxBatchSize,
		GroupID:           trigger.GroupID,
		PublicQuota:       NewPublicQuotaResponse(quota),
		TotalEvents:       totalEvents,
		CreatedAt:         trigger.CreatedAt,
		UpdatedAt:         trigger.UpdatedAt,
	}
}

// HideOwnerFields removes who owns the trigger and how it is managed, for a
// caller who reads it through its public visibility alone.
func (r *TriggerResponse) HideOwnerFields() {
	r.AccountID, r.OwnerID, r.GroupID, r.PublicQuota = nil, nil, nil, nil
}

// PublicTriggerResponse represents a public trigger (without sensitive account info)
type PublicTriggerResponse struct {
	ID                uuid.UUID `json:"id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Slug              *string   `json:"slug,omitempty" example:"user-signups"`
	Name              string    `json:"name" example:"user-signups"`
	Tags              []string  `json:"tags" example:"analytics,signup"`
	Description       *string   `json:"description,omitempty" example:"Tracks user signups"`
	Color             *string   `json:"color,omitempty" example:"#FF5733"`
	OwnerType         string    `json:"owner_type" example:"tenant"`
	Owner             string    `json:"owner" example:"Acme Corp"`
	AllowPublicEvents bool      `json:"allow_public_events" example:"true"`
	EventMode         string    `json:"event_mode" example:"both"`
	MaxBatchSize      *int      `json:"max_batch_size,omitempty" example:"50"`
	TotalEvents       *int64    `json:"total_events,omitempty" example:"15234"`
}

// NewPublicTriggerResponse creates a public trigger response from domain
func NewPublicTriggerResponse(trigger *domain.Trigger, totalEvents *int64) *PublicTriggerResponse {
	tags := trigger.Tags
	if tags == nil {
		tags = []string{}
	}
	return &PublicTriggerResponse{
		ID:                trigger.ID,
		Slug:              trigger.Slug,
		Name:              trigger.Name,
		Tags:              tags,
		Description:       trigger.Description,
		Color:             trigger.Color,
		OwnerType:         string(trigger.OwnerType),
		Owner:             trigger.OwnerName,
		AllowPublicEvents: trigger.AllowPublicEvents,
		EventMode:         string(trigger.EventMode),
		MaxBatchSize:      trigger.MaxBatchSize,
		TotalEvents:       totalEvents,
	}
}

// PublicTriggerListResponse represents a paginated list of public triggers
type PublicTriggerListResponse struct {
	Triggers []*PublicTriggerResponse `json:"triggers"`
	Total    int                      `json:"total" example:"42"`
	Limit    int                      `json:"limit" example:"20"`
	Offset   int                      `json:"offset" example:"0"`
}

// APIKeyResponse represents an API key response
type APIKeyResponse struct {
	ID         string     `json:"id" example:"sk_abc123"`
	Name       string     `json:"name" example:"Production Key"`
	Scopes     []string   `json:"scopes" example:"trigger:hit:*,trigger:read:*"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty" example:"2024-01-15T10:30:00Z" format:"date-time"`
	CreatedAt  time.Time  `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
}

// APIKeyCreatedResponse includes the full key (only returned on creation)
type APIKeyCreatedResponse struct {
	ID        string    `json:"id" example:"sk_abc123"`
	Key       string    `json:"key" example:"sk_live_abc123xyz789def456..."` // Full key, only shown once
	Name      string    `json:"name" example:"Production Key"`
	Scopes    []string  `json:"scopes" example:"trigger:hit:*,trigger:read:*"`
	CreatedAt time.Time `json:"created_at" example:"2024-01-15T10:30:00Z" format:"date-time"`
}

// NewAPIKeyResponse creates an API key response from domain
func NewAPIKeyResponse(key *domain.APIKey) *APIKeyResponse {
	return &APIKeyResponse{
		ID:         key.ID,
		Name:       key.Name,
		Scopes:     key.Scopes,
		LastUsedAt: key.LastUsedAt,
		CreatedAt:  key.CreatedAt,
	}
}

// StatsResponse represents aggregated stats
type StatsResponse struct {
	TriggerID uuid.UUID `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	From      string    `json:"from" example:"2024-01-15T09:30:00Z"`
	To        string    `json:"to" example:"2024-01-15T10:30:00Z"`
	Total     int64     `json:"total" example:"1523"`
	// Measure is count, or sum:<key> when the request asked for a sum.
	Measure string `json:"measure,omitempty" example:"sum:cost_usd"`
	// TotalValue is the sum over the window, present with measure=sum:<key> only.
	TotalValue *float64         `json:"total_value,omitempty" example:"12.5"`
	Buckets    []BucketResponse `json:"buckets"`
}

// BucketResponse represents a time bucket
type BucketResponse struct {
	Time string `json:"time" example:"2024-01-15T10:00:00Z"`
	// Count is the number of events (with measure=sum:<key>, of those carrying a numeric key).
	Count int64 `json:"count" example:"152"`
	// Value is the sum of the key over the bucket, present with measure=sum:<key> only.
	Value *float64 `json:"value,omitempty" example:"1.25"`
}

// EventResponse represents a single event in the response
type EventResponse struct {
	Time      time.Time       `json:"time" example:"2024-01-15T10:30:00Z" format:"date-time"`
	TriggerID uuid.UUID       `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Metadata  json.RawMessage `json:"metadata" swaggertype:"object" extensions:"x-go-type=json.RawMessage"`
}

// EventsListResponse represents a paginated list of events
type EventsListResponse struct {
	TriggerID uuid.UUID       `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Events    []EventResponse `json:"events"`
	// NextCursor is opaque: pass it back as the cursor query parameter.
	NextCursor *string `json:"next_cursor,omitempty" example:"2024-01-15T10:29:00Z|48213"`
	HasMore    bool    `json:"has_more" example:"true"`
}

// NewEventsListResponse creates an events list response from port result
func NewEventsListResponse(result *port.EventsResult) *EventsListResponse {
	events := make([]EventResponse, len(result.Events))
	for i, e := range result.Events {
		events[i] = EventResponse{
			Time:      e.Time,
			TriggerID: e.TriggerID,
			Metadata:  e.Metadata,
		}
	}

	var nextCursor *string
	if result.NextCursor != nil {
		cursor := result.NextCursor.String()
		nextCursor = &cursor
	}

	return &EventsListResponse{
		TriggerID:  result.TriggerID,
		Events:     events,
		NextCursor: nextCursor,
		HasMore:    result.HasMore,
	}
}

// ScopedEventsListResponse is one page of the events of a scope of triggers.
type ScopedEventsListResponse struct {
	// Events carry their trigger_id, in global (time, id) order.
	Events []EventResponse `json:"events"`
	// NextCursor is opaque: pass it back as the cursor query parameter.
	NextCursor *string `json:"next_cursor,omitempty" example:"2024-01-15T10:29:00Z|48213"`
	HasMore    bool    `json:"has_more" example:"true"`
	// SkippedTriggerIDs lists the requested trigger_ids that do not exist or that the
	// caller may not read (the two cases are not told apart). Empty for the other scopes.
	SkippedTriggerIDs []uuid.UUID `json:"skipped_trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	// Truncated is true when the scope holds more readable triggers than the cap
	// (10000 for scope=all, 500 otherwise): only the oldest ones are read.
	Truncated bool `json:"truncated" example:"false"`
}

// NewScopedEventsListResponse creates a scoped events response from a page of events
func NewScopedEventsListResponse(result *port.EventsResult, skipped []uuid.UUID, truncated bool) *ScopedEventsListResponse {
	events := make([]EventResponse, len(result.Events))
	for i, e := range result.Events {
		events[i] = EventResponse{
			Time:      e.Time,
			TriggerID: e.TriggerID,
			Metadata:  e.Metadata,
		}
	}

	var nextCursor *string
	if result.NextCursor != nil {
		cursor := result.NextCursor.String()
		nextCursor = &cursor
	}

	if skipped == nil {
		skipped = []uuid.UUID{}
	}

	return &ScopedEventsListResponse{
		Events:            events,
		NextCursor:        nextCursor,
		HasMore:           result.HasMore,
		SkippedTriggerIDs: skipped,
		Truncated:         truncated,
	}
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error" example:"invalid_request"`
	Message string `json:"message,omitempty" example:"Invalid request body"`
}

// TriggerNameConflictResponse is the 409 body when transferring an organization's
// triggers collides with trigger names the owner already uses.
type TriggerNameConflictResponse struct {
	Error   string   `json:"error" example:"trigger_name_conflict"`
	Message string   `json:"message,omitempty" example:"trigger names already used by the owner"`
	Names   []string `json:"names" example:"signups,deploys"`
}

// SuccessResponse represents a generic success response
type SuccessResponse struct {
	Success bool   `json:"success" example:"true"`
	Message string `json:"message,omitempty" example:"Operation completed successfully"`
}

// StatusResponse represents a simple status acknowledgement response
type StatusResponse struct {
	Status string `json:"status" example:"ok"`
}

// BatchEventResponse represents the response for batch event submission
type BatchEventResponse struct {
	Accepted int `json:"accepted" example:"95"`
	Total    int `json:"total" example:"100"`
}

// UsageMetric represents a usage metric with current and max values
type UsageMetric struct {
	Current int `json:"current" example:"7"`
	Max     int `json:"max" example:"10"`
}

// APIRequestsMetric represents API request rate metrics
type APIRequestsMetric struct {
	CurrentRPM int `json:"current_rpm" example:"45"`
	MaxRPM     int `json:"max_rpm" example:"600"`
}

// UsageResponse represents account usage statistics
type UsageResponse struct {
	Period      string            `json:"period" example:"2026-01"`
	Triggers    UsageMetric       `json:"triggers"`
	Events      UsageMetric       `json:"events"`
	APIRequests APIRequestsMetric `json:"api_requests"`
}

// MetadataSchemaResponse represents discovered metadata fields for a trigger's events
type MetadataSchemaResponse struct {
	TriggerID uuid.UUID         `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Fields    map[string]string `json:"fields" swaggertype:"object,string" example:"page:string,userId:string,count:number"`
	// FieldStats maps each key of fields to its coverage and cardinality over the
	// 1000 most recent events sampled for the types.
	// Absent for a public-only reader.
	FieldStats          map[string]ScopedFieldStats `json:"field_stats" validate:"optional"`
	TotalEventsAnalyzed int64                       `json:"total_events_analyzed" example:"15234"`
}

// PublicMetadataSchemaResponse is MetadataSchemaResponse for anonymous visitors: it
// has no field_stats, which would tell them the cardinality of the data.
type PublicMetadataSchemaResponse struct {
	TriggerID           uuid.UUID         `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Fields              map[string]string `json:"fields" swaggertype:"object,string" example:"page:string,userId:string,count:number"`
	TotalEventsAnalyzed int64             `json:"total_events_analyzed" example:"15234"`
}

// GeoStatsResponse represents event counts grouped by country and by city
type GeoStatsResponse struct {
	TriggerID uuid.UUID         `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Countries map[string]int64  `json:"countries" example:"FR:120,US:45"`
	Cities    []GeoCityResponse `json:"cities"`
}

// GeoCityResponse represents a single city aggregation bucket
type GeoCityResponse struct {
	Name  string  `json:"name" example:"Rennes"`
	Lat   float64 `json:"lat" example:"48.1173"`
	Lon   float64 `json:"lon" example:"-1.6778"`
	Count int64   `json:"count" example:"42"`
}

// NewGeoStatsResponse creates a geo stats response from the repository result
func NewGeoStatsResponse(triggerID uuid.UUID, result *port.GeoStatsResult) *GeoStatsResponse {
	cities := make([]GeoCityResponse, len(result.Cities))
	for i, c := range result.Cities {
		cities[i] = GeoCityResponse{
			Name:  c.Name,
			Lat:   c.Lat,
			Lon:   c.Lon,
			Count: c.Count,
		}
	}

	countries := result.Countries
	if countries == nil {
		countries = map[string]int64{}
	}

	return &GeoStatsResponse{
		TriggerID: triggerID,
		Countries: countries,
		Cities:    cities,
	}
}

// NewMetadataSchemaResponse creates a metadata schema response from repository fields
func NewMetadataSchemaResponse(triggerID uuid.UUID, fields []port.MetadataField, total int64) *MetadataSchemaResponse {
	fieldMap := make(map[string]string, len(fields))
	stats := make(map[string]ScopedFieldStats, len(fields))
	for _, f := range fields {
		fieldMap[f.Key] = f.Type
		stats[f.Key] = ScopedFieldStats{Present: f.Present, Distinct: f.Distinct, DistinctCapped: f.DistinctCapped}
	}
	return &MetadataSchemaResponse{
		TriggerID:           triggerID,
		Fields:              fieldMap,
		FieldStats:          stats,
		TotalEventsAnalyzed: total,
	}
}

// NewPublicMetadataSchemaResponse creates a public metadata schema response from repository fields
func NewPublicMetadataSchemaResponse(triggerID uuid.UUID, fields []port.MetadataField, total int64) *PublicMetadataSchemaResponse {
	fieldMap := make(map[string]string, len(fields))
	for _, f := range fields {
		fieldMap[f.Key] = f.Type
	}
	return &PublicMetadataSchemaResponse{
		TriggerID:           triggerID,
		Fields:              fieldMap,
		TotalEventsAnalyzed: total,
	}
}

// MetadataFacetsResponse represents the facets of one metadata field over a time range
type MetadataFacetsResponse struct {
	TriggerID   uuid.UUID           `json:"trigger_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Field       string              `json:"field" example:"country"`
	From        string              `json:"from" example:"2026-01-15T10:30:00Z"`
	To          string              `json:"to" example:"2026-01-16T10:30:00Z"`
	TotalEvents int64               `json:"total_events" example:"15234"`
	Present     int64               `json:"present" example:"14000"`
	Top         []MetadataFacetItem `json:"top"`
	Min         *float64            `json:"min,omitempty" example:"1"`
	Max         *float64            `json:"max,omitempty" example:"99"`
}

// MetadataFacetItem is one top value of a field. Value is a JSON string, number or boolean.
type MetadataFacetItem struct {
	Value json.RawMessage `json:"value" swaggertype:"string" example:"FR"`
	Count int64           `json:"count" example:"420"`
}

// NewMetadataFacetsResponse creates a metadata facets response from the repository result
func NewMetadataFacetsResponse(triggerID uuid.UUID, field string, result *port.FacetResult) *MetadataFacetsResponse {
	top := make([]MetadataFacetItem, len(result.Top))
	for i, v := range result.Top {
		top[i] = MetadataFacetItem{Value: v.Value, Count: v.Count}
	}
	return &MetadataFacetsResponse{
		TriggerID:   triggerID,
		Field:       field,
		From:        result.From.Format(time.RFC3339),
		To:          result.To.Format(time.RFC3339),
		TotalEvents: result.TotalEvents,
		Present:     result.Present,
		Top:         top,
		Min:         result.Min,
		Max:         result.Max,
	}
}
