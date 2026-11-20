package sse

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/config"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/telemetry"
)

var (
	ErrTooManyClients         = errors.New("too many connected clients")
	ErrTooManyClientsSameUser = errors.New("too many connections for this user")
	ErrManagerShuttingDown    = errors.New("manager is shutting down")
)

// Manager manages SSE client connections and message distribution
type Manager struct {
	clients       sync.Map // clientID -> *Client
	triggers      sync.Map // triggerID -> *sync.Map[clientID]struct{}
	accountCounts sync.Map // accountID -> *atomic.Int32

	// triggersMu serializes the outer trigger map mutations (create, delete of
	// the empty subscriber sets) so a subscription cannot be lost to a
	// concurrent cleanup.
	triggersMu sync.Mutex

	// subscriptionCount counts the client-trigger pairs in triggers, guarded by
	// triggersMu. Only its totals are exported as metrics, never a per-trigger series.
	subscriptionCount int

	// eventInterest counts, per trigger, the per-event clients (?mode=events)
	// on this instance, guarded by triggersMu. It gates the per-event fan-out:
	// nothing is serialized or published for a trigger nobody follows per event.
	eventInterest map[uuid.UUID]int
	// eventInterestChanged is signaled when a trigger gains its first or loses
	// its last per-event client.
	eventInterestChanged chan struct{}

	// accessChecker reports whether an account can still read a trigger's
	// stats. Optional: see RevokeTriggerAccess.
	accessChecker TriggerAccessChecker

	// publicOnlyChecker reports whether an account reads a trigger through its
	// public visibility alone. Optional: see RevokeTriggerAccess.
	publicOnlyChecker PublicOnlyChecker

	config       config.SSEConfig
	totalCount   atomic.Int32
	shuttingDown atomic.Bool
}

// TriggerAccessChecker reports whether the account can read a trigger's stats,
// as the unscoped stream resolves it at connect.
type TriggerAccessChecker func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error)

// PublicOnlyChecker reports whether the account reads the trigger through its
// public visibility alone, as the single-trigger stream resolves it at connect.
type PublicOnlyChecker func(ctx context.Context, accountID, triggerID uuid.UUID) (bool, error)

const (
	// accessCheckTimeout is the one deadline shared by every access check of a
	// revocation, so a slow database bounds the whole revocation and not each
	// account. Checks still pending at the deadline fail closed.
	accessCheckTimeout = 5 * time.Second
	// accessCheckConcurrency caps the concurrent access checks of a revocation.
	accessCheckConcurrency = 8
)

// WithTriggerAccessChecker sets the access checker used by RevokeTriggerAccess
// for unscoped streams.
func (m *Manager) WithTriggerAccessChecker(checker TriggerAccessChecker) *Manager {
	m.accessChecker = checker
	return m
}

// WithPublicOnlyChecker sets the checker RevokeTriggerAccess uses to re-evaluate
// which streams read a trigger through its public visibility alone.
func (m *Manager) WithPublicOnlyChecker(checker PublicOnlyChecker) *Manager {
	m.publicOnlyChecker = checker
	return m
}

// NewManager creates a new SSE manager
func NewManager(cfg config.SSEConfig) *Manager {
	return &Manager{
		config:               cfg,
		eventInterestChanged: make(chan struct{}, 1),
	}
}

