package domain

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrEventIDsNotReady is returned by the events repository when the database
// schema has not reached the migration that makes events.id NOT NULL and
// indexed. Reading id before that point could return NULL ids.
var ErrEventIDsNotReady = errors.New("events.id schema not ready: apply the events id migrations and backfill first")

type Event struct {
	// ID breaks ties between events sharing a timestamp. Assigned by the
	// database (events_id_seq); never exposed by the API, only used to build
	// the pagination cursor.
	ID              int64           `json:"-"`
	Time            time.Time       `json:"time"`
	TriggerID       uuid.UUID       `json:"trigger_id"`
	Metadata        json.RawMessage `json:"metadata"`
	ExpiresAt       time.Time       `json:"expires_at"`
	SourceAccountID *uuid.UUID      `json:"-"` // not persisted, used for SSE broadcast
	SourceAuthType  AuthType        `json:"-"` // not persisted, used for SSE broadcast ("jwt" or "api_key")
	SourceClientID  string          `json:"-"` // not persisted, JWT tab that emitted the event (SSE echo filter)
}

func NewEvent(triggerID uuid.UUID, metadata json.RawMessage, plan PlanTier, sourceAccountID *uuid.UUID, sourceAuthType AuthType) *Event {
	return &Event{
		Time:            time.Now(),
		TriggerID:       triggerID,
		Metadata:        metadata,
		ExpiresAt:       CalculateExpiry(plan),
		SourceAccountID: sourceAccountID,
		SourceAuthType:  sourceAuthType,
	}
}

// DefaultMetadata contains fields automatically injected into events
type DefaultMetadata struct {
	SourceIP   string    `json:"_source_ip,omitempty"`
	UserAgent  string    `json:"_user_agent,omitempty"`
	GeoCountry string    `json:"_geo_country,omitempty"`
	GeoCity    string    `json:"_geo_city,omitempty"`
	GeoLat     *float64  `json:"_geo_lat,omitempty"`
	GeoLon     *float64  `json:"_geo_lon,omitempty"`
	Timestamp  time.Time `json:"_timestamp"`
}

// IsSystemMetadataKey reports whether a metadata key is reserved for server-generated fields.
// Keys starting with "_" (e.g. _source_ip, _user_agent, _geo_*) are internal.
func IsSystemMetadataKey(key string) bool {
	return len(key) > 0 && key[0] == '_'
}

// StripSystemMetadata returns a copy of meta without server-generated ("_"-prefixed) keys.
// Used to sanitize metadata before exposing events to anonymous callers.
func StripSystemMetadata(meta map[string]interface{}) map[string]interface{} {
	stripped := make(map[string]interface{}, len(meta))
	for k, v := range meta {
		if IsSystemMetadataKey(k) {
			continue
		}
		stripped[k] = v
	}
	return stripped
}

// StripSystemMetadataJSON removes server-generated ("_"-prefixed) keys from raw JSON metadata.
// Invalid or non-object JSON is replaced with an empty object so public responses fail closed.
func StripSystemMetadataJSON(raw json.RawMessage) json.RawMessage {
	var meta map[string]interface{}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return json.RawMessage("{}")
	}
	stripped, err := json.Marshal(StripSystemMetadata(meta))
	if err != nil {
		return json.RawMessage("{}")
	}
	return stripped
}

// MergeMetadata combines default metadata with user-provided metadata.
// Keys starting with "_" are reserved for server-generated fields and are
// stripped from user metadata to prevent source attribution spoofing.
func MergeMetadata(defaults DefaultMetadata, userMetadata json.RawMessage) (json.RawMessage, error) {
	// Start with defaults — these always win for reserved "_" keys
	result := make(map[string]interface{})

	result["_source_ip"] = defaults.SourceIP
	result["_user_agent"] = defaults.UserAgent
	result["_timestamp"] = defaults.Timestamp

	if defaults.GeoCountry != "" {
		result["_geo_country"] = defaults.GeoCountry
	}
	if defaults.GeoCity != "" {
		result["_geo_city"] = defaults.GeoCity
	}
	// Coordinates are only meaningful alongside a resolved city. A country-only
	// GeoIP database yields no coordinates, so both pointers stay nil.
	if defaults.GeoLat != nil && defaults.GeoLon != nil {
		result["_geo_lat"] = *defaults.GeoLat
		result["_geo_lon"] = *defaults.GeoLon
	}

	// Parse and merge user metadata, stripping reserved "_" keys
	if len(userMetadata) > 0 {
		var userData map[string]interface{}
		if err := json.Unmarshal(userMetadata, &userData); err != nil {
			return nil, err
		}
		for k, v := range userData {
			// Strip user keys that start with "_" — these are reserved for internal fields
			if IsSystemMetadataKey(k) {
				continue
			}
			result[k] = v
		}
	}

	return json.Marshal(result)
}

// EventCursor is the keyset position of an events page. (Time, ID) is used
// because time alone is not unique and would drop events sharing a timestamp.
// A nil ID is the legacy time-only cursor, accepted for one version: it
// reproduces the old strict time comparison.
type EventCursor struct {
	Time time.Time
	ID   *int64
}

// ParseEventCursor decodes the opaque "<RFC3339Nano>|<id>" cursor produced by
// next_cursor, or the deprecated bare RFC3339 timestamp.
func ParseEventCursor(raw string) (*EventCursor, error) {
	timePart, idPart, hasID := strings.Cut(raw, "|")

	t, err := time.Parse(time.RFC3339Nano, timePart)
	if err != nil {
		return nil, errors.New("malformed cursor")
	}
	if !hasID {
		return &EventCursor{Time: t}, nil
	}

	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("malformed cursor")
	}
	return &EventCursor{Time: t, ID: &id}, nil
}

// String encodes the cursor as sent to clients.
func (c EventCursor) String() string {
	s := c.Time.UTC().Format(time.RFC3339Nano)
	if c.ID != nil {
		s += "|" + strconv.FormatInt(*c.ID, 10)
	}
	return s
}
