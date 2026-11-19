package factory

import (
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// APIKeyBuilder provides a fluent interface for building APIKey test data
type APIKeyBuilder struct {
	key *domain.APIKey
}

// NewAPIKeyBuilder creates a new APIKeyBuilder with sensible defaults
func NewAPIKeyBuilder() *APIKeyBuilder {
	return &APIKeyBuilder{
		key: &domain.APIKey{
			ID:        "sk_test_" + uuid.New().String()[:8],
			AccountID: uuid.New(),
			KeyHash:   "test-key-hash",
			Name:      "Test API Key",
			Scopes:    []string{"trigger:read:*"},
			CreatedAt: time.Now(),
		},
	}
}

func (b *APIKeyBuilder) WithID(id string) *APIKeyBuilder {
	b.key.ID = id
	return b
}

func (b *APIKeyBuilder) WithAccountID(id uuid.UUID) *APIKeyBuilder {
	b.key.AccountID = id
	return b
}

func (b *APIKeyBuilder) WithKeyHash(hash string) *APIKeyBuilder {
	b.key.KeyHash = hash
	return b
}

func (b *APIKeyBuilder) WithName(name string) *APIKeyBuilder {
	b.key.Name = name
	return b
}

func (b *APIKeyBuilder) WithScopes(scopes []string) *APIKeyBuilder {
	b.key.Scopes = scopes
	return b
}

func (b *APIKeyBuilder) WithLastUsedAt(t time.Time) *APIKeyBuilder {
	b.key.LastUsedAt = &t
	return b
}

func (b *APIKeyBuilder) WithCreatedAt(t time.Time) *APIKeyBuilder {
	b.key.CreatedAt = t
	return b
}

func (b *APIKeyBuilder) WithFullAccess() *APIKeyBuilder {
	b.key.Scopes = []string{
		"trigger:read:*",
		"trigger:write:*",
		"trigger:manage:*",
	}
	return b
}

func (b *APIKeyBuilder) WithReadOnlyAccess() *APIKeyBuilder {
	b.key.Scopes = []string{"trigger:read:*"}
	return b
}

func (b *APIKeyBuilder) WithTriggerAccess(triggerID uuid.UUID, permissions ...string) *APIKeyBuilder {
	scopes := make([]string, 0, len(permissions))
	for _, perm := range permissions {
		scopes = append(scopes, "trigger:"+perm+":"+triggerID.String())
	}
	b.key.Scopes = scopes
	return b
}

func (b *APIKeyBuilder) Build() *domain.APIKey {
	return b.key
}

// Convenience functions

// ValidAPIKey creates a valid API key for the specified account with the given scopes
func ValidAPIKey(accountID uuid.UUID, scopes []string) *domain.APIKey {
	return NewAPIKeyBuilder().
		WithAccountID(accountID).
		WithScopes(scopes).
		Build()
}

// FullAccessAPIKey creates an API key with full trigger access
func FullAccessAPIKey(accountID uuid.UUID) *domain.APIKey {
	return NewAPIKeyBuilder().
		WithAccountID(accountID).
		WithFullAccess().
		Build()
}

// ReadOnlyAPIKey creates an API key with read-only access
func ReadOnlyAPIKey(accountID uuid.UUID) *domain.APIKey {
	return NewAPIKeyBuilder().
		WithAccountID(accountID).
		WithReadOnlyAccess().
		Build()
}
