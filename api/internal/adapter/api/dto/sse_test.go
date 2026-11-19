package dto_test

import (
	"encoding/json"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
)

func TestNewSSEConnectedEvent_EmptyTriggersReportsNoSubscriptions(t *testing.T) {
	event := dto.NewSSEConnectedEvent("client-1", nil)

	assert.Empty(t, event.Subscriptions)
	assert.NotContains(t, event.Subscriptions, "*")
}

func TestNewSSEConnectedEvent_ListsSubscribedTriggers(t *testing.T) {
	triggerID := uuid.New()

	event := dto.NewSSEConnectedEvent("client-1", []uuid.UUID{triggerID})

	assert.Equal(t, []string{triggerID.String()}, event.Subscriptions)
}

func wireKeys(t *testing.T, v any) []string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestSSEConnectedAndHeartbeat_WireFields(t *testing.T) {
	assert.Equal(t, []string{"client_id", "subscriptions", "type"}, wireKeys(t, dto.NewSSEConnectedEvent("c", nil)))
	assert.Equal(t, []string{"timestamp", "type"}, wireKeys(t, dto.NewSSEHeartbeatEvent()))
}
