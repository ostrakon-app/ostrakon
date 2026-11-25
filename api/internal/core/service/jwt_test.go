package service

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

func newTestJWTService() *JWTService {
	return NewJWTService(config.AuthConfig{JWTSecret: "test-secret-test-secret-test-secret", JWTExpiry: time.Minute})
}

func signWithIssuer(t *testing.T, s *JWTService, issuer string) string {
	t.Helper()
	claims := JWTClaims{
		AccountID: uuid.New(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			Issuer:    issuer,
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	require.NoError(t, err)
	return signed
}

func TestJWTService_GenerateUsesOstrakonIssuer(t *testing.T) {
	s := newTestJWTService()
	token, err := s.Generate(uuid.New(), domain.PlanTier("free"))
	require.NoError(t, err)

	claims, err := s.Validate(token)
	require.NoError(t, err)
	assert.Equal(t, "ostrakon", claims.Issuer)
}

func TestJWTService_ValidateIssuers(t *testing.T) {
	s := newTestJWTService()

	t.Run("accepts a token issued before the rename", func(t *testing.T) {
		claims, err := s.Validate(signWithIssuer(t, s, "becounted"))
		require.NoError(t, err)
		assert.Equal(t, "becounted", claims.Issuer)
	})
	t.Run("accepts the current issuer", func(t *testing.T) {
		_, err := s.Validate(signWithIssuer(t, s, "ostrakon"))
		require.NoError(t, err)
	})
	t.Run("rejects an unknown issuer", func(t *testing.T) {
		_, err := s.Validate(signWithIssuer(t, s, "someone-else"))
		assert.ErrorIs(t, err, ErrInvalidToken)
	})
	t.Run("rejects a missing issuer", func(t *testing.T) {
		_, err := s.Validate(signWithIssuer(t, s, ""))
		assert.ErrorIs(t, err, ErrInvalidToken)
	})
}
