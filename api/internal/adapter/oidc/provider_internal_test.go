package oidc

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

func TestNew_DefaultsToATimeoutClient(t *testing.T) {
	p := New(config.OIDCProvider{ID: "keycloak"}, "https://ostrakon.example.test", nil)
	assert.Equal(t, 10*time.Second, p.httpClient.Timeout)

	custom := &http.Client{Timeout: time.Second}
	assert.Same(t, custom, New(config.OIDCProvider{ID: "keycloak"}, "https://ostrakon.example.test", custom).httpClient)
}
