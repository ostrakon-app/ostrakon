package handler_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

func setupLoginHistoryHandler() (*handler.LoginHistoryHandler, *mock.MockLoginEventRepository) {
	repo := mock.NewMockLoginEventRepository()
	return handler.NewLoginHistoryHandler(service.NewLoginEventService(repo)), repo
}

func seedLoginEvent(t *testing.T, repo *mock.MockLoginEventRepository, accountID uuid.UUID, eventType domain.LoginEventType, createdAt time.Time) *domain.LoginEvent {
	t.Helper()
	event := domain.NewLoginEvent(accountID, eventType, true, domain.ClientInfo{IP: "203.0.113.7", UserAgent: "Firefox/133.0"})
	event.CreatedAt = createdAt
	require.NoError(t, repo.Create(context.Background(), event))
	return event
}

func TestLoginHistoryHandler_List(t *testing.T) {
	t.Run("returns events newest first", func(t *testing.T) {
		loginHistoryHandler, repo := setupLoginHistoryHandler()
		account := factory.ValidAccount()
		base := time.Now().Add(-time.Hour)
		older := seedLoginEvent(t, repo, account.ID, domain.LoginEventLogin, base)
		newer := seedLoginEvent(t, repo, account.ID, domain.LoginEventLogout, base.Add(time.Minute))

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		req := testutil.NewGetRequest("/auth/login-history")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, resp)

		var result dto.LoginHistoryResponse
		testutil.ParseJSONResponse(t, resp, &result)
		require.Len(t, result.Events, 2)
		assert.Equal(t, newer.ID, result.Events[0].ID)
		assert.Equal(t, older.ID, result.Events[1].ID)
		assert.Equal(t, "logout", result.Events[0].EventType)
		assert.Equal(t, "203.0.113.7", result.Events[0].IP)
		assert.Equal(t, "Firefox/133.0", result.Events[0].Device)
		assert.False(t, result.HasMore)
		assert.Nil(t, result.NextCursor)
	})

	t.Run("paginates with limit and cursor", func(t *testing.T) {
		loginHistoryHandler, repo := setupLoginHistoryHandler()
		account := factory.ValidAccount()
		base := time.Now().Add(-time.Hour)
		for i := 0; i < 3; i++ {
			seedLoginEvent(t, repo, account.ID, domain.LoginEventLogin, base.Add(time.Duration(i)*time.Minute))
		}

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		firstReq := testutil.NewGetRequest("/auth/login-history?limit=2")
		firstResp := testApp.PerformRequestNoError(firstReq)
		defer firstResp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, firstResp)

		var first dto.LoginHistoryResponse
		testutil.ParseJSONResponse(t, firstResp, &first)
		require.Len(t, first.Events, 2)
		assert.True(t, first.HasMore)
		require.NotNil(t, first.NextCursor)

		secondReq := testutil.NewGetRequest("/auth/login-history?limit=2&cursor=" + url.QueryEscape(*first.NextCursor))
		secondResp := testApp.PerformRequestNoError(secondReq)
		defer secondResp.Body.Close()

		testutil.AssertStatus(t, http.StatusOK, secondResp)

		var second dto.LoginHistoryResponse
		testutil.ParseJSONResponse(t, secondResp, &second)
		require.Len(t, second.Events, 1)
		assert.False(t, second.HasMore)
	})

	t.Run("does not drop events sharing a timestamp", func(t *testing.T) {
		loginHistoryHandler, repo := setupLoginHistoryHandler()
		account := factory.ValidAccount()
		at := time.Now().Add(-time.Hour)
		first := seedLoginEvent(t, repo, account.ID, domain.LoginEventLogin, at)
		second := seedLoginEvent(t, repo, account.ID, domain.LoginEventLogout, at)

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		pageReq := testutil.NewGetRequest("/auth/login-history?limit=1")
		pageResp := testApp.PerformRequestNoError(pageReq)
		defer pageResp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, pageResp)

		var page dto.LoginHistoryResponse
		testutil.ParseJSONResponse(t, pageResp, &page)
		require.Len(t, page.Events, 1)
		require.True(t, page.HasMore)
		require.NotNil(t, page.NextCursor)

		nextReq := testutil.NewGetRequest("/auth/login-history?limit=1&cursor=" + url.QueryEscape(*page.NextCursor))
		nextResp := testApp.PerformRequestNoError(nextReq)
		defer nextResp.Body.Close()
		testutil.AssertStatus(t, http.StatusOK, nextResp)

		var next dto.LoginHistoryResponse
		testutil.ParseJSONResponse(t, nextResp, &next)
		require.Len(t, next.Events, 1)

		seen := map[uuid.UUID]bool{page.Events[0].ID: true, next.Events[0].ID: true}
		assert.True(t, seen[first.ID], "the first event must appear across the two pages")
		assert.True(t, seen[second.ID], "the second event must appear across the two pages")
	})

	t.Run("returns 400 for an invalid limit", func(t *testing.T) {
		loginHistoryHandler, _ := setupLoginHistoryHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		for _, limit := range []string{"0", "101", "abc"} {
			t.Run(limit, func(t *testing.T) {
				req := testutil.NewGetRequest("/auth/login-history?limit=" + limit)
				resp := testApp.PerformRequestNoError(req)
				defer resp.Body.Close()

				testutil.AssertStatus(t, http.StatusBadRequest, resp)
				testutil.AssertErrorResponse(t, resp, "invalid_request")
			})
		}
	})

	t.Run("returns 400 for an invalid cursor", func(t *testing.T) {
		loginHistoryHandler, _ := setupLoginHistoryHandler()
		account := factory.ValidAccount()

		testApp := testutil.NewTestApp()
		testApp.SetJWTAuth(account.ID)
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		req := testutil.NewGetRequest("/auth/login-history?cursor=not-a-timestamp")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusBadRequest, resp)
		testutil.AssertErrorResponse(t, resp, "invalid_request")
	})

	t.Run("returns 401 without auth", func(t *testing.T) {
		loginHistoryHandler, _ := setupLoginHistoryHandler()

		testApp := testutil.NewTestApp()
		testApp.ClearAuthContext()
		testApp.RegisterProtectedRoute(http.MethodGet, "/auth/login-history", loginHistoryHandler.List)

		req := testutil.NewGetRequest("/auth/login-history")
		resp := testApp.PerformRequestNoError(req)
		defer resp.Body.Close()

		testutil.AssertStatus(t, http.StatusUnauthorized, resp)
	})
}
