package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

func TestValidateLoginEventType(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"login", "login", true},
		{"oidc login", "oidc_login", true},
		{"oidc signup", "oidc_signup", true},
		{"oidc link", "oidc_link", true},
		{"oidc unlink", "oidc_unlink", true},
		{"unknown", "bogus", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.ValidateLoginEventType(tt.value))
		})
	}
}

func TestLoginEvent_WithMetadata(t *testing.T) {
	event := domain.NewLoginEvent(uuid.New(), domain.LoginEventOIDCLink, true, domain.ClientInfo{})
	assert.Nil(t, event.Metadata)

	got := event.WithMetadata(map[string]string{"provider": "keycloak"})
	assert.Same(t, event, got)
	assert.Equal(t, map[string]string{"provider": "keycloak"}, event.Metadata)
}
