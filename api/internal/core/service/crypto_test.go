package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHMACBlindIndex(t *testing.T) {
	const osp = "correct-horse-battery-staple"
	const pepper = "server-side-pepper-value"

	t.Run("differs from legacy SHA256", func(t *testing.T) {
		hmacIndex := HMACBlindIndex(osp, pepper)
		legacyIndex := HashSHA256(osp)

		require.NotEqual(t, legacyIndex, hmacIndex, "HMAC blind index must not equal unsalted SHA-256")
		assert.Len(t, hmacIndex, 64)
		assert.Regexp(t, "^[0-9a-f]{64}$", hmacIndex)
	})

	t.Run("deterministic and pepper-dependent", func(t *testing.T) {
		assert.Equal(t, HMACBlindIndex(osp, pepper), HMACBlindIndex(osp, pepper))
		assert.NotEqual(t, HMACBlindIndex(osp, pepper), HMACBlindIndex(osp, "different-pepper-value"))
	})
}
