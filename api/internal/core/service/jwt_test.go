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

	t.Run("accepts the current issuer", func(t *testing.T) {
		_, err := s.Validate(signWithIssuer(t, s, "ostrakon"))
		require.NoError(t, err)
	})
	t.Run("rejects another issuer", func(t *testing.T) {
		for _, issuer := range []string{"someone-else", "legacy-issuer", "Ostrakon", "ostrakon "} {
			_, err := s.Validate(signWithIssuer(t, s, issuer))
			assert.ErrorIs(t, err, ErrInvalidToken, issuer)
		}
	})
	t.Run("rejects a missing issuer", func(t *testing.T) {
		_, err := s.Validate(signWithIssuer(t, s, ""))
		assert.ErrorIs(t, err, ErrInvalidToken)
	})
}

func TestJWTService_SessionID(t *testing.T) {
	s := newTestJWTService()

	t.Run("GenerateForSession carries the sid claim", func(t *testing.T) {
		sid := uuid.New()
		token, err := s.GenerateForSession(uuid.New(), domain.PlanTier("free"), sid)
		require.NoError(t, err)

		claims, err := s.Validate(token)
		require.NoError(t, err)
		assert.Equal(t, sid, claims.SID)
	})

	t.Run("Generate has no session", func(t *testing.T) {
		token, err := s.Generate(uuid.New(), domain.PlanTier("free"))
		require.NoError(t, err)

		claims, err := s.Validate(token)
		require.NoError(t, err)
		assert.Equal(t, uuid.Nil, claims.SID)

		parsed, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
		require.NoError(t, err)
		assert.NotContains(t, parsed.Claims.(jwt.MapClaims), "sid", "a token without a session omits the claim")
	})
}
