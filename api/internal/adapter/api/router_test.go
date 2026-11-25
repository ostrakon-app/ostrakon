package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthCheck_ServiceName(t *testing.T) {
	r := NewRouter(RouterConfig{})
	resp, err := r.App().Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	require.NoError(t, err)
	defer resp.Body.Close()

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "ok", body["status"])
	assert.Equal(t, "ostrakon", body["service"])
}

func TestCORS_AllowsBothClientIDHeaders(t *testing.T) {
	r := NewRouter(RouterConfig{CORSOrigins: "http://localhost:5173"})
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/triggers", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "X-Ostrakon-Client-Id")
	resp, err := r.App().Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	allowed := strings.ToLower(resp.Header.Get("Access-Control-Allow-Headers"))
	assert.Contains(t, allowed, "x-ostrakon-client-id")
	assert.Contains(t, allowed, "x-becounted-client-id")
}
