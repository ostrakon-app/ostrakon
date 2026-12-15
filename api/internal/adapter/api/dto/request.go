package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// RegisterRequest represents the account registration request body
type RegisterRequest struct {
	Username string `json:"username" example:"alice"`
	Email    string `json:"email" example:"alice@example.com"`
	Password string `json:"password" example:"correct-horse-battery-staple"`
}

// LoginRequest represents the login request body
type LoginRequest struct {
	Identifier string `json:"identifier" example:"alice"`
	Password   string `json:"password" example:"correct-horse-battery-staple"`
}

// ChangePasswordRequest represents the password change request body
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" example:"old-horse-battery-staple"`
	NewPassword     string `json:"new_password" example:"new-horse-battery-staple"`
}

// RefreshRequest represents the refresh token request body
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" example:"a1b2c3d4e5f6g7h8i9j0..."`
}

// CLITokenRequest trades the one-time code of an ostra CLI SSO login (loopback flow)
// for a session. RedirectURI is the one given to the start endpoint.
type CLITokenRequest struct {
	Code         string `json:"code" validate:"required,max=256" example:"VQqz9Zl0..."`
	CodeVerifier string `json:"code_verifier" validate:"required,max=128" example:"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"`
	RedirectURI  string `json:"redirect_uri" validate:"required,max=64" example:"http://127.0.0.1:53412/"`
}

// CLIConfirmLookupRequest names the pending CLI login a confirmation page describes.
type CLIConfirmLookupRequest struct {
	Req string `json:"req" validate:"required,max=128" example:"VQqz9Zl0..."`
}

// CLIConfirmRequest approves or cancels a pending CLI login.
type CLIConfirmRequest struct {
	Req     string `json:"req" validate:"required,max=128" example:"VQqz9Zl0..."`
	Approve *bool  `json:"approve" validate:"required" example:"true"`
}

// LogoutRequest represents the logout request body
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" example:"a1b2c3d4e5f6g7h8i9j0..."`
}

// DeleteAccountRequest represents the account deletion confirmation body.
// Accounts with a password confirm with password; SSO-only accounts without a
// password confirm with confirm_username.
type DeleteAccountRequest struct {
	Password        string `json:"password,omitempty" example:"correct-horse-battery-staple"`
	ConfirmUsername string `json:"confirm_username,omitempty" example:"alice"`
}

// OIDCConfirmRequest is the body of the OIDC link and unlink calls. Password is
// the confirmation of an account that has one; an SSO-only account sends {} and
// relies on a step-up.
type OIDCConfirmRequest struct {
	Password string `json:"password,omitempty" example:"correct-horse-battery-staple"`
}

