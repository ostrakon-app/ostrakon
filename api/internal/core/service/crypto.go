package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

const (
	ospCharset    = "abcdefghijklmnopqrstuvwxyz0123456789"
	apiKeyCharset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

// GenerateOSP creates a random One Single Password
func GenerateOSP(length int) (string, error) {
	return generateRandomString(length, ospCharset)
}

// GenerateAPIKey creates a random API key with sk_ prefix
// Returns: (full key for user, key ID for storage, key hash for verification)
func GenerateAPIKey() (fullKey string, keyID string, keyHash string, err error) {
	// Generate 32 random chars
	randomPart, err := generateRandomString(32, apiKeyCharset)
	if err != nil {
		return "", "", "", err
	}

	fullKey = "sk_" + randomPart
	keyID = "sk_" + randomPart[:8] // First 8 chars as visible ID
	keyHash = HashSHA256(fullKey)

	return fullKey, keyID, keyHash, nil
}

// GenerateRefreshToken creates a random refresh token
func GenerateRefreshToken() (token string, hash string, err error) {
	token, err = generateRandomString(32, apiKeyCharset)
	if err != nil {
		return "", "", err
	}
	hash = HashSHA256(token)
	return token, hash, nil
}

func generateRandomString(length int, charset string) (string, error) {
	result := make([]byte, length)
	charsetLen := byte(len(charset))

	// rejection threshold: largest multiple of charsetLen that fits in a byte
	threshold := byte(256 - 256%int(charsetLen))

	buf := make([]byte, length*2) // over-allocate for rejection sampling
	for i := 0; i < length; {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("failed to generate random bytes: %w", err)
		}
		for _, b := range buf {
			if b < threshold {
				result[i] = charset[b%charsetLen]
				i++
				if i >= length {
					break
				}
			}
		}
	}

	return string(result), nil
}

// HashArgon2 hashes a password using Argon2id
func HashArgon2(password string, cfg config.AuthConfig) (string, error) {
	salt := make([]byte, cfg.ArgonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		cfg.ArgonIterations,
		cfg.ArgonMemory,
		cfg.ArgonParallelism,
		cfg.ArgonKeyLength,
	)

	// Encode as: $argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>
	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		cfg.ArgonMemory,
		cfg.ArgonIterations,
		cfg.ArgonParallelism,
		encodedSalt,
		encodedHash,
	), nil
}

// VerifyArgon2 verifies a password against an Argon2id hash
func VerifyArgon2(password, encodedHash string, cfg config.AuthConfig) (bool, error) {
	// Split by $ delimiter
	// Format: $argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 {
		return false, fmt.Errorf("invalid hash format: expected 6 parts, got %d", len(parts))
	}

	// parts[0] = "" (empty before first $)
	// parts[1] = "argon2id"
	// parts[2] = "v=19"
	// parts[3] = "m=65536,t=3,p=2"
	// parts[4] = salt (base64)
	// parts[5] = hash (base64)

	if parts[1] != "argon2id" {
		return false, fmt.Errorf("invalid hash algorithm: %s", parts[1])
	}

	// Parse version
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false, fmt.Errorf("invalid version format: %w", err)
	}

	// Parse parameters
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, fmt.Errorf("invalid parameters format: %w", err)
	}

	// Decode salt and hash directly from parts
	decodedSalt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("failed to decode salt: %w", err)
	}

	decodedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("failed to decode hash: %w", err)
	}

	// Compute hash with same parameters
	computedHash := argon2.IDKey(
		[]byte(password),
		decodedSalt,
		iterations,
		memory,
		parallelism,
		uint32(len(decodedHash)),
	)

	// Constant-time comparison
	return subtle.ConstantTimeCompare(computedHash, decodedHash) == 1, nil
}

// HashSHA256 creates a SHA256 hash of the input.
//
// Deprecated for OSP blind-index lookups: unsalted SHA-256 is brute-forceable
// offline for short OSPs. Use HMACBlindIndex for new OSP lookups. HashSHA256
// remains in use for (a) the legacy blind-index fallback during migration and
// (b) hashing high-entropy values (refresh tokens, API keys) where unsalted
// SHA-256 is appropriate.
func HashSHA256(input string) string {
	hash := sha256.Sum256([]byte(input))
	return hex.EncodeToString(hash[:])
}

// HMACBlindIndex computes the peppered blind index for an OSP.
//
// HMAC-SHA256 with a server-side pepper means a DB leak alone no longer allows
// offline brute-force of short OSPs (classic blind-index pattern, cf. CipherSweet).
// The pepper lives in config (outside the DB) and is required at startup.
func HMACBlindIndex(osp, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(osp))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySHA256 verifies a value against a SHA256 hash
func VerifySHA256(value, hash string) bool {
	computed := HashSHA256(value)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(hash)) == 1
}
