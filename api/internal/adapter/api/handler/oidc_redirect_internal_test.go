package handler

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSPAURL(t *testing.T) {
	bases := []string{
		"https://o.example.com",
		"https://o.example.com/",
		"https://o.example.com/#",
		"https://o.example.com#",
	}
	for _, base := range bases {
		t.Run(base, func(t *testing.T) {
			b := normalizeBaseURL(base)
			assert.Equal(t, "https://o.example.com", b)
			assert.Equal(t, "https://o.example.com/#/auth/login", spaURL(b, "/auth/login"))
			assert.Equal(t, "https://o.example.com/#/auth/login?error=oidc_failed", spaURL(b, "/auth/login?error=oidc_failed"))
			assert.Equal(t, "https://o.example.com/#/settings/security?linked=keycloak", spaURL(b, "/settings/security?linked=keycloak"))
		})
	}
}
