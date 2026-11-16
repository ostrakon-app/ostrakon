package sse

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
)

func received(c *Client) bool {
	select {
	case <-c.messages:
		return true
	case <-time.After(300 * time.Millisecond):
		return false
	}
}

// TestManager_RevokeTriggerAccess covers BEC-176: a trigger that changed owner
// leaves the streams of accounts that lost access, without closing them.
func TestManager_RevokeTriggerAccess(t *testing.T) {
	memberID := uuid.New()
	ownerID := uuid.New()
	tenantID := uuid.New()
	otherTenantID := uuid.New()
	triggerID := uuid.New()
	other := uuid.New()

	// Only the new owner account keeps access, like a personal transfer.
	onlyOwner := func(_ context.Context, accountID, _ uuid.UUID) (bool, error) {
		return accountID == ownerID, nil
	}

	newClient := func(mgr *Manager, accountID uuid.UUID, scope *[2]interface{}) *Client {
		c := NewClient(&accountID, []uuid.UUID{triggerID, other}, 4)
		if scope != nil {
			c.SetOwnerScope(scope[0].(domain.OwnerType), scope[1].(uuid.UUID))
		}
		require.NoError(t, mgr.RegisterClient(c))
		return c
	}

	t.Run("lost access drops the trigger and keeps the stream", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(onlyOwner)
		member := newClient(mgr, memberID, nil)
		owner := newClient(mgr, ownerID, nil)

		assert.Equal(t, 1, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID))

		assert.NotContains(t, member.Triggers(), triggerID)
		assert.Contains(t, member.Triggers(), other, "other triggers stay subscribed")
		assert.Contains(t, owner.Triggers(), triggerID)
		assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID))
		assert.Equal(t, 2, mgr.ClientCount(), "no stream is closed")
		select {
		case <-member.Done():
			t.Fatal("the member's stream must stay open")
		default:
		}

		mgr.Distribute(triggerID, []byte("event"))
		assert.False(t, received(member), "the member must stop receiving the trigger")
		assert.True(t, received(owner), "the owner must keep receiving it")
	})

	t.Run("scoped streams keep it only for the new owner workspace", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(onlyOwner)
		oldTenant := newClient(mgr, memberID, &[2]interface{}{domain.OwnerTypeTenant, tenantID})
		newTenantMember := newClient(mgr, memberID, &[2]interface{}{domain.OwnerTypeTenant, otherTenantID})
		ownerPersonal := newClient(mgr, ownerID, &[2]interface{}{domain.OwnerTypeAccount, ownerID})

		assert.Equal(t, 2, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeTenant, otherTenantID))
		assert.NotContains(t, oldTenant.Triggers(), triggerID)
		assert.Contains(t, newTenantMember.Triggers(), triggerID)
		assert.NotContains(t, ownerPersonal.Triggers(), triggerID)
	})

	t.Run("an account that keeps access through the checker keeps the trigger", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(
			func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil })
		member := newClient(mgr, memberID, nil)

		assert.Equal(t, 0, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeTenant, otherTenantID))
		assert.Contains(t, member.Triggers(), triggerID)
	})

	t.Run("a failed check revokes", func(t *testing.T) {
		mgr := newControlTestManager().WithTriggerAccessChecker(
			func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, errors.New("db down") })
		member := newClient(mgr, memberID, nil)

		assert.Equal(t, 1, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID))
		assert.NotContains(t, member.Triggers(), triggerID)
	})

	t.Run("without a checker only the new owner account keeps it", func(t *testing.T) {
		mgr := newControlTestManager()
		member := newClient(mgr, memberID, nil)
		owner := newClient(mgr, ownerID, nil)

		assert.Equal(t, 1, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID))
		assert.NotContains(t, member.Triggers(), triggerID)
		assert.Contains(t, owner.Triggers(), triggerID)
	})
}

func TestParseRevokeControl(t *testing.T) {
	triggerID := uuid.New()
	ownerID := uuid.New()

	gotTrigger, ownerType, gotOwner, err := parseRevokeControl(
		controlUnsubscribeTriggerFmt + triggerID.String() + ":account:" + ownerID.String())
	require.NoError(t, err)
	assert.Equal(t, triggerID, gotTrigger)
	assert.Equal(t, domain.OwnerTypeAccount, ownerType)
	assert.Equal(t, ownerID, gotOwner)

	for _, channel := range []string{
		controlUnsubscribeTriggerFmt + triggerID.String(),
		controlUnsubscribeTriggerFmt + "nope:account:" + ownerID.String(),
		controlUnsubscribeTriggerFmt + triggerID.String() + ":team:" + ownerID.String(),
		controlUnsubscribeTriggerFmt + triggerID.String() + ":account:nope",
	} {
		_, _, _, err := parseRevokeControl(channel)
		assert.Error(t, err, "channel %q must be rejected", channel)
	}
}

// TestSubscriber_HandleRevokeIgnoresMalformed keeps the rolling-deploy tolerance:
// a malformed revocation changes nothing.
func TestSubscriber_HandleRevokeIgnoresMalformed(t *testing.T) {
	mgr := newControlTestManager()
	sub := NewSubscriber(nil, mgr)
	accountID := uuid.New()
	triggerID := uuid.New()
	client := NewClient(&accountID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgr.RegisterClient(client))

	assert.NotPanics(t, func() {
		sub.handleMessage(&goredis.Message{Channel: controlUnsubscribeTriggerFmt + "nope"})
		sub.handleMessage(&goredis.Message{Channel: controlUnsubscribeTriggerFmt + triggerID.String() + ":x:y"})
	})
	assert.Contains(t, client.Triggers(), triggerID)
}

// TestClusterStreams_RevokeTriggerAccessAcrossInstances is the BEC-170-style
// cross-instance test: instance A applies a transfer, instance B (a separate
// manager reached through Redis) must stop delivering the trigger to the member
// of the old organization while the new owner keeps receiving it.
func TestClusterStreams_RevokeTriggerAccessAcrossInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	cfg := config.SSEConfig{MaxClients: 100, MaxClientsPerUser: 100, ClientBufferSize: 4}
	publisher := NewPublisher(rdb, cfg)
	t.Cleanup(publisher.Shutdown)

	memberID := uuid.New()
	ownerID := uuid.New()
	triggerID := uuid.New()

	mgrA := NewManager(cfg)
	mgrB := NewManager(cfg).WithTriggerAccessChecker(
		func(_ context.Context, accountID, _ uuid.UUID) (bool, error) { return accountID == ownerID, nil })
	sub := NewSubscriber(rdb, mgrB)
	require.NoError(t, sub.Start())
	t.Cleanup(func() { _ = sub.Stop() })

	member := NewClient(&memberID, []uuid.UUID{triggerID}, 4)
	owner := NewClient(&ownerID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgrB.RegisterClient(member))
	require.NoError(t, mgrB.RegisterClient(owner))

	NewClusterStreams(mgrA, publisher).RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID)

	require.Eventually(t, func() bool {
		return mgrB.ClientCountForTrigger(triggerID) == 1
	}, 2*time.Second, 10*time.Millisecond, "instance B must drop the member's subscription")

	mgrB.Distribute(triggerID, []byte("event"))
	assert.False(t, received(member), "the member must not receive the transferred trigger")
	assert.True(t, received(owner), "the new owner must keep receiving it")
	assert.Equal(t, 2, mgrB.ClientCount(), "no stream is closed")
}