// RegisterClient registers a new SSE client
func (m *Manager) RegisterClient(client *Client) error {
	if m.shuttingDown.Load() {
		return ErrManagerShuttingDown
	}

	// Check total client limit using atomic add-then-check with rollback
	newCount := m.totalCount.Add(1)
	if int(newCount) > m.config.MaxClients {
		m.totalCount.Add(-1)
		return ErrTooManyClients
	}

	// Check per-user limit for authenticated clients
	// Uses CAS (compare-and-swap) to prevent race conditions
	if client.AccountID() != nil {
		accountID := client.AccountID().String()
		countPtr, _ := m.accountCounts.LoadOrStore(accountID, &atomic.Int32{})
		count := countPtr.(*atomic.Int32)

		// Atomic check-and-increment to prevent race condition
		for {
			current := count.Load()
			if int(current) >= m.config.MaxClientsPerUser {
				m.totalCount.Add(-1) // rollback global count
				return ErrTooManyClientsSameUser
			}
			if count.CompareAndSwap(current, current+1) {
				break
			}
			// CAS failed, another goroutine modified the value, retry
		}
	}

	// Register the client and subscribe it in one critical section, so a
	// concurrent subscription update sees either both or neither.
	m.triggersMu.Lock()
	m.clients.Store(client.ID(), client)
	telemetry.RecordSSEConnection(1)

	// Subscribe to triggers. A client with no triggers stays subscribed to
	// nothing: an empty list must never fan out to every trigger.
	for _, triggerID := range client.Triggers() {
		m.subscribeToTriggerLocked(client, triggerID)
	}
	m.triggersMu.Unlock()

	slog.Debug("SSE client registered",
		"client_id", client.ID(),
		"account_id", client.AccountID(),
		"trigger_ids", client.Triggers(),
		"trigger_count", len(client.Triggers()),
		"total_clients", m.totalCount.Load(),
	)

	return nil
}

// UnregisterClient removes an SSE client
func (m *Manager) UnregisterClient(clientID string) {
	// Held across the removal and the unsubscription so a concurrent
	// subscription update cannot leave an entry behind for a gone client.
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	clientVal, ok := m.clients.LoadAndDelete(clientID)
	if !ok {
		return
	}

	client := clientVal.(*Client)
	m.totalCount.Add(-1)
	// Only reached for a client that was registered: an unknown or already
	// removed id returned above, so the gauge cannot drift.
	telemetry.RecordSSEConnection(-1)

	// Decrement account count
	if client.AccountID() != nil {
		accountID := client.AccountID().String()
		if countPtr, ok := m.accountCounts.Load(accountID); ok {
			count := countPtr.(*atomic.Int32)
			if count.Add(-1) <= 0 {
				m.accountCounts.Delete(accountID)
			}
		}
	}

	// Unsubscribe from triggers
	for _, triggerID := range client.Triggers() {
		m.unsubscribeFromTriggerLocked(client, triggerID)
	}

	slog.Debug("SSE client unregistered",
		"client_id", clientID,
		"total_clients", m.totalCount.Load(),
	)
}

// CloseAccountStreams closes every stream owned by the account and unregisters
// it, returning how many were closed. Used when the account's credentials are
// revoked: a deleted account must not keep receiving shared-tenant events.
func (m *Manager) CloseAccountStreams(accountID uuid.UUID) int {
	var owned []*Client
	m.clients.Range(func(_, clientVal interface{}) bool {
		client := clientVal.(*Client)
		if client.AccountID() != nil && *client.AccountID() == accountID {
			owned = append(owned, client)
		}
		return true
	})

	for _, client := range owned {
		client.Close()
		// The stream loop also unregisters on exit; UnregisterClient is
		// idempotent, so doing it here makes the removal immediate.
		m.UnregisterClient(client.ID())
	}

	return len(owned)
}

// CloseTenantStreams closes every stream owned by the account that must stop
// receiving the tenant's events, unregistering them and returning how many were
// closed. Used when an account's membership in a tenant ends (removed or left).
//
// Two kinds of streams are closed: the streams scoped to the tenant, and the
// account's unscoped streams. An unscoped stream resolves its subscription set
// at connect, so it still holds the tenant's triggers and would keep receiving
// them until it reconnects. Closing it makes the client reconnect and re-resolve
// the accessible set, which no longer includes the tenant's triggers. Scoped
// streams constrained to another workspace (personal or another tenant) carry no
// trigger from this tenant and are left untouched.
func (m *Manager) CloseTenantStreams(accountID, tenantID uuid.UUID) int {
	var owned []*Client
	m.clients.Range(func(_, clientVal interface{}) bool {
		client := clientVal.(*Client)
		if client.AccountID() == nil || *client.AccountID() != accountID {
			return true
		}
		if ownerType, ownerID, scoped := client.OwnerScope(); scoped &&
			(ownerType != domain.OwnerTypeTenant || ownerID != tenantID) {
			return true
		}
		owned = append(owned, client)
		return true
	})

	for _, client := range owned {
		client.Close()
		m.UnregisterClient(client.ID())
	}

	return len(owned)
}

