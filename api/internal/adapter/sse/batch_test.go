package sse

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

func authenticatedEvent(triggerID, accountID uuid.UUID, at time.Time, authType domain.AuthType) *domain.Event {
	return &domain.Event{
		Time:            at,
		TriggerID:       triggerID,
		SourceAccountID: &accountID,
		SourceAuthType:  authType,
	}
}

func publicEvent(triggerID uuid.UUID, at time.Time) *domain.Event {
	return &domain.Event{Time: at, TriggerID: triggerID}
}

func TestBuildBatchBroadcasts_SplitsMixedBatchBySource(t *testing.T) {
	triggerID := uuid.New()
	accountID := uuid.New()
	base := time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)

	t.Run("anon then own then own", func(t *testing.T) {
		messages := buildBatchBroadcasts([]*domain.Event{
			publicEvent(triggerID, base),
			authenticatedEvent(triggerID, accountID, base.Add(time.Second), domain.AuthTypeJWT),
			authenticatedEvent(triggerID, accountID, base.Add(2*time.Second), domain.AuthTypeJWT),
		})

		require.Len(t, messages, 2)

		// Sorted: public first, then authenticated.
		assert.Equal(t, 1, messages[0].EventCount)
		require.NotNil(t, messages[0].Source)
		assert.Equal(t, domain.SourceTypePublic, messages[0].Source.Type)
		assert.Nil(t, messages[0].Source.AccountID)
		assert.Equal(t, base, messages[0].EventTime)

		assert.Equal(t, 2, messages[1].EventCount)
		require.NotNil(t, messages[1].Source)
		assert.Equal(t, domain.SourceTypeAuthenticated, messages[1].Source.Type)
		require.NotNil(t, messages[1].Source.AccountID)
		assert.Equal(t, accountID, *messages[1].Source.AccountID)
		assert.Equal(t, domain.AuthTypeJWT, messages[1].Source.AuthType)
		assert.Equal(t, base.Add(2*time.Second), messages[1].EventTime)
	})

	t.Run("own then anon", func(t *testing.T) {
		messages := buildBatchBroadcasts([]*domain.Event{
			authenticatedEvent(triggerID, accountID, base, domain.AuthTypeJWT),
			publicEvent(triggerID, base.Add(time.Second)),
		})

		require.Len(t, messages, 2)

		assert.Equal(t, 1, messages[0].EventCount)
		require.NotNil(t, messages[0].Source)
		assert.Equal(t, domain.SourceTypePublic, messages[0].Source.Type)
		assert.Equal(t, base.Add(time.Second), messages[0].EventTime)

		assert.Equal(t, 1, messages[1].EventCount)
		require.NotNil(t, messages[1].Source)
		assert.Equal(t, domain.SourceTypeAuthenticated, messages[1].Source.Type)
		require.NotNil(t, messages[1].Source.AccountID)
		assert.Equal(t, accountID, *messages[1].Source.AccountID)
		assert.Equal(t, base, messages[1].EventTime)
	})
}

func TestBuildBatchBroadcasts_KeepsHomogeneousBatchAggregated(t *testing.T) {
	triggerID := uuid.New()
	accountID := uuid.New()
	base := time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)

	t.Run("only our own events", func(t *testing.T) {
		messages := buildBatchBroadcasts([]*domain.Event{
			authenticatedEvent(triggerID, accountID, base, domain.AuthTypeJWT),
			authenticatedEvent(triggerID, accountID, base.Add(time.Second), domain.AuthTypeJWT),
		})

		require.Len(t, messages, 1)
		assert.Equal(t, 2, messages[0].EventCount)
		require.NotNil(t, messages[0].Source)
		assert.Equal(t, domain.SourceTypeAuthenticated, messages[0].Source.Type)
	})

	t.Run("only public events", func(t *testing.T) {
		messages := buildBatchBroadcasts([]*domain.Event{
			publicEvent(triggerID, base),
			publicEvent(triggerID, base.Add(time.Second)),
		})

		require.Len(t, messages, 1)
		assert.Equal(t, 2, messages[0].EventCount)
		require.NotNil(t, messages[0].Source)
		assert.Equal(t, domain.SourceTypePublic, messages[0].Source.Type)
	})
}

func TestBuildBatchBroadcasts_TracksLatestTimePerSource(t *testing.T) {
	triggerID := uuid.New()
	accountID := uuid.New()
	base := time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)

	messages := buildBatchBroadcasts([]*domain.Event{
		authenticatedEvent(triggerID, accountID, base, domain.AuthTypeJWT),
		publicEvent(triggerID, base.Add(time.Second)),
		authenticatedEvent(triggerID, accountID, base.Add(3*time.Second), domain.AuthTypeJWT),
	})

	require.Len(t, messages, 2)

	assert.Equal(t, 2, messages[1].EventCount)
	assert.Equal(t, base.Add(3*time.Second), messages[1].EventTime)

	assert.Equal(t, 1, messages[0].EventCount)
	assert.Equal(t, base.Add(time.Second), messages[0].EventTime)
}

func TestBuildBatchBroadcasts_SplitsDistinctAccountsAndTriggers(t *testing.T) {
	triggerA := uuid.New()
	triggerB := uuid.New()
	accountOne := uuid.New()
	accountTwo := uuid.New()
	base := time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)

	messages := buildBatchBroadcasts([]*domain.Event{
		authenticatedEvent(triggerA, accountOne, base, domain.AuthTypeJWT),
		authenticatedEvent(triggerA, accountTwo, base, domain.AuthTypeJWT),
		publicEvent(triggerB, base),
	})

	require.Len(t, messages, 3)

	byTrigger := make(map[uuid.UUID][]*domain.BatchBroadcastMessage)
	for _, m := range messages {
		byTrigger[m.TriggerID] = append(byTrigger[m.TriggerID], m)
	}

	require.Len(t, byTrigger[triggerA], 2)
	require.Len(t, byTrigger[triggerB], 1)

	accounts := make(map[uuid.UUID]bool)
	for _, m := range byTrigger[triggerA] {
		require.NotNil(t, m.Source)
		require.NotNil(t, m.Source.AccountID)
		accounts[*m.Source.AccountID] = true
		assert.Equal(t, domain.SourceTypeAuthenticated, m.Source.Type)
	}
	assert.True(t, accounts[accountOne])
	assert.True(t, accounts[accountTwo])

	require.NotNil(t, byTrigger[triggerB][0].Source)
	assert.Equal(t, domain.SourceTypePublic, byTrigger[triggerB][0].Source.Type)
}

func TestBuildBatchBroadcasts_KeepsDistinctTabsApart(t *testing.T) {
	triggerID := uuid.New()
	accountID := uuid.New()
	base := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)

	withTab := func(clientID string, at time.Time) *domain.Event {
		e := authenticatedEvent(triggerID, accountID, at, domain.AuthTypeJWT)
		e.SourceClientID = clientID
		return e
	}

	messages := buildBatchBroadcasts([]*domain.Event{
		withTab("tab-aaaaaaaa", base),
		withTab("tab-bbbbbbbb", base.Add(time.Second)),
		withTab("tab-aaaaaaaa", base.Add(2*time.Second)),
		withTab("", base.Add(3*time.Second)),
	})

	require.Len(t, messages, 3)
	counts := map[string]int{}
	for _, m := range messages {
		require.NotNil(t, m.Source)
		counts[m.Source.ClientID] += m.EventCount
	}
	assert.Equal(t, map[string]int{"tab-aaaaaaaa": 2, "tab-bbbbbbbb": 1, "": 1}, counts)
}
