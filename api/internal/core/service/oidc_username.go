package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

const (
	fallbackUsername   = "user"
	randomSuffixLength = 6
	randomSuffixChars  = "abcdefghijklmnopqrstuvwxyz0123456789"
	// randomSuffixAttempts bounds the random fallback, which only runs after the
	// eight numbered candidates are taken.
	randomSuffixAttempts = 5
)

// DeriveUsername builds a free username from an ID token's claims at SSO signup.
// exists reports whether a candidate is already taken (case-insensitive). The
// final insert still relies on the unique index: callers retry on a conflict.
func DeriveUsername(claims port.OIDCClaims, exists func(string) (bool, error)) (string, error) {
	base := usernameBase(claims)

	try := func(candidate string) (bool, error) {
		// A reserved candidate counts as unavailable, so the caller moves on to the
		// numbered and random suffixes instead of failing the signup.
		name, err := domain.ValidateNewUsername(candidate)
		if err != nil {
			return false, nil
		}
		taken, err := exists(name)
		if err != nil {
			return false, fmt.Errorf("oidc.DeriveUsername: %w", err)
		}
		return !taken, nil
	}

	free, err := try(base)
	if err != nil {
		return "", err
	}
	if free {
		return base, nil
	}

	for n := 2; n <= 9; n++ {
		suffix := "-" + strconv.Itoa(n)
		candidate := cutUsername(base, domain.MaxUsernameLength-len(suffix)) + suffix
		free, err := try(candidate)
		if err != nil {
			return "", err
		}
		if free {
			return candidate, nil
		}
	}

	for range randomSuffixAttempts {
		suffix, err := randomUsernameSuffix()
		if err != nil {
			return "", err
		}
		candidate := cutUsername(base, domain.MaxUsernameLength-1-randomSuffixLength) + "-" + suffix
		free, err := try(candidate)
		if err != nil {
			return "", err
		}
		if free {
			return candidate, nil
		}
	}
	return "", errors.New("oidc.DeriveUsername: no free username")
}

// usernameBase turns the claims into a valid, unchecked username base: the
// preferred username, else the local part of the email, else "user".
func usernameBase(claims port.OIDCClaims) string {
	candidate := claims.PreferredUsername
	if candidate == "" {
		candidate, _, _ = strings.Cut(claims.Email, "@")
	}
	candidate = strings.ToLower(candidate)

	mapped := make([]byte, 0, len(candidate))
	for i := 0; i < len(candidate); i++ {
		b := candidate[i]
		if isUsernameAlphaNum(b) || b == '.' || b == '_' || b == '-' {
			mapped = append(mapped, b)
		} else {
			mapped = append(mapped, '-')
		}
	}

	base := strings.TrimFunc(cutUsername(string(mapped), domain.MaxUsernameLength), func(r rune) bool {
		return r < 0x80 && !isUsernameAlphaNum(byte(r))
	})
	if len(base) < domain.MinUsernameLength {
		return fallbackUsername
	}
	return base
}

func isUsernameAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func cutUsername(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}

func randomUsernameSuffix() (string, error) {
	out := make([]byte, randomSuffixLength)
	limit := big.NewInt(int64(len(randomSuffixChars)))
	for i := range out {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("oidc.DeriveUsername: random suffix: %w", err)
		}
		out[i] = randomSuffixChars[n.Int64()]
	}
	return string(out), nil
}