// RefreshClientSubscriptions replaces a client's trigger subscriptions with the
// given set and updates the trigger map. Returns false when the client is no
// longer registered, so a caller that resolved the set before a disconnect does
// not resurrect a subscription.
func (m *Manager) RefreshClientSubscriptions(clientID string, triggers []uuid.UUID) bool {
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	clientVal, ok := m.clients.Load(clientID)
	if !ok {
		return false
	}
	client := clientVal.(*Client)

	previous := client.setTriggers(triggers)
	current := make(map[uuid.UUID]struct{}, len(triggers))
	for _, triggerID := range triggers {
		current[triggerID] = struct{}{}
	}

	for _, triggerID := range previous {
		if _, ok := current[triggerID]; !ok {
			m.unsubscribeFromTriggerLocked(client, triggerID)
		}
	}
	for _, triggerID := range triggers {
		m.subscribeToTriggerLocked(client, triggerID)
	}

	return true
}

// SubscribeAccountToTrigger subscribes every stream owned by the account to the
// trigger and returns how many streams were updated. A trigger created while
// the account is connected must reach the open streams, which resolved their
// subscriptions at connect and would otherwise stay silent for it.
//
// Scoped streams are updated only when the trigger's owner matches the
// workspace they are constrained to: an account-level push without this check
// would leak a trigger from another workspace into a scoped stream.
func (m *Manager) SubscribeAccountToTrigger(accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	updated := 0
	m.clients.Range(func(_, clientVal interface{}) bool {
		client := clientVal.(*Client)
		if client.AccountID() == nil || *client.AccountID() != accountID {
			return true
		}
		if clientOwnerType, clientOwnerID, scoped := client.OwnerScope(); scoped &&
			(clientOwnerType != ownerType || clientOwnerID != ownerID) {
			return true
		}

		client.addTrigger(triggerID)
		m.subscribeToTriggerLocked(client, triggerID)
		updated++
		return true
	})

	return updated
}

// UnsubscribeAccountFromTrigger removes the trigger from every stream owned by
// the account and returns how many streams were updated.
//
// Scoped streams are skipped: a stale subscription to a deleted trigger is
// harmless because nothing is distributed for it anymore.
func (m *Manager) UnsubscribeAccountFromTrigger(accountID, triggerID uuid.UUID) int {
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	updated := 0
	m.clients.Range(func(_, clientVal interface{}) bool {
		client := clientVal.(*Client)
		if client.AccountID() == nil || *client.AccountID() != accountID {
			return true
		}
		if _, _, scoped := client.OwnerScope(); scoped {
			return true
		}

		client.removeTrigger(triggerID)
		m.unsubscribeFromTriggerLocked(client, triggerID)
		updated++
		return true
	})

	return updated
}

