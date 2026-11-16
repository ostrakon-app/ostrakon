package geoip

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testDB is the official MaxMind GeoIP2 City test database (Apache-2.0), shipped
// as a tiny fixture so lookups exercise the real MaxMind code path rather than
// only the fail-open nil paths.
const testDB = "testdata/GeoIP2-City-Test.mmdb"

func newTestResolver(t *testing.T) *Resolver {
	t.Helper()

	resolver, err := NewResolver(true, testDB)
	require.NoError(t, err)
	require.NotNil(t, resolver)
	t.Cleanup(func() { require.NoError(t, resolver.Close()) })

	return resolver
}

func TestResolver_LookupKnownIPs(t *testing.T) {
	resolver := newTestResolver(t)

	tests := []struct {
		ip      string
		country string
		city    string
		lat     float64
		lon     float64
	}{
		{ip: "81.2.69.142", country: "GB", city: "London", lat: 51.5142, lon: -0.0931},
		{ip: "89.160.20.128", country: "SE", city: "Linköping", lat: 58.4167, lon: 15.6167},
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			info := resolver.Lookup(tt.ip)

			assert.True(t, info.Found())
			assert.Equal(t, tt.country, info.CountryCode)
			assert.Equal(t, tt.city, info.City)
			require.NotNil(t, info.Latitude)
			require.NotNil(t, info.Longitude)
			assert.InDelta(t, tt.lat, *info.Latitude, 0.0001)
			assert.InDelta(t, tt.lon, *info.Longitude, 0.0001)
		})
	}
}

func TestResolver_LookupAbsentOrPrivateIPsAreEmpty(t *testing.T) {
	resolver := newTestResolver(t)

	for _, ip := range []string{"203.0.113.7", "10.0.0.1", "127.0.0.1", "::1"} {
		t.Run(ip, func(t *testing.T) {
			info := resolver.Lookup(ip)

			assert.Equal(t, Info{}, info)
			assert.False(t, info.Found())
		})
	}
}

func TestResolver_LookupMalformedIPIsEmpty(t *testing.T) {
	resolver := newTestResolver(t)

	info := resolver.Lookup("not-an-ip")

	assert.Equal(t, Info{}, info)
	assert.False(t, info.Found())
}
