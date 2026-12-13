package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token has expired")
)

// jwtIssuer is the issuer of the tokens this service signs and accepts.
const jwtIssuer = "ostrakon"

// JWTClaims represents the claims stored in a JWT
type JWTClaims struct {
	AccountID uuid.UUID       `json:"account_id"`
	Plan      domain.PlanTier `json:"plan"`
	// SID is the refresh token family id of the session the token was issued for.
	// omitzero: a [16]byte is never "empty" for omitempty, so a token without a
	// session (issued before sessions were carried, or for tests) would carry a nil uuid.
	SID uuid.UUID `json:"sid,omitzero"`
	jwt.RegisteredClaims
}

// JWTService handles JWT generation and validation
type JWTService struct {
	secret []byte
	expiry time.Duration
}

// NewJWTService creates a new JWT service
func NewJWTService(cfg config.AuthConfig) *JWTService {
	return &JWTService{
		secret: []byte(cfg.JWTSecret),
		expiry: cfg.JWTExpiry,
	}
}

// Generate creates a new JWT for the given account, bound to no session.
func (s *JWTService) Generate(accountID uuid.UUID, plan domain.PlanTier) (string, error) {
	return s.GenerateForSession(accountID, plan, uuid.Nil)
}

// GenerateForSession creates a new JWT bound to a session, identified by the
// refresh token family id. The id stays the same across refresh rotations.
func (s *JWTService) GenerateForSession(accountID uuid.UUID, plan domain.PlanTier, sid uuid.UUID) (string, error) {
	now := time.Now()
	claims := JWTClaims{
		AccountID: accountID,
		Plan:      plan,
		SID:       sid,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.expiry)),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    jwtIssuer,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := token.SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return signedToken, nil
}

// Validate parses and validates a JWT token
func (s *JWTService) Validate(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	if claims.Issuer != jwtIssuer {
		return nil, fmt.Errorf("%w: unexpected issuer %q", ErrInvalidToken, claims.Issuer)
	}

	return claims, nil
}

// GetExpiry returns the JWT expiry duration
func (s *JWTService) GetExpiry() time.Duration {
	return s.expiry
}