// RevokeTriggerAccess removes a trigger that changed owner from the streams
// whose account no longer has access to it, without closing them, and returns
// how many streams were updated. Closing would disconnect members who keep
// every other trigger.
//
// Scoped streams keep the trigger only when constrained to the new owner's
// workspace. Unscoped streams keep it when the account can still read the
// trigger's stats, which covers the new owner, members of the new tenant and
// accounts holding a direct grant. Without an access checker, an unscoped stream
// keeps it only for the new owner account. A failed check drops the
// subscription: leaking events is worse than a missed one that reappears on
// reconnect.
//
// Anonymous (public stream) clients are closed: a public stream follows a single
// public trigger, and every caller revokes a trigger that is no longer public
// (transferred, or switched back to private), so the stream has nothing left to
// receive and must not keep the old audience attached.
//
// The trigger is never pushed to the new owner's other streams: a personal-scoped
// stream of the new owner picks it up on its next connect.
//
// Decisions are taken outside triggersMu and applied under it, so two races
// remain. A concurrent SubscribeAccountToTrigger for the same trigger can be
// overwritten by the removal (a missed event, until reconnect). A stream that
// registers after the holders snapshot keeps the old trigger until it reconnects
// (a leak, bounded by the connection lifetime). Both need a transfer racing a
// connect, and the ownership change is already committed when they resolve.
//
// The call blocks up to accessCheckTimeout: callers on a request or dispatch path
// run it in the background.
func (m *Manager) RevokeTriggerAccess(triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) int {
	var holders []*Client
	if subscribers, ok := m.triggers.Load(triggerID); ok {
		subscribers.(*sync.Map).Range(func(clientID, _ interface{}) bool {
			if clientVal, ok := m.clients.Load(clientID); ok {
				holders = append(holders, clientVal.(*Client))
			}
			return true
		})
	}

	updated := 0
	for _, client := range holders {
		if client.AccountID() != nil {
			continue
		}
		client.Close()
		// The stream loop also unregisters on exit; UnregisterClient is
		// idempotent, so doing it here makes the removal immediate.
		m.UnregisterClient(client.ID())
		updated++
	}

	// Access is resolved outside the lock (it may hit the database), once per
	// account, concurrently and under a single deadline.
	var accounts []uuid.UUID
	seen := make(map[uuid.UUID]struct{})
	for _, client := range holders {
		if client.AccountID() == nil {
			continue
		}
		if _, _, scoped := client.OwnerScope(); scoped {
			continue
		}
		if _, ok := seen[*client.AccountID()]; !ok {
			seen[*client.AccountID()] = struct{}{}
			accounts = append(accounts, *client.AccountID())
		}
	}
	allowed := m.checkAccounts(accounts, triggerID, ownerType, ownerID)

	var revoked []*Client
	for _, client := range holders {
		if client.AccountID() == nil {
			continue
		}

		if clientOwnerType, clientOwnerID, scoped := client.OwnerScope(); scoped {
			if clientOwnerType != ownerType || clientOwnerID != ownerID {
				revoked = append(revoked, client)
			}
			continue
		}

		if !allowed[*client.AccountID()] {
			revoked = append(revoked, client)
		}
	}

	// The streams that keep the trigger may have changed kind: a member who left
	// a tenant of a public trigger now reads it through its visibility alone, a
	// new owner or grantee no longer does. Re-evaluate the flag, per account.
	m.refreshPublicOnly(holders, allowed, triggerID, ownerType, ownerID)

	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	for _, client := range revoked {
		// A client that disconnected meanwhile was already unsubscribed.
		if _, ok := m.clients.Load(client.ID()); !ok {
			continue
		}
		client.removeTrigger(triggerID)
		m.unsubscribeFromTriggerLocked(client, triggerID)
		updated++
	}

	return updated
}

// refreshPublicOnly re-evaluates, for the unscoped streams of accounts that kept
// the trigger, whether they read it through its public visibility alone. A failed
// or timed-out check marks the stream public-only: it then gets the sanitized
// payload, the safe side. Without a checker it fails closed the same way: only
// the trigger's owner account keeps the raw payload.
func (m *Manager) refreshPublicOnly(holders []*Client, allowed map[uuid.UUID]bool, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) {
	var accounts []uuid.UUID
	seen := make(map[uuid.UUID]struct{})
	for _, client := range holders {
		if client.AccountID() == nil || !allowed[*client.AccountID()] {
			continue
		}
		if _, _, scoped := client.OwnerScope(); scoped {
			continue
		}
		if _, ok := seen[*client.AccountID()]; !ok {
			seen[*client.AccountID()] = struct{}{}
			accounts = append(accounts, *client.AccountID())
		}
	}

	var publicOnly map[uuid.UUID]bool
	if m.publicOnlyChecker == nil {
		publicOnly = make(map[uuid.UUID]bool, len(accounts))
		for _, accountID := range accounts {
			publicOnly[accountID] = !(ownerType == domain.OwnerTypeAccount && ownerID == accountID)
		}
	} else {
		publicOnly = m.runAccountChecks(accounts, true, func(ctx context.Context, accountID uuid.UUID) (bool, error) {
			return m.publicOnlyChecker(ctx, accountID, triggerID)
		})
	}

	for _, client := range holders {
		if client.AccountID() == nil {
			continue
		}
		if _, _, scoped := client.OwnerScope(); scoped {
			continue
		}
		if value, ok := publicOnly[*client.AccountID()]; ok {
			client.SetPublicOnly(triggerID, value)
		}
	}
}

