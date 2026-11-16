package domain

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripSystemMetadata(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]interface{}
		want  map[string]interface{}
	}{
		{
			name: "removes server-generated keys",
			input: map[string]interface{}{
				"_source_ip":   "203.0.113.7",
				"_user_agent":  "curl/8.0",
				"_geo_country": "FR",
				"_geo_city":    "Rennes",
				"_timestamp":   "2026-01-01T00:00:00Z",
				"page":         "/home",
			},
			want: map[string]interface{}{"page": "/home"},
		},
		{
			name: "removes arbitrary underscore-prefixed keys",
			input: map[string]interface{}{
				"_custom_internal": "secret",
				"count":            42,
			},
			want: map[string]interface{}{"count": 42},
		},
		{
			name:  "keeps metadata without system keys",
			input: map[string]interface{}{"page": "/home", "referrer": "google.com"},
			want:  map[string]interface{}{"page": "/home", "referrer": "google.com"},
		},
		{
			name:  "empty metadata",
			input: map[string]interface{}{},
			want:  map[string]interface{}{},
		},
		{
			name:  "nil metadata",
			input: nil,
			want:  map[string]interface{}{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripSystemMetadata(tt.input)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("StripSystemMetadata() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStripSystemMetadata_DoesNotMutateInput(t *testing.T) {
	input := map[string]interface{}{
		"_source_ip": "203.0.113.7",
		"page":       "/home",
	}

	StripSystemMetadata(input)

	if _, ok := input["_source_ip"]; !ok {
		t.Error("StripSystemMetadata() mutated its input map")
	}
}

func TestStripSystemMetadataJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "strips system keys",
			input: `{"_source_ip":"203.0.113.7","_user_agent":"curl/8.0","page":"/home"}`,
			want:  `{"page":"/home"}`,
		},
		{
			name:  "keeps user keys only",
			input: `{"page":"/home"}`,
			want:  `{"page":"/home"}`,
		},
		{
			name:  "non-object JSON fails closed",
			input: `["_source_ip"]`,
			want:  `{}`,
		},
		{
			name:  "invalid JSON fails closed",
			input: `{"_source_ip":`,
			want:  `{}`,
		},
		{
			name:  "empty payload fails closed",
			input: ``,
			want:  `{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripSystemMetadataJSON(json.RawMessage(tt.input))
			if string(got) != tt.want {
				t.Errorf("StripSystemMetadataJSON() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestMergeMetadata(t *testing.T) {
	ts := time.Now()

	tests := []struct {
		name         string
		defaults     DefaultMetadata
		userMetadata string
		wantKeys     []string // keys that must be present in result
		wantAbsent   []string // keys that must NOT be present in result
		wantValues   map[string]interface{}
	}{
		{
			name: "user cannot overwrite _source_ip",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				UserAgent: "test-agent",
				Timestamp: ts,
			},
			userMetadata: `{"_source_ip":"spoofed-ip","custom":"value"}`,
			wantKeys:     []string{"_source_ip", "_user_agent", "_timestamp", "custom"},
			wantAbsent:   []string{},
			wantValues: map[string]interface{}{
				"_source_ip": "1.2.3.4",
				"custom":     "value",
			},
		},
		{
			name: "user cannot overwrite _user_agent",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				UserAgent: "real-agent",
				Timestamp: ts,
			},
			userMetadata: `{"_user_agent":"fake-agent"}`,
			wantValues: map[string]interface{}{
				"_user_agent": "real-agent",
			},
		},
		{
			name: "user cannot overwrite _timestamp",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				Timestamp: ts,
			},
			userMetadata: `{"_timestamp":"2020-01-01T00:00:00Z"}`,
			wantValues: map[string]interface{}{
				"_timestamp": ts,
			},
		},
		{
			name: "user cannot overwrite _geo_country",
			defaults: DefaultMetadata{
				SourceIP:   "1.2.3.4",
				GeoCountry: "FR",
				Timestamp:  ts,
			},
			userMetadata: `{"_geo_country":"US"}`,
			wantValues: map[string]interface{}{
				"_geo_country": "FR",
			},
		},
		{
			name: "user cannot overwrite _geo_city",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				GeoCity:   "Rennes",
				Timestamp: ts,
			},
			userMetadata: `{"_geo_city":"Paris"}`,
			wantValues: map[string]interface{}{
				"_geo_city": "Rennes",
			},
		},
		{
			name: "user can set non-reserved keys",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				Timestamp: ts,
			},
			userMetadata: `{"page":"/home","referrer":"google.com"}`,
			wantKeys:     []string{"page", "referrer"},
			wantValues: map[string]interface{}{
				"page":     "/home",
				"referrer": "google.com",
			},
		},
		{
			name: "empty user metadata",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				Timestamp: ts,
			},
			userMetadata: `{}`,
			wantKeys:     []string{"_source_ip", "_timestamp"},
		},
		{
			name: "nil user metadata",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				Timestamp: ts,
			},
			userMetadata: "",
			wantKeys:     []string{"_source_ip", "_timestamp"},
		},
		{
			name: "arbitrary underscore-prefixed key is stripped",
			defaults: DefaultMetadata{
				SourceIP:  "1.2.3.4",
				Timestamp: ts,
			},
			userMetadata: `{"_custom_internal":"should be removed","normal":"kept"}`,
			wantAbsent:   []string{"_custom_internal"},
			wantValues: map[string]interface{}{
				"normal": "kept",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var userRaw json.RawMessage
			if tt.userMetadata != "" {
				userRaw = json.RawMessage(tt.userMetadata)
			}

			result, err := MergeMetadata(tt.defaults, userRaw)
			if err != nil {
				t.Fatalf("MergeMetadata() error = %v", err)
			}

			var resultMap map[string]interface{}
			if err := json.Unmarshal(result, &resultMap); err != nil {
				t.Fatalf("failed to unmarshal result: %v", err)
			}

			// Check required keys are present
			for _, key := range tt.wantKeys {
				if _, ok := resultMap[key]; !ok {
					t.Errorf("missing expected key %q in result", key)
				}
			}

			// Check absent keys are not present
			for _, key := range tt.wantAbsent {
				if _, ok := resultMap[key]; ok {
					t.Errorf("unexpected key %q found in result", key)
				}
			}

			// Check specific values
			for key, wantVal := range tt.wantValues {
				gotVal, ok := resultMap[key]
				if !ok {
					t.Errorf("missing key %q", key)
					continue
				}

				// Handle time.Time comparison specially
				if wantTime, ok := wantVal.(time.Time); ok {
					// JSON unmarshal produces a string, compare the original time
					resultBytes, _ := json.Marshal(gotVal)
					wantBytes, _ := json.Marshal(wantTime.Format(time.RFC3339Nano))
					if string(resultBytes) != string(wantBytes) {
						t.Errorf("key %q: got %v, want %v", key, gotVal, wantTime)
					}
					continue
				}

				if gotVal != wantVal {
					t.Errorf("key %q: got %v, want %v", key, gotVal, wantVal)
				}
			}
		})
	}
}

// --- Geo coordinates ---

func TestMergeMetadata_IncludesGeoCoordinates(t *testing.T) {
	lat, lon := 48.1173, -1.6778

	merged, err := MergeMetadata(DefaultMetadata{
		SourceIP:   "203.0.113.7",
		GeoCountry: "FR",
		GeoCity:    "Rennes",
		GeoLat:     &lat,
		GeoLon:     &lon,
		Timestamp:  time.Now(),
	}, nil)
	require.NoError(t, err)

	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(merged, &metadata))

	assert.Equal(t, "FR", metadata["_geo_country"])
	assert.Equal(t, "Rennes", metadata["_geo_city"])
	assert.Equal(t, lat, metadata["_geo_lat"])
	assert.Equal(t, lon, metadata["_geo_lon"])
}

func TestMergeMetadata_OmitsGeoCoordinatesWhenAbsent(t *testing.T) {
	merged, err := MergeMetadata(DefaultMetadata{
		SourceIP:  "203.0.113.7",
		Timestamp: time.Now(),
	}, nil)
	require.NoError(t, err)

	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(merged, &metadata))

	assert.NotContains(t, metadata, "_geo_lat")
	assert.NotContains(t, metadata, "_geo_lon")
	assert.NotContains(t, metadata, "_geo_country")
	assert.NotContains(t, metadata, "_geo_city")
}

func TestMergeMetadata_StripsUserGeoKeys(t *testing.T) {
	userMetadata := json.RawMessage(`{
		"_geo_country": "XX",
		"_geo_city": "Spoofville",
		"_geo_lat": 0.0,
		"_geo_lon": 0.0,
		"page": "/home"
	}`)

	merged, err := MergeMetadata(DefaultMetadata{
		SourceIP:  "203.0.113.7",
		Timestamp: time.Now(),
	}, userMetadata)
	require.NoError(t, err)

	var metadata map[string]interface{}
	require.NoError(t, json.Unmarshal(merged, &metadata))

	assert.NotContains(t, metadata, "_geo_country")
	assert.NotContains(t, metadata, "_geo_city")
	assert.NotContains(t, metadata, "_geo_lat")
	assert.NotContains(t, metadata, "_geo_lon")
	assert.Equal(t, "/home", metadata["page"])
}

func TestParseEventCursor(t *testing.T) {
	ts := time.Date(2026, 1, 15, 10, 30, 0, 123456000, time.UTC)
	id := int64(48213)

	tests := []struct {
		name    string
		raw     string
		want    *EventCursor
		wantErr bool
	}{
		{name: "time and id", raw: "2026-01-15T10:30:00.123456Z|48213", want: &EventCursor{Time: ts, ID: &id}},
		{name: "legacy bare timestamp", raw: "2026-01-15T10:30:00.123456Z", want: &EventCursor{Time: ts}},
		{name: "legacy without fraction", raw: "2026-01-15T10:30:00Z", want: &EventCursor{Time: ts.Truncate(time.Second)}},
		{name: "empty id", raw: "2026-01-15T10:30:00Z|", wantErr: true},
		{name: "non numeric id", raw: "2026-01-15T10:30:00Z|abc", wantErr: true},
		{name: "zero id", raw: "2026-01-15T10:30:00Z|0", wantErr: true},
		{name: "negative id", raw: "2026-01-15T10:30:00Z|-4", wantErr: true},
		{name: "bad time", raw: "yesterday|12", wantErr: true},
		{name: "empty time", raw: "|12", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseEventCursor(tt.raw)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.True(t, tt.want.Time.Equal(got.Time))
			assert.Equal(t, tt.want.ID, got.ID)
		})
	}
}

func TestEventCursor_StringRoundTrip(t *testing.T) {
	id := int64(7)
	c := EventCursor{Time: time.Date(2026, 1, 15, 11, 30, 0, 5000, time.FixedZone("x", 3600)), ID: &id}
	assert.Equal(t, "2026-01-15T10:30:00.000005Z|7", c.String())

	parsed, err := ParseEventCursor(c.String())
	require.NoError(t, err)
	assert.True(t, c.Time.Equal(parsed.Time))
	assert.Equal(t, id, *parsed.ID)

	legacy := EventCursor{Time: c.Time}
	assert.Equal(t, "2026-01-15T10:30:00.000005Z", legacy.String())
}
