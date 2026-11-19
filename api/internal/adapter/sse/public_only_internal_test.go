package sse

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

func rawEvent(triggerID, emitter uuid.UUID) []byte {
	data, _ := json.Marshal(domain.BroadcastMessage{
		ID:        "e1",
		Type:      "event",
		TriggerID: triggerID,
		EventTime: time.Now(),
		Metadata:  json.RawMessage(`{"_source_ip":"203.0.113.7","plan":"pro"}`),
		Source:    domain.EventSource{Type: domain.SourceTypeAuthenticated, AccountID: &emitter, AuthType: domain.AuthTypeAPIKey},
	})
	return data
}

func next(t *testing.T, c *Client) string {
	t.Helper()
	select {
	case msg := <-c.messages:
		return string(msg)
	case <-time.After(300 * time.Millisecond):
		t.Fatal("no message")
		return ""
	}
}

// TestManager_Distribute_PublicOnlyClientGetsSanitizedPayload covers BEC-222:
// an authenticated client flagged public-only gets the anonymous payload for
// that trigger, and only for that trigger.
func TestManager_Distribute_PublicOnlyClientGetsSanitizedPayload(t *testing.T) {
	mgr := newControlTestManager()
	publicTrigger, ownTrigger, emitter := uuid.New(), uuid.New(), uuid.New()
	accountID := uuid.New()

	flagged := NewClient(&accountID, []uuid.UUID{publicTrigger, ownTrigger}, 4)
	flagged.SetPublicOnly(publicTrigger, true)
	require.NoError(t, mgr.RegisterClient(flagged))

	mgr.Distribute(publicTrigger, rawEvent(publicTrigger, emitter))
	got := next(t, flagged)
	assert.NotContains(t, got, "_source_ip")
	assert.NotContains(t, got, emitter.String())
	assert.NotContains(t, got, "auth_type")

	mgr.Distribute(ownTrigger, rawEvent(ownTrigger, emitter))
	got = next(t, flagged)
	assert.Contains(t, got, "_source_ip", "the flag is per trigger")
	assert.Contains(t, got, emitter.String())
}

// TestManager_RevokeTriggerAccess_ReevaluatesPublicOnly pins that a rights
// refresh recomputes the public-only flag of the streams that keep the trigger.
func TestManager_RevokeTriggerAccess_ReevaluatesPublicOnly(t *testing.T) {
	triggerID, emitter := uuid.New(), uuid.New()
	accountID := uuid.New()
	keep := func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil }

	newFlagged := func(mgr *Manager, publicOnly bool) *Client {
		c := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
		c.SetPublicOnly(triggerID, publicOnly)
		require.NoError(t, mgr.RegisterClient(c))
		return c
	}

	t.Run("a member who lost the membership becomes public-only", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(keep).
			WithPublicOnlyChecker(func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil })
		c := newFlagged(mgr, false)

		mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeTenant, uuid.New())

		mgr.Distribute(triggerID, rawEvent(triggerID, emitter))
		got := next(t, c)
		assert.NotContains(t, got, "_source_ip")
		assert.NotContains(t, got, emitter.String())
	})

	t.Run("an account that gained rights stops being public-only", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(keep).
			WithPublicOnlyChecker(func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, nil })
		c := newFlagged(mgr, true)

		mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, accountID)

		mgr.Distribute(triggerID, rawEvent(triggerID, emitter))
		assert.Contains(t, next(t, c), "_source_ip")
	})

	t.Run("a failed check keeps the stream sanitized", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(keep).
			WithPublicOnlyChecker(func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, errors.New("db down") })
		c := newFlagged(mgr, false)

		mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeTenant, uuid.New())

		mgr.Distribute(triggerID, rawEvent(triggerID, emitter))
		assert.NotContains(t, next(t, c), "_source_ip")
	})

	t.Run("a revoked stream drops the flag with the trigger", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(
			func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, nil })
		c := newFlagged(mgr, true)

		mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, uuid.New())

		assert.False(t, c.isPublicOnly(triggerID))
		assert.NotContains(t, c.Triggers(), triggerID)
	})

	t.Run("without a public-only checker only the owner keeps the raw payload", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(keep)
		stranger := newFlagged(mgr, false)
		ownerAccount := uuid.New()
		owner := NewClient(&ownerAccount, []uuid.UUID{triggerID}, 4)
		require.NoError(t, mgr.RegisterClient(owner))

		mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerAccount)

		mgr.Distribute(triggerID, rawEvent(triggerID, emitter))
		assert.NotContains(t, next(t, stranger), "_source_ip", "no checker fails closed")
		assert.Contains(t, next(t, owner), "_source_ip")
	})
}