// checkAccounts decides which accounts' unscoped streams keep a trigger after an
// owner change. Checks run concurrently, capped by accessCheckConcurrency, under
// one shared deadline. A failed or timed-out check is a denial.
func (m *Manager) checkAccounts(accounts []uuid.UUID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) map[uuid.UUID]bool {
	allowed := make(map[uuid.UUID]bool, len(accounts))

	if m.accessChecker == nil {
		for _, accountID := range accounts {
			allowed[accountID] = ownerType == domain.OwnerTypeAccount && ownerID == accountID
		}
		return allowed
	}

	return m.runAccountChecks(accounts, false, func(ctx context.Context, accountID uuid.UUID) (bool, error) {
		return m.accessChecker(ctx, accountID, triggerID)
	})
}

// runAccountChecks runs check for every account concurrently, capped by
// accessCheckConcurrency, under one shared accessCheckTimeout deadline. An
// account whose check fails or does not run before the deadline gets failValue.
func (m *Manager) runAccountChecks(accounts []uuid.UUID, failValue bool, check func(ctx context.Context, accountID uuid.UUID) (bool, error)) map[uuid.UUID]bool {
	results := make(map[uuid.UUID]bool, len(accounts))
	for _, accountID := range accounts {
		results[accountID] = failValue
	}

	ctx, cancel := context.WithTimeout(context.Background(), accessCheckTimeout)
	defer cancel()

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, accessCheckConcurrency)
	)
	for _, accountID := range accounts {
		wg.Add(1)
		go func(accountID uuid.UUID) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			ok, err := check(ctx, accountID)
			if err != nil {
				slog.Warn("failed to check trigger access, failing closed",
					"account_id", accountID, "error", err)
				return
			}

			mu.Lock()
			results[accountID] = ok
			mu.Unlock()
		}(accountID)
	}
	wg.Wait()

	return results
}

// subscribeToTriggerLocked adds a client to a trigger's subscriber list. The
// caller must hold triggersMu.
func (m *Manager) subscribeToTriggerLocked(client *Client, triggerID uuid.UUID) {
	subscribers, _ := m.triggers.LoadOrStore(triggerID, &sync.Map{})
	if _, loaded := subscribers.(*sync.Map).Swap(client.ID(), struct{}{}); !loaded {
		m.subscriptionCount++
		if client.EventMode() {
			m.addEventInterestLocked(triggerID)
		}
	}
	m.recordSubscriptionsLocked()
}

// addEventInterestLocked counts a per-event client on the trigger and signals
// the first one. The caller must hold triggersMu.
func (m *Manager) addEventInterestLocked(triggerID uuid.UUID) {
	if m.eventInterest == nil {
		m.eventInterest = make(map[uuid.UUID]int)
	}
	m.eventInterest[triggerID]++
	if m.eventInterest[triggerID] == 1 {
		m.signalEventInterest()
	}
}

// removeEventInterestLocked is the counterpart of addEventInterestLocked and
// signals the last one. The caller must hold triggersMu.
func (m *Manager) removeEventInterestLocked(triggerID uuid.UUID) {
	m.eventInterest[triggerID]--
	if m.eventInterest[triggerID] <= 0 {
		delete(m.eventInterest, triggerID)
		m.signalEventInterest()
	}
}

func (m *Manager) signalEventInterest() {
	select {
	case m.eventInterestChanged <- struct{}{}:
	default: // a signal is already pending: the reader re-reads the whole set
	}
}

