package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

var (
	ErrAPIKeyNotFound             = errors.New("API key not found")
	ErrInvalidScopes              = errors.New("invalid scopes")
	ErrUnauthorizedTriggerInScope = errors.New("scope references trigger not owned by account")
)

// APIKeyService handles API key operations
type APIKeyService struct {
	apiKeyRepo       port.APIKeyRepository
	triggerRepo      port.TriggerRepository
	tenantMemberRepo port.TenantMemberRepository
	cache            port.APIKeyCache
	authzService     *AuthorizationService
}

// NewAPIKeyService creates a new API key service
func NewAPIKeyService(apiKeyRepo port.APIKeyRepository, triggerRepo port.TriggerRepository) *APIKeyService {
	return &APIKeyService{
		apiKeyRepo:  apiKeyRepo,
		triggerRepo: triggerRepo,
	}
}

// WithTenantMemberRepo sets the tenant member repository for tenant-based access validation
func (s *APIKeyService) WithTenantMemberRepo(repo port.TenantMemberRepository) *APIKeyService {
	s.tenantMemberRepo = repo
	return s
}

// WithCache sets the cache for the API key service
func (s *APIKeyService) WithCache(cache port.APIKeyCache) *APIKeyService {
	s.cache = cache
	return s
}

// WithAuthorizationService sets the authorization service for centralized permission checks
func (s *APIKeyService) WithAuthorizationService(authz *AuthorizationService) *APIKeyService {
	s.authzService = authz
	return s
}

// CreateResult contains the result of creating an API key
type CreateAPIKeyResult struct {
	ID        string    `json:"id"`
	FullKey   string    `json:"key"` // Full key, only shown once
	Name      string    `json:"name"`
	Scopes    []string  `json:"scopes"`
	CreatedAt time.Time `json:"created_at"`
}

// Create creates a new API key for an account
func (s *APIKeyService) Create(ctx context.Context, accountID uuid.UUID, name string, scopes []string) (*CreateAPIKeyResult, error) {
	// Validate scopes format
	if !domain.ValidateScopes(scopes) {
		return nil, ErrInvalidScopes
	}

	// Validate that all trigger IDs in scopes are accessible by this account
	triggerIDs := domain.ExtractTriggerIDsFromScopes(scopes)
	for _, triggerIDStr := range triggerIDs {
		triggerID, err := uuid.Parse(triggerIDStr)
		if err != nil {
			return nil, ErrInvalidScopes // Invalid UUID in scope
		}

		trigger, err := s.triggerRepo.GetByID(ctx, triggerID)
		if err != nil {
			return nil, fmt.Errorf("failed to verify trigger ownership: %w", err)
		}
		if trigger == nil {
			return nil, ErrUnauthorizedTriggerInScope
		}

		// Use centralized authorization service when available
		if s.authzService != nil {
			subject := &AuthSubject{
				Type:      "account",
				AccountID: accountID,
			}
			owns, err := s.authzService.CheckTriggerOwnership(ctx, subject, triggerID)
			if err != nil {
				return nil, fmt.Errorf("failed to check trigger ownership: %w", err)
			}
			if !owns {
				return nil, ErrUnauthorizedTriggerInScope
			}
		} else {
			// Fallback: manual ownership check (backward compat)
			// Check direct account ownership (account-owned triggers)
			hasAccess := trigger.OwnerType == domain.OwnerTypeAccount && trigger.OwnerID == accountID

			// Check legacy account ownership
			if !hasAccess && trigger.AccountID == accountID {
				hasAccess = true
			}

			// Check tenant membership for tenant-owned triggers
			if !hasAccess && trigger.OwnerType == domain.OwnerTypeTenant && s.tenantMemberRepo != nil {
				member, err := s.tenantMemberRepo.GetMembership(ctx, trigger.OwnerID, accountID)
				if err == nil && member != nil && member.CanManageTriggers() {
					hasAccess = true
				}
			}

			if !hasAccess {
				return nil, ErrUnauthorizedTriggerInScope
			}
		}
	}

	// Generate API key
	fullKey, keyID, keyHash, err := GenerateAPIKey()
	if err != nil {
		return nil, fmt.Errorf("failed to generate API key: %w", err)
	}

	// Create API key
	apiKey := domain.NewAPIKey(accountID, name, scopes, keyID, keyHash)
	if err := s.apiKeyRepo.Create(ctx, apiKey); err != nil {
		return nil, fmt.Errorf("failed to create API key: %w", err)
	}

	return &CreateAPIKeyResult{
		ID:        keyID,
		FullKey:   fullKey,
		Name:      name,
		Scopes:    scopes,
		CreatedAt: apiKey.CreatedAt,
	}, nil
}

// List returns all API keys for an account
func (s *APIKeyService) List(ctx context.Context, accountID uuid.UUID) ([]*domain.APIKey, error) {
	keys, err := s.apiKeyRepo.GetByAccountID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to list API keys: %w", err)
	}
	return keys, nil
}

// GetByID returns an API key by ID
func (s *APIKeyService) GetByID(ctx context.Context, id string) (*domain.APIKey, error) {
	key, err := s.apiKeyRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get API key: %w", err)
	}
	if key == nil {
		return nil, ErrAPIKeyNotFound
	}
	return key, nil
}

// Revoke deletes an API key
func (s *APIKeyService) Revoke(ctx context.Context, accountID uuid.UUID, keyID string) error {
	// Verify key belongs to account
	key, err := s.apiKeyRepo.GetByID(ctx, keyID)
	if err != nil {
		return fmt.Errorf("failed to get API key: %w", err)
	}
	if key == nil {
		return ErrAPIKeyNotFound
	}
	if key.AccountID != accountID {
		return ErrAPIKeyNotFound // Don't reveal that key exists but belongs to another account
	}

	// Store key hash for cache invalidation
	keyHash := key.KeyHash

	if err := s.apiKeyRepo.Delete(ctx, keyID); err != nil {
		return fmt.Errorf("failed to delete API key: %w", err)
	}

	// Invalidate cache
	if s.cache != nil {
		_ = s.cache.InvalidateAPIKey(ctx, keyHash) // Ignore cache errors
	}

	return nil
}
