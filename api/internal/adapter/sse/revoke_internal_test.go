package sse

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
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

// TestManager_RevokeTriggerAccess_CheckerDeadline pins that every access check of
// a revocation shares one bounded context, not an unbounded one per account.
func TestManager_RevokeTriggerAccess_CheckerDeadline(t *testing.T) {
	triggerID := uuid.New()

	var deadlines []time.Time
	var mu sync.Mutex
	mgr := newControlTestManager().WithTriggerAccessChecker(
		func(ctx context.Context, _, _ uuid.UUID) (bool, error) {
			deadline, ok := ctx.Deadline()
			mu.Lock()
			defer mu.Unlock()
			if !ok {
				deadlines = append(deadlines, time.Time{})
			} else {
				deadlines = append(deadlines, deadline)
			}
			return true, nil
		})

	for i := 0; i < 3; i++ {
		accountID := uuid.New()
		require.NoError(t, mgr.RegisterClient(NewClient(&accountID, []uuid.UUID{triggerID}, 4)))
	}

	start := time.Now()
	mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, uuid.New())

	require.Len(t, deadlines, 3)
	for _, d := range deadlines {
		require.False(t, d.IsZero(), "the checker must receive a context with a deadline")
		assert.WithinDuration(t, start.Add(accessCheckTimeout), d, time.Second)
		assert.Equal(t, deadlines[0], d, "every check must share one deadline")
	}
}

// TestSubscriber_SlowRevokeDoesNotDelayClose pins that a slow access check runs
// off the dispatch loop: a close-tenant queued behind it must still be applied.
func TestSubscriber_SlowRevokeDoesNotDelayClose(t *testing.T) {
	release := make(chan struct{})
	mgr := newControlTestManager().WithTriggerAccessChecker(
		func(ctx context.Context, _, _ uuid.UUID) (bool, error) {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return true, nil
		})
	sub := NewSubscriber(nil, mgr)

	holderID := uuid.New()
	removedID := uuid.New()
	tenantID := uuid.New()
	triggerID := uuid.New()
	holder := NewClient(&holderID, []uuid.UUID{triggerID}, 4)
	removed := NewClient(&removedID, nil, 4)
	require.NoError(t, mgr.RegisterClient(holder))
	require.NoError(t, mgr.RegisterClient(removed))

	done := make(chan struct{})
	go func() {
		sub.handleMessage(&goredis.Message{
			Channel: controlUnsubscribeTriggerFmt + triggerID.String() + ":account:" + uuid.New().String(),
		})
		sub.handleMessage(&goredis.Message{
			Channel: controlCloseTenantFmt + removedID.String() + ":" + tenantID.String(),
		})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a slow revocation blocked the dispatch of the next control message")
	}
	select {
	case <-removed.Done():
	default:
		t.Fatal("the close-tenant behind a slow revocation must be applied")
	}

	close(release)
	sub.wg.Wait()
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

	// A member's stream scoped to an unrelated tenant carries none of this
	// trigger and must come out of the revocation untouched.
	otherTrigger := uuid.New()
	otherTenant := NewClient(&memberID, []uuid.UUID{otherTrigger}, 4)
	otherTenant.SetOwnerScope(domain.OwnerTypeTenant, uuid.New())
	require.NoError(t, mgrB.RegisterClient(otherTenant))

	NewClusterStreams(mgrA, publisher).RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID)

	require.Eventually(t, func() bool {
		return mgrB.ClientCountForTrigger(triggerID) == 1
	}, 2*time.Second, 10*time.Millisecond, "instance B must drop the member's subscription")

	mgrB.Distribute(triggerID, []byte("event"))
	assert.False(t, received(member), "the member must not receive the transferred trigger")
	assert.True(t, received(owner), "the new owner must keep receiving it")
	assert.Equal(t, 3, mgrB.ClientCount(), "no stream is closed")
	assert.Equal(t, []uuid.UUID{otherTrigger}, otherTenant.Triggers(),
		"a stream scoped to another tenant keeps its own triggers")
	assert.Equal(t, 1, mgrB.ClientCountForTrigger(otherTrigger))
}

// TestManager_RevokeTriggerAccess_ClosesAnonymousStreams covers BEC-188: a
// trigger that stops being public loses its anonymous public streams, which the
// access revocation used to leave attached.
func TestManager_RevokeTriggerAccess_ClosesAnonymousStreams(t *testing.T) {
	ownerID := uuid.New()
	triggerID := uuid.New()
	otherTrigger := uuid.New()

	mgr := newControlTestManager().WithTriggerAccessChecker(
		func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil })

	anonymous := NewClient(nil, []uuid.UUID{triggerID}, 4)
	otherAnonymous := NewClient(nil, []uuid.UUID{otherTrigger}, 4)
	owner := NewClient(&ownerID, []uuid.UUID{triggerID}, 4)
	for _, c := range []*Client{anonymous, otherAnonymous, owner} {
		require.NoError(t, mgr.RegisterClient(c))
	}

	assert.Equal(t, 1, mgr.RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID))

	select {
	case <-anonymous.Done():
	default:
		t.Fatal("the anonymous stream of the trigger must be closed")
	}
	assert.Equal(t, 1, mgr.ClientCountForTrigger(triggerID), "only the owner stays on the trigger")
	assert.Equal(t, 2, mgr.ClientCount())
	select {
	case <-otherAnonymous.Done():
		t.Fatal("an anonymous stream of another trigger must stay open")
	default:
	}
	select {
	case <-owner.Done():
		t.Fatal("the owner's stream must stay open")
	default:
	}
}

// TestClusterStreams_RevokeClosesAnonymousStreamsAcrossInstances is the
// BEC-170-style cross-instance check for BEC-188: instance A switches a trigger
// back to private, the anonymous public stream held by instance B must close.
func TestClusterStreams_RevokeClosesAnonymousStreamsAcrossInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	cfg := config.SSEConfig{MaxClients: 100, MaxClientsPerUser: 100, ClientBufferSize: 4}
	publisher := NewPublisher(rdb, cfg)
	t.Cleanup(publisher.Shutdown)

	ownerID := uuid.New()
	triggerID := uuid.New()

	mgrA := NewManager(cfg)
	mgrB := NewManager(cfg).WithTriggerAccessChecker(
		func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil })
	sub := NewSubscriber(rdb, mgrB)
	require.NoError(t, sub.Start())
	t.Cleanup(func() { _ = sub.Stop() })

	anonymous := NewClient(nil, []uuid.UUID{triggerID}, 4)
	owner := NewClient(&ownerID, []uuid.UUID{triggerID}, 4)
	require.NoError(t, mgrB.RegisterClient(anonymous))
	require.NoError(t, mgrB.RegisterClient(owner))

	NewClusterStreams(mgrA, publisher).RevokeTriggerAccess(triggerID, domain.OwnerTypeAccount, ownerID)

	select {
	case <-anonymous.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("instance B must close the anonymous public stream")
	}

	mgrB.Distribute(triggerID, []byte("event"))
	assert.True(t, received(owner), "the owner keeps receiving the trigger")
	// Done() fires when the client is closed, before the manager has
	// unregistered it, so the count settles asynchronously.
	require.Eventually(t, func() bool {
		return mgrB.ClientCount() == 1
	}, 2*time.Second, 10*time.Millisecond, "the closed anonymous stream must be unregistered")
}
