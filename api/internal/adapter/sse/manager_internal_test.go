package sse

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/config"
)

func newInternalTestManager() *Manager {
	return NewManager(config.SSEConfig{
		MaxClients:        10,
		MaxClientsPerUser: 10,
		ClientBufferSize:  4,
	})
}

// TestManager_UnregisterClient_RemovesEmptyTriggerEntry guards the outer
// trigger map: an empty subscriber set left behind for every trigger that ever
// had a subscriber would accumulate for the life of the process.
func TestManager_UnregisterClient_RemovesEmptyTriggerEntry(t *testing.T) {
	t.Run("drops the entry when the last subscriber leaves", func(t *testing.T) {
		mgr := newInternalTestManager()
		triggerID := uuid.New()
		accountID := uuid.New()

		client := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
		require.NoError(t, mgr.RegisterClient(client))

		mgr.UnregisterClient(client.ID())

		_, ok := mgr.triggers.Load(triggerID)
		assert.False(t, ok, "an empty subscriber set must not stay in the trigger map")
	})

	t.Run("keeps the entry while another subscriber remains", func(t *testing.T) {
		mgr := newInternalTestManager()
		triggerID := uuid.New()
		first, second := uuid.New(), uuid.New()

		leaving := NewClient(&first, []uuid.UUID{triggerID}, 4)
		staying := NewClient(&second, []uuid.UUID{triggerID}, 4)
		require.NoError(t, mgr.RegisterClient(leaving))
		require.NoError(t, mgr.RegisterClient(staying))

		mgr.UnregisterClient(leaving.ID())

		_, ok := mgr.triggers.Load(triggerID)
		assert.True(t, ok, "the trigger entry must survive while a subscriber remains")
		assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))
	})
}
