package dto_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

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
