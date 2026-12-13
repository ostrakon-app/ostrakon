package service

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

func takenSet(names ...string) func(string) (bool, error) {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return func(u string) (bool, error) { return set[u], nil }
}

func TestDeriveUsername(t *testing.T) {
	long := strings.Repeat("a", 40)
	cases := []struct {
		name   string
		claims port.OIDCClaims
		taken  []string
		want   string
	}{
		{"preferred username lowercased", port.OIDCClaims{PreferredUsername: "Alice.Smith"}, nil, "alice.smith"},
		{"non ascii mapped then trimmed", port.OIDCClaims{PreferredUsername: "élodie"}, nil, "lodie"},
		{"only separators falls back", port.OIDCClaims{PreferredUsername: "__x__"}, nil, "user"},
		{"too short after trim", port.OIDCClaims{PreferredUsername: "a_"}, nil, "user"},
		{"cut to 32", port.OIDCClaims{PreferredUsername: long}, nil, strings.Repeat("a", 32)},
		{"cut then trimmed", port.OIDCClaims{PreferredUsername: strings.Repeat("a", 31) + ".b"}, nil, strings.Repeat("a", 31)},
		{"email local part", port.OIDCClaims{Email: "Bob.Jones@example.com"}, nil, "bob.jones"},
		{"preferred wins over email", port.OIDCClaims{PreferredUsername: "carol", Email: "other@example.com"}, nil, "carol"},
		{"space mapped to dash", port.OIDCClaims{PreferredUsername: "dan the man"}, nil, "dan-the-man"},
		{"no claims", port.OIDCClaims{}, nil, "user"},
		{"taken gets -2", port.OIDCClaims{PreferredUsername: "alice"}, []string{"alice"}, "alice-2"},
		{"taken up to -4", port.OIDCClaims{PreferredUsername: "alice"}, []string{"alice", "alice-2", "alice-3"}, "alice-4"},
		{"reserved preferred username gets -2", port.OIDCClaims{PreferredUsername: "Admin"}, nil, "admin-2"},
		{"reserved email local part gets -2", port.OIDCClaims{Email: "root@example.com"}, nil, "root-2"},
		{"reserved base and -2 taken gets -3", port.OIDCClaims{PreferredUsername: "support"}, []string{"support-2"}, "support-3"},
		{"suffix fits in 32", port.OIDCClaims{PreferredUsername: long}, []string{strings.Repeat("a", 32)}, strings.Repeat("a", 30) + "-2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DeriveUsername(tc.claims, takenSet(tc.taken...))
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			_, err = domain.NormalizeUsername(got)
			assert.NoError(t, err, "the derived name is a valid username")
		})
	}
}

func TestDeriveUsername_RandomSuffixWhenNumberedAreTaken(t *testing.T) {
	taken := []string{"alice"}
	for i := 2; i <= 9; i++ {
		taken = append(taken, "alice-"+string(rune('0'+i)))
	}
	got, err := DeriveUsername(port.OIDCClaims{PreferredUsername: "alice"}, takenSet(taken...))
	require.NoError(t, err)
	assert.Regexp(t, regexp.MustCompile(`^alice-[a-z0-9]{6}$`), got)

	randomSuffix := regexp.MustCompile(`-[a-z0-9]{6}$`)
	got, err = DeriveUsername(port.OIDCClaims{PreferredUsername: strings.Repeat("a", 40)},
		func(u string) (bool, error) { return !randomSuffix.MatchString(u), nil })
	require.NoError(t, err)
	assert.LessOrEqual(t, len(got), 32, "the suffix fits in the length limit")
	assert.Regexp(t, randomSuffix, got)
}

func TestDeriveUsername_LookupError(t *testing.T) {
	boom := errors.New("db down")
	_, err := DeriveUsername(port.OIDCClaims{PreferredUsername: "alice"}, func(string) (bool, error) { return false, boom })
	assert.ErrorIs(t, err, boom)
}
