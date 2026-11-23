package service_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hokanosekai/becounted/api/internal/core/service"
)

func TestParseMeasure(t *testing.T) {
	for name, tc := range map[string]struct {
		raw     string
		key     string
		invalid bool
	}{
		"empty is count":            {raw: ""},
		"count":                     {raw: "count"},
		"sum of a key":              {raw: "sum:cost_usd", key: "cost_usd"},
		"key with dots and dashes":  {raw: "sum:a.b-c", key: "a.b-c"},
		"key with a colon":          {raw: "sum:a:b", key: "a:b"},
		"unicode key":               {raw: "sum:coût", key: "coût"},
		"longest key":               {raw: "sum:" + strings.Repeat("k", service.MaxFacetFieldLength), key: strings.Repeat("k", service.MaxFacetFieldLength)},
		"empty key":                 {raw: "sum:", invalid: true},
		"key too long":              {raw: "sum:" + strings.Repeat("k", service.MaxFacetFieldLength+1), invalid: true},
		"control character":         {raw: "sum:a\nb", invalid: true},
		"nul byte":                  {raw: "sum:a\x00b", invalid: true},
		"invalid utf8":              {raw: "sum:\xff", invalid: true},
		"unknown measure":           {raw: "avg:cost_usd", invalid: true},
		"count with a key":          {raw: "count:cost_usd", invalid: true},
		"uppercase":                 {raw: "SUM:cost_usd", invalid: true},
		"no separator":              {raw: "sum", invalid: true},
		"padded":                    {raw: " count", invalid: true},
		"sql injection in the key":  {key: "x') OR 1=1; --", raw: "sum:x') OR 1=1; --"},
		"sql injection as measure":  {raw: "count; DROP TABLE events", invalid: true},
		"quote only as the measure": {raw: "'", invalid: true},
	} {
		t.Run(name, func(t *testing.T) {
			key, err := service.ParseMeasure(tc.raw)
			if tc.invalid {
				assert.ErrorIs(t, err, service.ErrInvalidMeasure)
				assert.Empty(t, key)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.key, key)
		})
	}
}