// CreateTriggerRequest represents the create trigger request body
type CreateTriggerRequest struct {
	Name              string              `json:"name" example:"user-signups"`
	Slug              *string             `json:"slug,omitempty" example:"user-signups"`
	Tags              []string            `json:"tags,omitempty" example:"production,critical"`
	Color             *string             `json:"color,omitempty" example:"#FF5733"`
	Description       *string             `json:"description,omitempty" example:"Tracks user signups"`
	Visibility        *string             `json:"visibility,omitempty" example:"private" enums:"private,public"`
	AllowPublicEvents *bool               `json:"allow_public_events,omitempty" example:"false"`
	PublicQuota       *PublicQuotaRequest `json:"public_quota,omitempty"`
	EventMode         *string             `json:"event_mode,omitempty" example:"both" enums:"click,batch,both"`
	MaxBatchSize      *int                `json:"max_batch_size,omitempty" example:"50"`
	GroupID           *uuid.UUID          `json:"group_id,omitempty" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Owner             string              `json:"owner,omitempty" example:"personal" enums:"personal,tenant:<id>"`
}

// UpdateTriggerRequest represents the update trigger request body
type UpdateTriggerRequest struct {
	Name              *string             `json:"name,omitempty" example:"user-registrations"`
	Slug              **string            `json:"slug,omitempty" example:"user-regs"`
	Tags              *[]string           `json:"tags,omitempty" example:"production,critical"`
	Color             **string            `json:"color,omitempty" example:"#FF5733"`
	Description       **string            `json:"description,omitempty" example:"Updated description"`
	Visibility        *string             `json:"visibility,omitempty" example:"public" enums:"private,public"`
	AllowPublicEvents *bool               `json:"allow_public_events,omitempty" example:"true"`
	PublicQuota       *PublicQuotaRequest `json:"public_quota,omitempty"`
	EventMode         *string             `json:"event_mode,omitempty" example:"click" enums:"click,batch,both"`
	MaxBatchSize      **int               `json:"max_batch_size,omitempty" example:"50"`
	GroupID           **string            `json:"group_id,omitempty"`
	// Version is the updated_at last read for this trigger; when set, the update is
	// refused with 409 stale_update if the trigger changed since. Omit to overwrite.
	Version *time.Time `json:"version,omitempty" example:"2024-01-15T10:30:00.123456Z" format:"date-time"`
}

// PublicQuotaRequest represents the public event quota settings
type PublicQuotaRequest struct {
	HourlyLimit *int `json:"hourly_limit,omitempty" example:"100"`
	DailyLimit  *int `json:"daily_limit,omitempty" example:"1000"`
}

// CreateAPIKeyRequest represents the create API key request body
type CreateAPIKeyRequest struct {
	Name   string   `json:"name" example:"Production Key"`
	Scopes []string `json:"scopes" example:"trigger:hit:*,trigger:read:*"`
}

// CreateEventRequest represents the create event request body
type CreateEventRequest struct {
	// Metadata contains custom event data as a JSON object
	Metadata json.RawMessage `json:"metadata,omitempty" swaggertype:"object" extensions:"x-go-type=json.RawMessage"`
}

// StatsRequest represents the stats query parameters
type StatsRequest struct {
	From     string `query:"from" example:"now-1h"`
	To       string `query:"to" example:"now"`
	Interval string `query:"interval" example:"5m"`
	Filter   string `query:"filter" example:"{\"source\":\"web\"}"` // JSON string
	Measure  string `query:"measure" example:"sum:cost_usd"`        // count (default) or sum:<metadata key>
}

// EventsRequest represents the events list query parameters
type EventsRequest struct {
	From   string `query:"from" example:"now-1h"`
	To     string `query:"to" example:"now"`
	Filter string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
	Sort   string `query:"sort" example:"desc" enums:"asc,desc"`
	Limit  int    `query:"limit" example:"100"`
	Cursor string `query:"cursor" example:"2024-01-15T10:30:00Z|48213"` // opaque next_cursor value; a bare RFC3339 timestamp is deprecated
}

// ScopedEventsRequest represents the query parameters of GET /events. Exactly one
// of owner, scope, group_id and trigger_ids selects the triggers.
type ScopedEventsRequest struct {
	Owner      string `query:"owner" example:"tenant:550e8400-e29b-41d4-a716-446655440000"` // "personal" or "tenant:<id>"
	Scope      string `query:"scope" example:"all" enums:"all"`
	GroupID    string `query:"group_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	TriggerIDs string `query:"trigger_ids" example:"550e8400-e29b-41d4-a716-446655440000,6ba7b810-9dad-11d1-80b4-00c04fd430c8"` // comma separated, at most 50
	From       string `query:"from" example:"now-1h"`
	To         string `query:"to" example:"now"`
	Filter     string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
	Sort       string `query:"sort" example:"desc" enums:"asc,desc"`
	Limit      int    `query:"limit" example:"100"`
	Cursor     string `query:"cursor" example:"2024-01-15T10:30:00Z|48213"` // opaque next_cursor value
}

// GeoRequest represents the geo aggregation query parameters
type GeoRequest struct {
	From   string `query:"from" example:"now-24h"`
	To     string `query:"to" example:"now"`
	Filter string `query:"filter" example:"{\"source\":\"web\"}"` // JSON string
}

// CreateBatchEventRequest represents a batch event submission request
type CreateBatchEventRequest struct {
	Events []CreateEventRequest `json:"events"`
}

// EventsExportRequest represents the CSV export query parameters
type EventsExportRequest struct {
	From   string `query:"from" example:"now-24h"`
	To     string `query:"to" example:"now"`
	Filter string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
}

// MetadataFacetsRequest represents the metadata facets query parameters
type MetadataFacetsRequest struct {
	Field  string `query:"field" example:"country"`
	From   string `query:"from" example:"now-24h"`
	To     string `query:"to" example:"now"`
	Filter string `query:"filter" example:"{\"page\":\"/home\"}"` // JSON string
	Limit  *int   `query:"limit" example:"5"`                     // nil: default, 0: no top values
}

// UpdateAccountRequest represents the update account request body.
// DisplayName: an empty string clears it; absent or null leaves it unchanged
// (same convention as the other update DTOs). Username renames the account.
// At least one of the two is required.
type UpdateAccountRequest struct {
	DisplayName **string `json:"display_name,omitempty" example:"Alice"`
	Username    *string  `json:"username,omitempty" example:"alice.smith"`
}
