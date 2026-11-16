package domain

import (
	"time"

	"github.com/google/uuid"
)

// Tenant represents a group/organization that can own triggers
type Tenant struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"` // URL-friendly unique identifier
	Description  *string   `json:"description,omitempty"`
	OwnerID      uuid.UUID `json:"owner_id"`      // Account that created the tenant
	Plan         PlanTier  `json:"plan"`          // Tenant has its own plan
	Color        string    `json:"color"`         // Display colour, empty when unset
	TriggerCount int       `json:"trigger_count"` // Derived: triggers owned by the tenant
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// NewTenant creates a new tenant
func NewTenant(ownerID uuid.UUID, name, slug string, description *string) *Tenant {
	now := time.Now()
	return &Tenant{
		ID:          uuid.New(),
		Name:        name,
		Slug:        slug,
		Description: description,
		OwnerID:     ownerID,
		Plan:        PlanFree, // Start with free plan
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// GetLimits returns the limits for this tenant based on its plan
func (t *Tenant) GetLimits() PlanLimits {
	return GetPlanLimits(t.Plan)
}

// CanCreateTrigger checks if this tenant can create a new trigger given current count
func (t *Tenant) CanCreateTrigger(currentCount int) bool {
	return canCreateTrigger(t.GetLimits(), currentCount)
}

// canCreateTrigger reports whether a trigger may be created under the given
// limits. A negative MaxTriggers or the unlimited flag both mean no limit.
func canCreateTrigger(limits PlanLimits, currentCount int) bool {
	if limits.IsUnlimited {
		return true
	}
	return limits.MaxTriggers < 0 || currentCount < limits.MaxTriggers
}
