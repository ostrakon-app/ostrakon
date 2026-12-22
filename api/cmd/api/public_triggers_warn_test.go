package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func TestWarnPublicTriggersDisabled(t *testing.T) {
	run := func(t *testing.T, enabled bool, seed int, countErr error) string {
		t.Helper()
		repo := mock.NewMockTriggerRepository()
		for i := 0; i < seed; i++ {
			require.NoError(t, repo.Create(context.Background(), factory.PublicTrigger(factory.ValidAccount().ID)))
		}
		repo.CountPublicErr = countErr
		var buf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&buf, nil))
		warnPublicTriggersDisabled(context.Background(), log, enabled, repo)
		return buf.String()
	}

	t.Run("disabled with public triggers warns with count and variable", func(t *testing.T) {
		out := run(t, false, 2, nil)
		assert.Contains(t, out, "level=WARN")
		assert.Contains(t, out, "count=2")
		assert.Contains(t, out, "OSTRAKON_PUBLIC_TRIGGERS_ENABLED")
	})
	t.Run("disabled without public triggers is silent", func(t *testing.T) {
		assert.Empty(t, run(t, false, 0, nil))
	})
	// Migration 019 seeds Global Clicker in every database: the admin never made it.
	t.Run("the seeded system trigger is not counted", func(t *testing.T) {
		warn := func(t *testing.T, triggers ...*domain.Trigger) string {
			t.Helper()
			repo := mock.NewMockTriggerRepository()
			for _, trigger := range triggers {
				require.NoError(t, repo.Create(context.Background(), trigger))
			}
			var buf bytes.Buffer
			warnPublicTriggersDisabled(context.Background(), slog.New(slog.NewTextHandler(&buf, nil)), false, repo)
			return buf.String()
		}
		slug := "global-clicker"
		seeded := factory.NewTriggerBuilder().WithAccountID(uuid.Nil).
			WithOwnerType(domain.OwnerTypeSystem).AsPublic().WithAllowPublicEvents(true).Build()
		seeded.Slug = &slug
		mine := factory.PublicTrigger(uuid.New())

		assert.Empty(t, warn(t, seeded))
		assert.Contains(t, warn(t, seeded, mine), "count=1")

		// The same slug on an account trigger is the user's own: counted.
		namesake := factory.PublicTrigger(uuid.New())
		namesake.Slug = &slug
		assert.Contains(t, warn(t, namesake), "count=1")
	})
	t.Run("enabled is silent", func(t *testing.T) {
		assert.Empty(t, run(t, true, 2, nil))
	})
	t.Run("a count error is logged and does not panic", func(t *testing.T) {
		out := run(t, false, 2, errors.New("db down"))
		assert.Contains(t, out, "db down")
		assert.NotContains(t, out, "count=")
	})
}