// EventInterestChanged signals, coalesced, that the set of triggers with a
// per-event client changed. Read the set with EventInterestTriggers.
func (m *Manager) EventInterestChanged() <-chan struct{} {
	return m.eventInterestChanged
}

// EventInterestTriggers returns the triggers that have at least one per-event
// client on this instance.
func (m *Manager) EventInterestTriggers() []uuid.UUID {
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	ids := make([]uuid.UUID, 0, len(m.eventInterest))
	for id := range m.eventInterest {
		ids = append(ids, id)
	}
	return ids
}

// HasEventSubscribers reports whether a per-event client of this instance
// follows the trigger.
func (m *Manager) HasEventSubscribers(triggerID uuid.UUID) bool {
	m.triggersMu.Lock()
	defer m.triggersMu.Unlock()

	return m.eventInterest[triggerID] > 0
}

// recordSubscriptionsLocked publishes the label-free subscription totals. The
// caller must hold triggersMu.
func (m *Manager) recordSubscriptionsLocked() {
	triggers := 0
	m.triggers.Range(func(_, _ interface{}) bool {
		triggers++
		return true
	})
	telemetry.RecordSSESubscriptions(m.subscriptionCount, triggers)
}

// unsubscribeFromTriggerLocked removes a client from a trigger's subscriber
// list and drops the outer entry once it is empty: an empty sync.Map left
// behind for every deleted trigger would accumulate forever. The caller must
// hold triggersMu.
func (m *Manager) unsubscribeFromTriggerLocked(client *Client, triggerID uuid.UUID) {
	val, ok := m.triggers.Load(triggerID)
	if !ok {
		return
	}

	subscribers := val.(*sync.Map)
	if _, loaded := subscribers.LoadAndDelete(client.ID()); loaded {
		m.subscriptionCount--
		if client.EventMode() {
			m.removeEventInterestLocked(triggerID)
		}
	}

	empty := true
	subscribers.Range(func(_, _ interface{}) bool {
		empty = false
		return false
	})
	if empty {
		m.triggers.Delete(triggerID)
	}
	m.recordSubscriptionsLocked()
}

// Distribute sends a message to all clients subscribed to the given trigger.
// Only explicit subscribers of that trigger receive it: there is no wildcard
// subscription, so an account with no triggers receives nothing.
// Anonymous (public) clients receive a sanitized copy without server-generated
// metadata (_source_ip, _user_agent, _geo_*) and no emitter identity, and so do
// authenticated clients that read the trigger through its public visibility alone.
//
// Per-event clients (?mode=events) are skipped: they only receive DistributeEvent.
func (m *Manager) Distribute(triggerID uuid.UUID, message []byte) {
	m.distribute(triggerID, message, false)
}

// DistributeEvent sends a per-event message to the per-event clients subscribed
// to the trigger, under the same access rules as Distribute: anonymous and
// public-only readers get the sanitized copy. Each client applies its own rate
// cap.
func (m *Manager) DistributeEvent(triggerID uuid.UUID, message []byte) {
	m.distribute(triggerID, message, true)
}

func (m *Manager) distribute(triggerID uuid.UUID, message []byte, eventMode bool) {
	sent := 0
	dropped := 0

	// Sanitize lazily: only computed when at least one anonymous client is subscribed
	var publicMessage []byte
	publicMessageReady := false
	sanitizedForPublic := func() []byte {
		if !publicMessageReady {
			publicMessage = sanitizePublicBroadcast(message)
			publicMessageReady = true
		}
		return publicMessage
	}

	// Send to clients subscribed to this specific trigger
	if subscribers, ok := m.triggers.Load(triggerID); ok {
		s, d := m.distributeTo(triggerID, subscribers.(*sync.Map), message, sanitizedForPublic, eventMode)
		sent += s
		dropped += d
	}

	slog.Debug("SSE distribute completed",
		"trigger_id", triggerID,
		"sent", sent,
		"dropped", dropped,
		"total_clients", m.totalCount.Load(),
	)
}

