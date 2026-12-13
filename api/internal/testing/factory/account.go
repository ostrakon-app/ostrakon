package factory

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// AccountBuilder provides a fluent interface for building Account test data
type AccountBuilder struct {
	account *domain.Account
}

// NewAccountBuilder creates a new AccountBuilder with sensible defaults
func NewAccountBuilder() *AccountBuilder {
	return &AccountBuilder{
		account: &domain.Account{
			ID:        uuid.New(),
			Plan:      domain.PlanFree,
			CreatedAt: time.Now(),
		},
	}
}

func (b *AccountBuilder) WithID(id uuid.UUID) *AccountBuilder {
	b.account.ID = id
	return b
}

func (b *AccountBuilder) WithPlan(plan domain.PlanTier) *AccountBuilder {
	b.account.Plan = plan
	return b
}

func (b *AccountBuilder) WithUsername(username string) *AccountBuilder {
	b.account.Username = &username
	return b
}

func (b *AccountBuilder) WithEmail(email string) *AccountBuilder {
	b.account.Email = &email
	return b
}

func (b *AccountBuilder) WithPasswordHash(hash string) *AccountBuilder {
	b.account.PasswordHash = &hash
	return b
}

func (b *AccountBuilder) WithoutPassword() *AccountBuilder {
	b.account.PasswordHash = nil
	return b
}

func (b *AccountBuilder) WithCreatedAt(t time.Time) *AccountBuilder {
	b.account.CreatedAt = t
	return b
}

func (b *AccountBuilder) Build() *domain.Account {
	return b.account
}

// AuthContextBuilder provides a fluent interface for building AuthContext test data
type AuthContextBuilder struct {
	authContext *domain.AuthContext
}

// NewAuthContextBuilder creates a new AuthContextBuilder with sensible defaults
func NewAuthContextBuilder() *AuthContextBuilder {
	return &AuthContextBuilder{
		authContext: &domain.AuthContext{
			AccountID: uuid.New(),
			Plan:      domain.PlanFree,
			AuthType:  domain.AuthTypeJWT,
			Scopes:    nil,
		},
	}
}

func (b *AuthContextBuilder) WithAccountID(id uuid.UUID) *AuthContextBuilder {
	b.authContext.AccountID = id
	return b
}

func (b *AuthContextBuilder) WithPlan(plan domain.PlanTier) *AuthContextBuilder {
	b.authContext.Plan = plan
	return b
}

func (b *AuthContextBuilder) WithAuthType(authType domain.AuthType) *AuthContextBuilder {
	b.authContext.AuthType = authType
	return b
}

func (b *AuthContextBuilder) WithScopes(scopes []string) *AuthContextBuilder {
	b.authContext.Scopes = scopes
	return b
}

func (b *AuthContextBuilder) AsJWT() *AuthContextBuilder {
	b.authContext.AuthType = domain.AuthTypeJWT
	b.authContext.Scopes = nil
	return b
}

func (b *AuthContextBuilder) AsAPIKey(scopes []string) *AuthContextBuilder {
	b.authContext.AuthType = domain.AuthTypeAPIKey
	b.authContext.Scopes = scopes
	return b
}

func (b *AuthContextBuilder) Build() *domain.AuthContext {
	return b.authContext
}

// RefreshTokenBuilder provides a fluent interface for building RefreshToken test data
type RefreshTokenBuilder struct {
	token *domain.RefreshToken
}

// NewRefreshTokenBuilder creates a new RefreshTokenBuilder with sensible defaults
func NewRefreshTokenBuilder() *RefreshTokenBuilder {
	return &RefreshTokenBuilder{
		token: &domain.RefreshToken{
			ID:         uuid.New(),
			AccountID:  uuid.New(),
			TokenHash:  "test-token-hash",
			FamilyID:   uuid.New(),
			Generation: 0,
			ExpiresAt:  time.Now().Add(24 * time.Hour),
			CreatedAt:  time.Now(),
		},
	}
}

func (b *RefreshTokenBuilder) WithID(id uuid.UUID) *RefreshTokenBuilder {
	b.token.ID = id
	return b
}

func (b *RefreshTokenBuilder) WithAccountID(id uuid.UUID) *RefreshTokenBuilder {
	b.token.AccountID = id
	return b
}

func (b *RefreshTokenBuilder) WithTokenHash(hash string) *RefreshTokenBuilder {
	b.token.TokenHash = hash
	return b
}

func (b *RefreshTokenBuilder) WithFamilyID(id uuid.UUID) *RefreshTokenBuilder {
	b.token.FamilyID = id
	return b
}

func (b *RefreshTokenBuilder) WithGeneration(gen int) *RefreshTokenBuilder {
	b.token.Generation = gen
	return b
}

func (b *RefreshTokenBuilder) WithExpiresAt(t time.Time) *RefreshTokenBuilder {
	b.token.ExpiresAt = t
	return b
}

func (b *RefreshTokenBuilder) AsExpired() *RefreshTokenBuilder {
	b.token.ExpiresAt = time.Now().Add(-1 * time.Hour)
	return b
}

func (b *RefreshTokenBuilder) AsRotated() *RefreshTokenBuilder {
	now := time.Now()
	b.token.RotatedAt = &now
	return b
}

func (b *RefreshTokenBuilder) AsRevoked() *RefreshTokenBuilder {
	now := time.Now()
	b.token.RevokedAt = &now
	return b
}

func (b *RefreshTokenBuilder) Build() *domain.RefreshToken {
	return b.token
}

// Convenience functions for quick creation

// ValidAccount creates a valid account with default values
func ValidAccount() *domain.Account {
	return NewAccountBuilder().Build()
}

// ValidAccountWithPlan creates a valid account with the specified plan
func ValidAccountWithPlan(plan domain.PlanTier) *domain.Account {
	return NewAccountBuilder().WithPlan(plan).Build()
}

// ValidJWTAuthContext creates a valid JWT auth context
func ValidJWTAuthContext(accountID uuid.UUID) *domain.AuthContext {
	return NewAuthContextBuilder().WithAccountID(accountID).AsJWT().Build()
}

// ValidAPIKeyAuthContext creates a valid API key auth context
func ValidAPIKeyAuthContext(accountID uuid.UUID, scopes []string) *domain.AuthContext {
	return NewAuthContextBuilder().WithAccountID(accountID).AsAPIKey(scopes).Build()
}

// ValidRefreshToken creates a valid refresh token
func ValidRefreshToken(accountID uuid.UUID) *domain.RefreshToken {
	return NewRefreshTokenBuilder().WithAccountID(accountID).Build()
}

// AuthIdentity creates an identity of an account at a provider, with a test issuer.
func AuthIdentity(accountID uuid.UUID, provider, subject string) *domain.AuthIdentity {
	return domain.NewAuthIdentity(accountID, provider, "https://idp.example.test", subject, nil)
}
