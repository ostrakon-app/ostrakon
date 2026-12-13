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

func TestNormalizeUsername(t *testing.T) {
	valid := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "alice", "alice"},
		{"uppercase to lower", "Alice_99", "alice_99"},
		{"trimmed", "  bob.1-2  ", "bob.1-2"},
		{"min length 3", "abc", "abc"},
		{"max length 32", strings.Repeat("a", 32), strings.Repeat("a", 32)},
		{"digits and allowed separators", "0a-b.c_9", "0a-b.c_9"},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			got, err := domain.NormalizeUsername(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"spaces only", "   "},
		{"too short", "ab"},
		{"too short after trim", "  ab  "},
		{"too long", strings.Repeat("a", 33)},
		{"contains at", "alice@example.com"},
		{"leading hyphen", "-alice"},
		{"trailing hyphen", "alice-"},
		{"leading dot", ".alice"},
		{"trailing dot", "alice."},
		{"leading underscore", "_alice"},
		{"trailing underscore", "alice_"},
		{"space inside", "ali ce"},
		{"non-ascii letter", "alicé"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			_, err := domain.NormalizeUsername(tc.in)
			assert.ErrorIs(t, err, domain.ErrInvalidUsername)
		})
	}
}

func TestNormalizeEmail(t *testing.T) {
	maxLocal := strings.Repeat("a", 64)
	// Build a valid 254-byte email: 64 + 1 ('@') + 189 = 254
	maxDomain := strings.Repeat("b", 60) + "." + strings.Repeat("c", 60) + "." + strings.Repeat("d", 63) + ".com"
	maxEmail := maxLocal + "@" + maxDomain
	require.Len(t, maxEmail, 254)

	valid := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "alice@example.com", "alice@example.com"},
		{"uppercase to lower", "Alice.Smith+tag@Example.COM", "alice.smith+tag@example.com"},
		{"trimmed", "  user@sub.domain.org  ", "user@sub.domain.org"},
		{"exactly 254 chars", maxEmail, maxEmail},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			got, err := domain.NormalizeEmail(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"spaces only", "   "},
		{"missing at", "alice.example.com"},
		{"missing domain dot", "alice@localhost"},
		{"leading dot in domain", "alice@.example.com"},
		{"trailing dot in domain", "alice@example.com."},
		{"consecutive dots in domain", "alice@example..com"},
		{"display name rejected", "Alice <alice@example.com>"},
		{"angle brackets rejected", "<alice@example.com>"},
		{"comment rejected", "alice@example.com (Alice)"},
		{"over 254 chars", maxEmail + "x"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			_, err := domain.NormalizeEmail(tc.in)
			assert.ErrorIs(t, err, domain.ErrInvalidEmail)
		})
	}
}

func TestValidatePassword(t *testing.T) {
	valid := []struct {
		name string
		in   string
	}{
		{"exact min 10 bytes", "0123456789"},
		{"leading and trailing spaces preserved", "  123456  "},
		{"exact max 128 bytes", strings.Repeat("a", 128)},
		{"utf8 multi-byte 10 bytes", "ééééé"},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			assert.NoError(t, domain.ValidatePassword(tc.in))
		})
	}

	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"9 bytes", "123456789"},
		{"9 spaces", "         "},
		{"129 bytes", strings.Repeat("a", 129)},
		{"utf8 over 128 bytes", strings.Repeat("é", 64) + "a"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			assert.ErrorIs(t, domain.ValidatePassword(tc.in), domain.ErrInvalidPassword)
		})
	}
}

func TestAccount_HasPassword(t *testing.T) {
	hash := "$argon2id$v=19$m=65536,t=1,p=1$c2FsdA$aGFzaA"
	empty := ""
	tests := []struct {
		name string
		hash *string
		want bool
	}{
		{"SSO-only account (NULL hash)", nil, false},
		{"empty hash", &empty, false},
		{"argon2 hash", &hash, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, (&domain.Account{PasswordHash: tt.hash}).HasPassword())
		})
	}
}

func TestValidateNewUsername_Reserved(t *testing.T) {
	for _, in := range []string{"admin", "ADMIN", "  Root ", "Administrator", "ostrakon", "Undefined", "docs", "status"} {
		t.Run(in, func(t *testing.T) {
			_, err := domain.ValidateNewUsername(in)
			assert.ErrorIs(t, err, domain.ErrUsernameReserved)
		})
	}

	t.Run("near misses stay valid", func(t *testing.T) {
		for _, in := range []string{"admin1", "my-root", "api.v2"} {
			_, err := domain.ValidateNewUsername(in)
			assert.NoError(t, err, in)
		}
	})

	t.Run("malformed stays invalid", func(t *testing.T) {
		_, err := domain.ValidateNewUsername("-admin")
		assert.ErrorIs(t, err, domain.ErrInvalidUsername)
	})
}

func TestNormalizeUsername_AllowsReserved(t *testing.T) {
	got, err := domain.NormalizeUsername("Admin")
	require.NoError(t, err)
	assert.Equal(t, "admin", got)
}
