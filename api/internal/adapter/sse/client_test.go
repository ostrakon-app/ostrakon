package sse_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/sse"
)

// TestClient_Close_LeavesMessagesOpen covers the send-on-closed channel bug:
// Close used to close the message channel, so a Send racing with a close
// panicked even inside a select.
func TestClient_Close_LeavesMessagesOpen(t *testing.T) {
	client := sse.NewClient(nil, nil, 4)

	client.Close()

	select {
	case <-client.Done():
	default:
		t.Fatal("Done must be closed by Close")
	}

	assert.NotPanics(t, func() {
		assert.False(t, client.Send([]byte("late-message")), "a closed client must not accept messages")
	})
}

func TestClient_Close_IsIdempotent(t *testing.T) {
	client := sse.NewClient(nil, nil, 4)

	require.NotPanics(t, func() {
		client.Close()
		client.Close()
	})
}
