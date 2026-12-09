package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerifyArgon2(t *testing.T) {
	cfg := testAuthConfig()
	hash, err := HashArgon2(testPassword, cfg)
	require.NoError(t, err)

	ok, err := VerifyArgon2(testPassword, hash, cfg)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = VerifyArgon2("wrong-password", hash, cfg)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestHashAndVerifySHA256(t *testing.T) {
	h := HashSHA256("high-entropy-token")
	assert.Len(t, h, 64)
	assert.True(t, VerifySHA256("high-entropy-token", h))
	assert.False(t, VerifySHA256("other-token", h))
}
