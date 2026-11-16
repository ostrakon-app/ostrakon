package service

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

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

// The web client trims the OSP before login and account deletion, which is
// only safe while no generated OSP can start or end with whitespace.
func TestGenerateOSPHasNoSurroundingWhitespace(t *testing.T) {
	for _, r := range ospCharset {
		assert.Falsef(t, unicode.IsSpace(r), "ospCharset contains whitespace rune %U", r)
	}

	for i := 0; i < 10000; i++ {
		osp, err := GenerateOSP(16)
		require.NoError(t, err)

		first, _ := utf8.DecodeRuneInString(osp)
		last, _ := utf8.DecodeLastRuneInString(osp)
		require.Falsef(t, unicode.IsSpace(first), "OSP %q starts with whitespace", osp)
		require.Falsef(t, unicode.IsSpace(last), "OSP %q ends with whitespace", osp)
		require.Equal(t, strings.TrimSpace(osp), osp)
	}
}
