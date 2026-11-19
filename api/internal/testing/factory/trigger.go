package factory

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// TriggerBuilder provides a fluent interface for building Trigger test data
type TriggerBuilder struct {
	trigger *domain.Trigger
}

// NewTriggerBuilder creates a new TriggerBuilder with sensible defaults
func NewTriggerBuilder() *TriggerBuilder {
	now := time.Now()
	accountID := uuid.New()
	return &TriggerBuilder{
		trigger: &domain.Trigger{
			ID:                uuid.New(),
			AccountID:         accountID,
			OwnerType:         domain.OwnerTypeAccount,
			OwnerID:           accountID,
			CreatedBy:         accountID,
			Name:              "Test Trigger",
			Tags:              []string{},
			Visibility:        domain.VisibilityPrivate,
			AllowPublicEvents: false,
			EventMode:         domain.EventModeBoth,
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}
}

func (b *TriggerBuilder) WithID(id uuid.UUID) *TriggerBuilder {
	b.trigger.ID = id
	return b
}

func (b *TriggerBuilder) WithAccountID(id uuid.UUID) *TriggerBuilder {
	b.trigger.AccountID = id
	b.trigger.OwnerID = id
	b.trigger.CreatedBy = id
	return b
}

func (b *TriggerBuilder) WithOwnerType(ownerType domain.OwnerType) *TriggerBuilder {
	b.trigger.OwnerType = ownerType
	return b
}

func (b *TriggerBuilder) WithOwnerID(id uuid.UUID) *TriggerBuilder {
	b.trigger.OwnerID = id
	return b
}

// WithOwnerName sets the resolved owner label exposed on public payloads.
// The postgres repository fills it from the tenant name or a short account id;
// tests set it explicitly when they need a specific label.
func (b *TriggerBuilder) WithOwnerName(name string) *TriggerBuilder {
	b.trigger.OwnerName = name
	return b
}

func (b *TriggerBuilder) WithCreatedBy(id uuid.UUID) *TriggerBuilder {
	b.trigger.CreatedBy = id
	return b
}

func (b *TriggerBuilder) WithName(name string) *TriggerBuilder {
	b.trigger.Name = name
	return b
}

func (b *TriggerBuilder) WithTags(tags []string) *TriggerBuilder {
	b.trigger.Tags = tags
	return b
}

func (b *TriggerBuilder) WithColor(color string) *TriggerBuilder {
	b.trigger.Color = &color
	return b
}

func (b *TriggerBuilder) WithDescription(description string) *TriggerBuilder {
	b.trigger.Description = &description
	return b
}

func (b *TriggerBuilder) WithVisibility(visibility domain.TriggerVisibility) *TriggerBuilder {
	b.trigger.Visibility = visibility
	return b
}

func (b *TriggerBuilder) WithAllowPublicEvents(allow bool) *TriggerBuilder {
	b.trigger.AllowPublicEvents = allow
	return b
}

func (b *TriggerBuilder) WithEventMode(mode domain.EventMode) *TriggerBuilder {
	b.trigger.EventMode = mode
	return b
}

func (b *TriggerBuilder) WithMaxBatchSize(size int) *TriggerBuilder {
	b.trigger.MaxBatchSize = &size
	return b
}

func (b *TriggerBuilder) AsPublic() *TriggerBuilder {
	b.trigger.Visibility = domain.VisibilityPublic
	return b
}

func (b *TriggerBuilder) AsTenantOwned(tenantID uuid.UUID, createdBy uuid.UUID) *TriggerBuilder {
	b.trigger.OwnerType = domain.OwnerTypeTenant
	b.trigger.OwnerID = tenantID
	b.trigger.AccountID = uuid.Nil
	b.trigger.CreatedBy = createdBy
	b.trigger.Visibility = domain.VisibilityPrivate
	return b
}

func (b *TriggerBuilder) Build() *domain.Trigger {
	return b.trigger
}

// EventBuilder provides a fluent interface for building Event test data
type EventBuilder struct {
	event *domain.Event
}

// NewEventBuilder creates a new EventBuilder with sensible defaults
func NewEventBuilder() *EventBuilder {
	return &EventBuilder{
		event: &domain.Event{
			Time:      time.Now(),
			TriggerID: uuid.New(),
			Metadata:  json.RawMessage(`{}`),
			ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		},
	}
}

func (b *EventBuilder) WithTriggerID(id uuid.UUID) *EventBuilder {
	b.event.TriggerID = id
	return b
}

func (b *EventBuilder) WithMetadata(metadata json.RawMessage) *EventBuilder {
	b.event.Metadata = metadata
	return b
}

func (b *EventBuilder) WithMetadataMap(data map[string]interface{}) *EventBuilder {
	metadata, _ := json.Marshal(data)
	b.event.Metadata = metadata
	return b
}

func (b *EventBuilder) WithTime(t time.Time) *EventBuilder {
	b.event.Time = t
	return b
}

func (b *EventBuilder) WithExpiresAt(t time.Time) *EventBuilder {
	b.event.ExpiresAt = t
	return b
}

func (b *EventBuilder) WithSourceAccountID(id uuid.UUID) *EventBuilder {
	b.event.SourceAccountID = &id
	return b
}

func (b *EventBuilder) Build() *domain.Event {
	return b.event
}

// PublicEventQuotaBuilder provides a fluent interface for building PublicEventQuota test data
type PublicEventQuotaBuilder struct {
	quota *domain.PublicEventQuota
}

// NewPublicEventQuotaBuilder creates a new PublicEventQuotaBuilder with sensible defaults
func NewPublicEventQuotaBuilder() *PublicEventQuotaBuilder {
	now := time.Now()
	return &PublicEventQuotaBuilder{
		quota: &domain.PublicEventQuota{
			TriggerID:       uuid.New(),
			HourlyLimit:     100,
			DailyLimit:      1000,
			CurrentHourly:   0,
			CurrentDaily:    0,
			LastHourlyReset: now,
			LastDailyReset:  now,
		},
	}
}

func (b *PublicEventQuotaBuilder) WithTriggerID(id uuid.UUID) *PublicEventQuotaBuilder {
	b.quota.TriggerID = id
	return b
}

func (b *PublicEventQuotaBuilder) WithHourlyLimit(limit int) *PublicEventQuotaBuilder {
	b.quota.HourlyLimit = limit
	return b
}

func (b *PublicEventQuotaBuilder) WithDailyLimit(limit int) *PublicEventQuotaBuilder {
	b.quota.DailyLimit = limit
	return b
}

func (b *PublicEventQuotaBuilder) WithCurrentHourly(count int) *PublicEventQuotaBuilder {
	b.quota.CurrentHourly = count
	return b
}

func (b *PublicEventQuotaBuilder) WithCurrentDaily(count int) *PublicEventQuotaBuilder {
	b.quota.CurrentDaily = count
	return b
}

func (b *PublicEventQuotaBuilder) AsUnlimited() *PublicEventQuotaBuilder {
	b.quota.HourlyLimit = 0
	b.quota.DailyLimit = 0
	return b
}

func (b *PublicEventQuotaBuilder) AsExhausted() *PublicEventQuotaBuilder {
	b.quota.CurrentHourly = b.quota.HourlyLimit
	b.quota.CurrentDaily = b.quota.DailyLimit
	return b
}

func (b *PublicEventQuotaBuilder) Build() *domain.PublicEventQuota {
	return b.quota
}

// Convenience functions

// ValidTrigger creates a valid private trigger owned by the specified account
func ValidTrigger(accountID uuid.UUID) *domain.Trigger {
	return NewTriggerBuilder().WithAccountID(accountID).Build()
}

// PublicTrigger creates a valid public trigger owned by the specified account
func PublicTrigger(accountID uuid.UUID) *domain.Trigger {
	return NewTriggerBuilder().
		WithAccountID(accountID).
		AsPublic().
		WithAllowPublicEvents(true).
		Build()
}

// TenantTrigger creates a valid tenant-owned trigger
func TenantTrigger(tenantID, createdBy uuid.UUID) *domain.Trigger {
	return NewTriggerBuilder().
		AsTenantOwned(tenantID, createdBy).
		Build()
}

// ValidEvent creates a valid event for the specified trigger
func ValidEvent(triggerID uuid.UUID) *domain.Event {
	return NewEventBuilder().WithTriggerID(triggerID).Build()
}

// ValidQuota creates a valid public event quota for the specified trigger
func ValidQuota(triggerID uuid.UUID) *domain.PublicEventQuota {
	return NewPublicEventQuotaBuilder().WithTriggerID(triggerID).Build()
}
