package geoip

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewResolver_DisabledReturnsNil(t *testing.T) {
	resolver, err := NewResolver(false, "")
	require.NoError(t, err)
	assert.Nil(t, resolver)
}

func TestNewResolver_EnabledWithoutDatabaseFails(t *testing.T) {
	resolver, err := NewResolver(true, "")
	require.Error(t, err)
	assert.Nil(t, resolver)
}

func TestNewResolver_EnabledWithMissingDatabaseFails(t *testing.T) {
	resolver, err := NewResolver(true, "/nonexistent/GeoLite2-City.mmdb")
	require.Error(t, err)
	assert.Nil(t, resolver)
}

func TestResolver_NilLookupIsFailOpen(t *testing.T) {
	var resolver *Resolver

	info := resolver.Lookup("203.0.113.7")

	assert.Equal(t, Info{}, info)
	assert.False(t, info.Found())
}

func TestResolver_NilDatabaseIsFailOpen(t *testing.T) {
	resolver := &Resolver{}

	info := resolver.Lookup("203.0.113.7")

	assert.Equal(t, Info{}, info)
}

func TestParseIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		want bool
	}{
		{name: "ipv4", ip: "203.0.113.7", want: true},
		{name: "ipv6", ip: "::1", want: true},
		{name: "garbage", ip: "not-an-ip", want: false},
		{name: "empty", ip: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed := parseIP(tt.ip)
			if tt.want {
				assert.NotNil(t, parsed)
			} else {
				assert.Nil(t, parsed)
			}
		})
	}
}

func TestResolver_CloseOnNilIsSafe(t *testing.T) {
	var resolver *Resolver
	assert.NoError(t, resolver.Close())
}

func TestInfo_Found(t *testing.T) {
	assert.False(t, Info{}.Found())
	assert.True(t, Info{CountryCode: "FR"}.Found())
	assert.True(t, Info{City: "Rennes"}.Found())
}