// distributeTo sends message to every subscriber in the set, using the sanitized
// payload for anonymous clients and for clients that read the trigger through its
// public visibility alone. A nil sanitized payload drops the message for
// anonymous clients instead of falling back to the raw one.
func (m *Manager) distributeTo(triggerID uuid.UUID, subscribers *sync.Map, message []byte, sanitizedForPublic func() []byte, eventMode bool) (sent, dropped int) {
	subscribers.Range(func(clientID, _ interface{}) bool {
		clientVal, ok := m.clients.Load(clientID)
		if !ok {
			return true
		}
		client := clientVal.(*Client)
		if client.EventMode() != eventMode {
			return true
		}

		payload := message
		if client.AccountID() == nil || client.isPublicOnly(triggerID) {
			payload = sanitizedForPublic()
			if payload == nil {
				dropped++
				return true
			}
		}

		send := client.Send
		if eventMode {
			send = client.SendEvent
		}
		if send(payload) {
			sent++
		} else {
			dropped++
		}
		return true
	})
	return sent, dropped
}

// Broadcast message types, as produced by domain.NewBroadcastMessage and
// domain.NewBatchBroadcastMessage.
const (
	broadcastTypeEvent      = "event"
	broadcastTypeBatchEvent = "batch_event"
)

// sanitizePublicBroadcast removes server-generated metadata keys and every
// attribution field from a serialized broadcast message. The source is reduced
// to a plain public source: no account ID, no auth type, no authenticated/public
// distinction. Returns nil when the payload cannot be sanitized or has an unknown
// shape, so callers never fall back to the raw message for anonymous clients.
func sanitizePublicBroadcast(message []byte) []byte {
	var envelope struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(message, &envelope); err != nil {
		return nil
	}

	switch envelope.Type {
	case broadcastTypeEvent:
		var msg domain.BroadcastMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			return nil
		}
		msg.Metadata = domain.StripSystemMetadataJSON(msg.Metadata)
		// Anonymous clients must never learn who triggered an event: drop the
		// account ID, the auth type, and the authenticated/public distinction.
		msg.Source = domain.EventSource{Type: domain.SourceTypePublic}

		sanitized, err := json.Marshal(&msg)
		if err != nil {
			return nil
		}
		return sanitized

	case broadcastTypeBatchEvent:
		// Aggregated batch notifications carry no metadata, but their source
		// still identifies the triggering account
		var msg domain.BatchBroadcastMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			return nil
		}
		if msg.Source != nil {
			msg.Source = &domain.EventSource{Type: domain.SourceTypePublic}
		}

		sanitized, err := json.Marshal(&msg)
		if err != nil {
			return nil
		}
		return sanitized

	default:
		// Unknown shape: never forward it to anonymous clients
		return nil
	}
}

// ClientCount returns the total number of connected clients
func (m *Manager) ClientCount() int {
	return int(m.totalCount.Load())
}

// ClientCountForTrigger returns the number of clients subscribed to a trigger
func (m *Manager) ClientCountForTrigger(triggerID uuid.UUID) int {
	count := 0
	if subscribers, ok := m.triggers.Load(triggerID); ok {
		subscribers.(*sync.Map).Range(func(_, _ interface{}) bool {
			count++
			return true
		})
	}
	return count
}

// GetClient returns a client by ID
func (m *Manager) GetClient(clientID string) (*Client, bool) {
	if clientVal, ok := m.clients.Load(clientID); ok {
		return clientVal.(*Client), true
	}
	return nil, false
}

// Shutdown gracefully shuts down the manager
func (m *Manager) Shutdown(ctx context.Context) error {
	m.shuttingDown.Store(true)

	// Close all client connections
	m.clients.Range(func(clientID, clientVal interface{}) bool {
		client := clientVal.(*Client)
		client.Close()
		return true
	})

	slog.Info("SSE manager shut down", "clients_closed", m.totalCount.Load())

	// Reset state for potential reuse
	m.totalCount.Store(0)
	m.shuttingDown.Store(false)

	return nil
}

// Config returns the manager configuration
func (m *Manager) Config() config.SSEConfig {
	return m.config
}
