package geoip

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lookupCount(t *testing.T, result string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != "becounted_geoip_lookups_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "result" && l.GetValue() == result {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestResolver_LookupCountsResults(t *testing.T) {
	resolver := newTestResolver(t)

	for _, tt := range []struct{ ip, result string }{
		{"81.2.69.142", "hit"},
		{"203.0.113.7", "miss"},
		{"not-an-ip", "error"},
	} {
		t.Run(tt.result, func(t *testing.T) {
			before := lookupCount(t, tt.result)
			resolver.Lookup(tt.ip)
			assert.Equal(t, before+1, lookupCount(t, tt.result))
		})
	}
}

func TestResolver_DisabledLookupIsNotCounted(t *testing.T) {
	var r *Resolver
	before := lookupCount(t, "miss") + lookupCount(t, "error")
	r.Lookup("81.2.69.142")
	assert.Equal(t, before, lookupCount(t, "miss")+lookupCount(t, "error"))
}
