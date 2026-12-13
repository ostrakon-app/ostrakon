package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func setupLoginEventService() (*LoginEventService, *mock.MockLoginEventRepository) {
	repo := mock.NewMockLoginEventRepository()
	return NewLoginEventService(repo), repo
}

func TestLoginEventService_Record(t *testing.T) {
	t.Run("stores the event with client info", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		account := factory.ValidAccount()
		client := domain.ClientInfo{IP: "203.0.113.7", UserAgent: "Firefox/133.0"}

		require.NoError(t, svc.Record(context.Background(), account.ID, domain.LoginEventLogin, true, client))

		events, err := repo.ListByAccountID(context.Background(), account.ID, 10, nil)
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, domain.LoginEventLogin, events[0].EventType)
		assert.True(t, events[0].Success)
		assert.Equal(t, "203.0.113.7", events[0].IP)
		assert.Equal(t, "Firefox/133.0", events[0].UserAgent)
	})

	t.Run("prunes the history to the retention cap", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		account := factory.ValidAccount()

		for i := 0; i < LoginEventRetention+5; i++ {
			require.NoError(t, svc.Record(context.Background(), account.ID, domain.LoginEventLogin, true, domain.ClientInfo{}))
		}

		events, err := repo.ListByAccountID(context.Background(), account.ID, 1000, nil)
		require.NoError(t, err)
		assert.Len(t, events, LoginEventRetention)
	})

	t.Run("returns a wrapped error on repository failure", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		repo.CreateErr = assert.AnError

		err := svc.Record(context.Background(), uuid.New(), domain.LoginEventLogin, true, domain.ClientInfo{})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "loginEvent.Record")
	})
}

func TestLoginEventService_List(t *testing.T) {
	t.Run("returns events newest first", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		account := factory.ValidAccount()

		older := domain.NewLoginEvent(account.ID, domain.LoginEventLogin, true, domain.ClientInfo{})
		older.CreatedAt = time.Now().Add(-2 * time.Hour)
		newer := domain.NewLoginEvent(account.ID, domain.LoginEventLogout, true, domain.ClientInfo{})
		newer.CreatedAt = time.Now().Add(-time.Hour)
		require.NoError(t, repo.Create(context.Background(), older))
		require.NoError(t, repo.Create(context.Background(), newer))

		page, err := svc.List(context.Background(), account.ID, 10, nil)

		require.NoError(t, err)
		require.Len(t, page.Events, 2)
		assert.Equal(t, newer.ID, page.Events[0].ID)
		assert.Equal(t, older.ID, page.Events[1].ID)
		assert.False(t, page.HasMore)
		assert.Nil(t, page.NextCursor)
	})

	t.Run("paginates with a cursor", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		account := factory.ValidAccount()

		base := time.Now().Add(-time.Hour)
		for i := 0; i < 3; i++ {
			event := domain.NewLoginEvent(account.ID, domain.LoginEventLogin, true, domain.ClientInfo{})
			event.CreatedAt = base.Add(time.Duration(i) * time.Minute)
			require.NoError(t, repo.Create(context.Background(), event))
		}

		first, err := svc.List(context.Background(), account.ID, 2, nil)
		require.NoError(t, err)
		require.Len(t, first.Events, 2)
		assert.True(t, first.HasMore)
		require.NotNil(t, first.NextCursor)

		second, err := svc.List(context.Background(), account.ID, 2, first.NextCursor)
		require.NoError(t, err)
		require.Len(t, second.Events, 1)
		assert.False(t, second.HasMore)
		assert.True(t, second.Events[0].CreatedAt.Before(first.Events[1].CreatedAt))
	})

	t.Run("clamps the limit to the maximum", func(t *testing.T) {
		svc, repo := setupLoginEventService()
		account := factory.ValidAccount()
		for i := 0; i < LoginHistoryMaxLimit+1; i++ {
			event := domain.NewLoginEvent(account.ID, domain.LoginEventLogin, true, domain.ClientInfo{})
			event.CreatedAt = time.Now().Add(-time.Duration(i) * time.Second)
			require.NoError(t, repo.Create(context.Background(), event))
		}

		page, err := svc.List(context.Background(), account.ID, 1000, nil)

		require.NoError(t, err)
		assert.Len(t, page.Events, LoginHistoryMaxLimit)
		assert.True(t, page.HasMore)
	})

	t.Run("returns an empty page for an account without history", func(t *testing.T) {
		svc, _ := setupLoginEventService()

		page, err := svc.List(context.Background(), uuid.New(), 0, nil)

		require.NoError(t, err)
		assert.NotNil(t, page.Events)
		assert.Empty(t, page.Events)
		assert.False(t, page.HasMore)
	})
}

func TestLoginEventService_RecordWithMetadata(t *testing.T) {
	svc, repo := setupLoginEventService()
	account := factory.ValidAccount()

	require.NoError(t, svc.RecordWithMetadata(context.Background(), account.ID, domain.LoginEventOIDCLink, true,
		domain.ClientInfo{}, map[string]string{"provider": "keycloak"}))
	require.NoError(t, svc.Record(context.Background(), account.ID, domain.LoginEventLogin, true, domain.ClientInfo{}))

	events, err := repo.ListByAccountID(context.Background(), account.ID, 10, nil)
	require.NoError(t, err)
	require.Len(t, events, 2)
	for _, e := range events {
		if e.EventType == domain.LoginEventOIDCLink {
			assert.Equal(t, map[string]string{"provider": "keycloak"}, e.Metadata)
		} else {
			assert.Nil(t, e.Metadata)
		}
	}
}
