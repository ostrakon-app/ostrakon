package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	Time            time.Time       `json:"time"`
	TriggerID       uuid.UUID       `json:"trigger_id"`
	Metadata        json.RawMessage `json:"metadata"`
	ExpiresAt       time.Time       `json:"expires_at"`
	SourceAccountID *uuid.UUID      `json:"-"` // not persisted, used for SSE broadcast
	SourceAuthType  AuthType        `json:"-"` // not persisted, used for SSE broadcast ("jwt" or "api_key")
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
	Timestamp  time.Time `json:"_timestamp"`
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

	// Parse and merge user metadata, stripping reserved "_" keys
	if len(userMetadata) > 0 {
		var userData map[string]interface{}
		if err := json.Unmarshal(userMetadata, &userData); err != nil {
			return nil, err
		}
		for k, v := range userData {
			// Strip user keys that start with "_" — these are reserved for internal fields
			if len(k) > 0 && k[0] == '_' {
				continue
			}
			result[k] = v
		}
	}

	return json.Marshal(result)
}
