package domain

import (
	"time"

	"github.com/google/uuid"
)

// TriggerVisibility represents the visibility level of a trigger
type TriggerVisibility string

const (
	VisibilityPrivate TriggerVisibility = "private" // Only owner can access
	VisibilityTenant  TriggerVisibility = "tenant"  // Tenant members can access
	VisibilityPublic  TriggerVisibility = "public"  // Everyone can access (read)
)

// OwnerType represents the type of entity that owns a trigger
type OwnerType string

const (
	OwnerTypeAccount OwnerType = "account"
	OwnerTypeTenant  OwnerType = "tenant"
	OwnerTypeSystem  OwnerType = "system" // For global public triggers
)

// EventMode represents what type of events a trigger accepts
type EventMode string

const (
	EventModeClick EventMode = "click" // Only individual events (no batch)
	EventModeBatch EventMode = "batch" // Both individual and batch events
	EventModeBoth  EventMode = "both"  // Both individual and batch events
)

// ValidateEventMode checks if an event mode value is valid
func ValidateEventMode(mode string) bool {
	switch EventMode(mode) {
	case EventModeClick, EventModeBatch, EventModeBoth:
		return true
	default:
		return false
	}
}

type Trigger struct {
	ID                uuid.UUID         `json:"id"`
	AccountID         uuid.UUID         `json:"account_id"` // Deprecated: Use OwnerID with OwnerType
	OwnerType         OwnerType         `json:"owner_type"`
	OwnerID           uuid.UUID         `json:"owner_id"`
	CreatedBy         uuid.UUID         `json:"created_by"` // Account that created the trigger
	Name              string            `json:"name"`
	Slug              *string           `json:"slug,omitempty"` // URL-friendly identifier for public access
	Tags              []string          `json:"tags"`
	Color             *string           `json:"color,omitempty"`
	Description       *string           `json:"description,omitempty"`
	Visibility        TriggerVisibility `json:"visibility"`
	AllowPublicEvents bool              `json:"allow_public_events"`
	EventMode         EventMode         `json:"event_mode"`
	MaxBatchSize      *int              `json:"max_batch_size,omitempty"`
	GroupID           *uuid.UUID        `json:"group_id,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`

	// OwnerName is the resolved owner label shown on public payloads: the
	// tenant name for tenant-owned triggers, otherwise a short form of the
	// owner account id. Populated by the public trigger queries only.
	OwnerName string `json:"owner_name,omitempty"`
}

// IsPublic returns true if the trigger has public visibility
func (t *Trigger) IsPublic() bool {
	return t.Visibility == VisibilityPublic
}

// IsTenantVisible returns true if the trigger is visible to tenant members
func (t *Trigger) IsTenantVisible() bool {
	return t.Visibility == VisibilityTenant || t.Visibility == VisibilityPublic
}

// IsPrivate returns true if the trigger is private (only owner can access)
func (t *Trigger) IsPrivate() bool {
	return t.Visibility == VisibilityPrivate
}

// CanBeReadPublicly returns true if the trigger can be read by anonymous users
func (t *Trigger) CanBeReadPublicly() bool {
	return t.IsPublic()
}

// CanAcceptPublicEvents returns true if anonymous users can create events on this trigger
func (t *Trigger) CanAcceptPublicEvents() bool {
	return t.IsPublic() && t.AllowPublicEvents
}

// IsOwnedByAccount returns true if the trigger is owned by an account
func (t *Trigger) IsOwnedByAccount() bool {
	return t.OwnerType == OwnerTypeAccount
}

// IsOwnedByTenant returns true if the trigger is owned by a tenant
func (t *Trigger) IsOwnedByTenant() bool {
	return t.OwnerType == OwnerTypeTenant
}

// IsGlobal returns true if the trigger is a system-owned global trigger
func (t *Trigger) IsGlobal() bool {
	return t.OwnerType == OwnerTypeSystem
}

// IsDirectOwner checks if an account is the direct owner of the trigger
// using the new OwnerType/OwnerID model with legacy AccountID fallback.
// For tenant-owned triggers, this returns false (tenant membership must be checked separately).
func (t *Trigger) IsDirectOwner(accountID uuid.UUID) bool {
	if t.OwnerType == OwnerTypeAccount && t.OwnerID == accountID {
		return true
	}
	// Legacy fallback for triggers not yet migrated
	if t.OwnerType == "" && t.AccountID == accountID {
		return true
	}
	return false
}

// HasSlug returns true if the trigger has a slug assigned
func (t *Trigger) HasSlug() bool {
	return t.Slug != nil && *t.Slug != ""
}

// AllowsBatchEvents returns true if the trigger accepts batch events
func (t *Trigger) AllowsBatchEvents() bool {
	return t.EventMode == EventModeBatch || t.EventMode == EventModeBoth
}

// GetEffectiveMaxBatchSize returns the effective batch size limit
// Uses trigger's MaxBatchSize if set, otherwise returns the global limit
func (t *Trigger) GetEffectiveMaxBatchSize(globalLimit int) int {
	if t.MaxBatchSize != nil && *t.MaxBatchSize > 0 {
		return *t.MaxBatchSize
	}
	return globalLimit
}

// NewTrigger creates a new trigger owned by an account
func NewTrigger(accountID uuid.UUID, name string, tags []string, color *string, description *string) *Trigger {
	if tags == nil {
		tags = []string{}
	}
	now := time.Now()
	return &Trigger{
		ID:          uuid.New(),
		AccountID:   accountID, // Deprecated, kept for backwards compatibility
		OwnerType:   OwnerTypeAccount,
		OwnerID:     accountID,
		CreatedBy:   accountID,
		Name:        name,
		Tags:        tags,
		Color:       color,
		Description: description,
		Visibility:  VisibilityPrivate,
		EventMode:   EventModeBoth,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// NewTenantTrigger creates a new trigger owned by a tenant
func NewTenantTrigger(tenantID uuid.UUID, createdBy uuid.UUID, name string, tags []string, color *string, description *string) *Trigger {
	if tags == nil {
		tags = []string{}
	}
	now := time.Now()
	return &Trigger{
		ID:          uuid.New(),
		AccountID:   uuid.Nil, // No direct account ownership
		OwnerType:   OwnerTypeTenant,
		OwnerID:     tenantID,
		CreatedBy:   createdBy,
		Name:        name,
		Tags:        tags,
		Color:       color,
		Description: description,
		Visibility:  VisibilityTenant, // Default to tenant visibility for tenant-owned triggers
		EventMode:   EventModeBoth,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// ValidateTriggerVisibility checks if a visibility value is valid
func ValidateTriggerVisibility(visibility string) bool {
	switch TriggerVisibility(visibility) {
	case VisibilityPrivate, VisibilityTenant, VisibilityPublic:
		return true
	default:
		return false
	}
}
