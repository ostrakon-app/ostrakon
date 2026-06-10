package sse

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/config"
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

	config       config.SSEConfig
	totalCount   atomic.Int32
	shuttingDown atomic.Bool
}

// NewManager creates a new SSE manager
func NewManager(cfg config.SSEConfig) *Manager {
	return &Manager{
		config: cfg,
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

	// Register the client
	m.clients.Store(client.ID(), client)

	// Subscribe to triggers
	for _, triggerID := range client.Triggers() {
		m.subscribeToTrigger(client.ID(), triggerID)
	}

	// If client subscribes to all triggers (empty list), mark it
	if client.IsSubscribedToAll() {
		m.subscribeToTrigger(client.ID(), uuid.Nil) // uuid.Nil = "all triggers"
	}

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
	clientVal, ok := m.clients.LoadAndDelete(clientID)
	if !ok {
		return
	}

	client := clientVal.(*Client)
	m.totalCount.Add(-1)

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
		m.unsubscribeFromTrigger(clientID, triggerID)
	}

	// Remove from "all triggers" subscription
	if client.IsSubscribedToAll() {
		m.unsubscribeFromTrigger(clientID, uuid.Nil)
	}

	slog.Debug("SSE client unregistered",
		"client_id", clientID,
		"total_clients", m.totalCount.Load(),
	)
}

// subscribeToTrigger adds a client to a trigger's subscriber list
func (m *Manager) subscribeToTrigger(clientID string, triggerID uuid.UUID) {
	subscribers, _ := m.triggers.LoadOrStore(triggerID, &sync.Map{})
	subscribers.(*sync.Map).Store(clientID, struct{}{})
}

// unsubscribeFromTrigger removes a client from a trigger's subscriber list
func (m *Manager) unsubscribeFromTrigger(clientID string, triggerID uuid.UUID) {
	if subscribers, ok := m.triggers.Load(triggerID); ok {
		subscribers.(*sync.Map).Delete(clientID)
	}
}

// Distribute sends a message to all clients subscribed to the given trigger
func (m *Manager) Distribute(triggerID uuid.UUID, message []byte) {
	sent := 0
	dropped := 0

	// Send to clients subscribed to this specific trigger
	if subscribers, ok := m.triggers.Load(triggerID); ok {
		subscribers.(*sync.Map).Range(func(clientID, _ interface{}) bool {
			if clientVal, ok := m.clients.Load(clientID); ok {
				client := clientVal.(*Client)
				if client.Send(message) {
					sent++
				} else {
					dropped++
				}
			}
			return true
		})
	}

	// Send to clients subscribed to all triggers (uuid.Nil)
	if subscribers, ok := m.triggers.Load(uuid.Nil); ok {
		subscribers.(*sync.Map).Range(func(clientID, _ interface{}) bool {
			if clientVal, ok := m.clients.Load(clientID); ok {
				client := clientVal.(*Client)
				if client.Send(message) {
					sent++
				} else {
					dropped++
				}
			}
			return true
		})
	}

	slog.Debug("SSE distribute completed",
		"trigger_id", triggerID,
		"sent", sent,
		"dropped", dropped,
		"total_clients", m.totalCount.Load(),
	)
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
