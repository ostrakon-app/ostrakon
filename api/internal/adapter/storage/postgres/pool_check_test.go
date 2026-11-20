package postgres

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func runCheck(poolMax int, serverMax int, readErr error) string {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	checkPoolSize(context.Background(), log, poolMax, func(context.Context) (int, error) {
		return serverMax, readErr
	})
	return buf.String()
}

func TestCheckPoolSizeWarnsAboveLimit(t *testing.T) {
	assert.Contains(t, runCheck(96, 100, nil), "exceeds the server connection limit")
}

func TestCheckPoolSizeSilentAtLimit(t *testing.T) {
	assert.Empty(t, runCheck(100-reservedConnections, 100, nil))
}

func TestCheckPoolSizeSilentBelowLimit(t *testing.T) {
	assert.Empty(t, runCheck(10, 100, nil))
}

func TestCheckPoolSizeLogsReadError(t *testing.T) {
	out := runCheck(10, 0, errors.New("boom"))
	assert.Contains(t, out, "failed to read postgres max_connections")
	assert.NotContains(t, out, "exceeds")
}
