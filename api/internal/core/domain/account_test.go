package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

func TestNormalizeDisplayName(t *testing.T) {
	max := domain.MaxDisplayNameLength

	valid := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "Alice", "Alice"},
		{"allowed punctuation", "a-b_c.d e", "a-b_c.d e"},
		{"digits", "bot 42", "bot 42"},
		{"trimmed", "  Alice  ", "Alice"},
		{"exactly max", strings.Repeat("a", max), strings.Repeat("a", max)},
		{"max multi-byte runes count as one each", strings.Repeat("é", max), strings.Repeat("é", max)},
		{"cjk letters", "日本語の名前", "日本語の名前"},
		{"max after trim", " " + strings.Repeat("a", max) + " ", strings.Repeat("a", max)},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			got, err := domain.NormalizeDisplayName(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"spaces only", "     "},
		{"over max", strings.Repeat("a", max+1)},
		{"over max multi-byte", strings.Repeat("é", max+1)},
		{"at in name", "alice@home"},
		{"slash", "a/b"},
		{"angle brackets", "<b>x</b>"},
		{"emoji", "ali😀"},
		{"newline", "ali\nce"},
		{"tab inside", "ali\tce"},
		{"control char", "ali\x00ce"},
		{"zero width space", "ali​ce"},
		{"no-break space", "ali ce"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			_, err := domain.NormalizeDisplayName(tc.in)
			assert.ErrorIs(t, err, domain.ErrInvalidDisplayName)
		})
	}
}
