package sse_test

import (
	"context"
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// wireKeys returns the sorted top-level keys of a JSON payload.
func wireKeys(t *testing.T, payload []byte) []string {
	t.Helper()
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(payload, &fields))
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func receive(t *testing.T, c *sse.Client) []byte {
	t.Helper()
	select {
	case msg := <-c.Messages():
		return msg
	default:
		t.Fatal("client received no message")
		return nil
	}
}

// The ingest path publishes aggregated batches. The bytes a client gets are the
// wire format documented in the events guide (https://docs.ostrakon.dev/guides/events/):
// pin the exact field set so a rename or an added "timestamp"/"data" shows up here.
func TestWireFormat_BatchEvent(t *testing.T) {
	mgr := newTestManager()
	pub := sse.NewLocalPublisher(mgr)
	triggerID := uuid.New()
	accountID := uuid.New()
	at := time.Date(2026, 11, 19, 10, 30, 0, 0, time.UTC)

	owner := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	public := sse.NewClient(nil, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(owner))
	require.NoError(t, mgr.RegisterClient(public))

	require.NoError(t, pub.PublishBatchAggregated(context.Background(), []*domain.Event{{
		Time:            at,
		TriggerID:       triggerID,
		SourceAccountID: &accountID,
		SourceAuthType:  domain.AuthTypeAPIKey,
	}}))

	payload := receive(t, owner)
	assert.Equal(t, []string{"event_count", "event_time", "id", "source", "trigger_id", "type"}, wireKeys(t, payload))

	var msg struct {
		Type       string    `json:"type"`
		TriggerID  string    `json:"trigger_id"`
		EventCount int       `json:"event_count"`
		EventTime  time.Time `json:"event_time"`
		Source     struct {
			Type     string `json:"type"`
			Account  string `json:"account_id"`
			AuthType string `json:"auth_type"`
		} `json:"source"`
	}
	require.NoError(t, json.Unmarshal(payload, &msg))
	assert.Equal(t, "batch_event", msg.Type)
	assert.Equal(t, triggerID.String(), msg.TriggerID)
	assert.Equal(t, 1, msg.EventCount)
	assert.True(t, at.Equal(msg.EventTime))
	assert.Equal(t, "authenticated", msg.Source.Type)
	assert.Equal(t, accountID.String(), msg.Source.Account)
	assert.Equal(t, "api_key", msg.Source.AuthType)

	// The public stream gets the same field set, with an anonymised source.
	publicPayload := receive(t, public)
	assert.Equal(t, []string{"event_count", "event_time", "id", "source", "trigger_id", "type"}, wireKeys(t, publicPayload))
}

func TestWireFormat_Event(t *testing.T) {
	mgr := newTestManager()
	pub := sse.NewLocalPublisher(mgr)
	triggerID := uuid.New()
	accountID := uuid.New()

	owner := sse.NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(owner))

	require.NoError(t, pub.PublishEvent(context.Background(), &domain.Event{
		Time:            time.Now(),
		TriggerID:       triggerID,
		Metadata:        json.RawMessage(`{"page":"/home"}`),
		SourceAccountID: &accountID,
		SourceAuthType:  domain.AuthTypeJWT,
	}))

	payload := receive(t, owner)
	assert.Equal(t, []string{"event_time", "id", "metadata", "source", "trigger_id", "type"}, wireKeys(t, payload))
}
