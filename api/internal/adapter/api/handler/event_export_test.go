package handler_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/handler"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/testutil"
)

func setupExportApp(t *testing.T, triggerName string) (*testutil.TestApp, *domain.Trigger, *domain.Account) {
	t.Helper()
	testApp := testutil.NewTestApp()
	eventHandler := setupEventHandler(testApp)

	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	trigger.Name = triggerName
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))

	testApp.RegisterRoute(http.MethodGet, "/triggers/:id/events/export",
		testApp.MockAuthRequired(), middleware.RequireScopeForTrigger("stats"), eventHandler.ExportEvents)
	return testApp, trigger, account
}

func TestEventHandler_ExportEvents_CSV(t *testing.T) {
	testApp, trigger, account := setupExportApp(t, "My Trigger/../é")
	testApp.SetJWTAuth(account.ID)

	ts := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	testApp.EventRepo.EventsResult = &port.EventsResult{Events: []*domain.Event{
		factory.NewEventBuilder().WithTriggerID(trigger.ID).WithTime(ts).
			WithMetadata(json.RawMessage(`{ "note": "a, \"b\"\nc", "n": 1 }`)).Build(),
		factory.NewEventBuilder().WithTriggerID(trigger.ID).WithTime(ts.Add(time.Second)).
			WithMetadata(json.RawMessage(`-5`)).Build(),
	}}

	filter := url.QueryEscape(`{"page":"/home"}`)
	resp := testApp.PerformRequestNoError(testutil.NewGetRequest(
		"/triggers/" + trigger.ID.String() + "/events/export?from=2026-03-01T00:00:00Z&to=2026-03-02T00:00:00Z&filter=" + filter))

	testutil.AssertStatus(t, http.StatusOK, resp)
	assert.Equal(t, "text/csv; charset=utf-8", resp.Header.Get("Content-Type"))
	assert.Equal(t,
		`attachment; filename="My-Trigger-events-20260301T000000Z-20260302T000000Z.csv"`,
		resp.Header.Get("Content-Disposition"))

	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))

	// Forwarded range and filter
	q := testApp.EventRepo.LastEventsQuery
	assert.Equal(t, "2026-03-01T00:00:00Z", q.From)
	assert.Equal(t, "2026-03-02T00:00:00Z", q.To)
	assert.Equal(t, "/home", q.Filter["page"])

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	records, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 3)
	assert.Equal(t, []string{"time", "trigger_id", "metadata"}, records[0])
	assert.Equal(t, "2026-03-01T10:00:00Z", records[1][0])
	assert.Equal(t, trigger.ID.String(), records[1][1])
	// Lossless compact JSON with commas, quotes and newline preserved.
	assert.Equal(t, `{"note":"a, \"b\"\nc","n":1}`, records[1][2])
	// A metadata cell starting with '-' is neutralized against formula injection.
	assert.Equal(t, "'-5", records[2][2])
}

func TestEventHandler_ExportEvents_Errors(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		status int
		msg    string
	}{
		{"range over 31 days", "?from=2026-01-01T00:00:00Z&to=2026-02-02T00:00:00Z", http.StatusBadRequest, "31 days"},
		{"relative range over 31 days", "?from=now-40d&to=now", http.StatusBadRequest, "31 days"},
		{"range of exactly 31 days", "?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z", http.StatusOK, ""},
		{"invalid filter", "?filter=notjson", http.StatusBadRequest, "filter"},
		{"to before from", "?from=2026-02-02T00:00:00Z&to=2026-01-01T00:00:00Z", http.StatusBadRequest, "time range"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testApp, trigger, account := setupExportApp(t, "t")
			testApp.SetJWTAuth(account.ID)
			resp := testApp.PerformRequestNoError(testutil.NewGetRequest(
				"/triggers/" + trigger.ID.String() + "/events/export" + tc.query))
			testutil.AssertStatus(t, tc.status, resp)
			if tc.msg != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tc.msg)
			}
		})
	}
}

func TestEventHandler_ExportEvents_MissingScope(t *testing.T) {
	testApp, trigger, account := setupExportApp(t, "t")
	testApp.SetAPIKeyAuth(account.ID, []string{"trigger:hit:*"})

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events/export"))
	testutil.AssertStatus(t, http.StatusForbidden, resp)

	testApp.SetAPIKeyAuth(account.ID, []string{"trigger:stats:*"})
	resp = testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events/export"))
	testutil.AssertStatus(t, http.StatusOK, resp)
}

func TestEventHandler_ExportEvents_NotOwner(t *testing.T) {
	testApp, trigger, _ := setupExportApp(t, "t")
	testApp.SetJWTAuth(uuid.New())
	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events/export"))
	testutil.AssertStatus(t, http.StatusForbidden, resp)
}

func TestEventHandler_ExportEvents_NotFound(t *testing.T) {
	testApp, _, account := setupExportApp(t, "t")
	testApp.SetJWTAuth(account.ID)
	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + uuid.NewString() + "/events/export"))
	testutil.AssertStatus(t, http.StatusNotFound, resp)
}

func TestEventHandler_ExportEvents_TooManyConcurrent(t *testing.T) {
	testApp := testutil.NewTestApp()
	account := factory.ValidAccount()
	require.NoError(t, testApp.AccountRepo.Create(context.Background(), account))
	trigger := factory.ValidTrigger(account.ID)
	require.NoError(t, testApp.TriggerRepo.Create(context.Background(), trigger))
	testApp.SetJWTAuth(account.ID)

	svc := service.NewEventService(nil, testApp.TriggerRepo, testApp.AccountRepo, testApp.EventRepo, nil)
	testApp.RegisterRoute(http.MethodGet, "/triggers/:id/events/export",
		testApp.MockAuthRequired(), handler.NewEventHandler(svc).ExportEvents)

	// Hold every slot, as slow exports in flight would.
	for i := 0; i < service.MaxConcurrentExports; i++ {
		e, err := svc.PrepareEventsExport(context.Background(), account.ID, trigger.ID, "now-1h", "now", nil)
		require.NoError(t, err)
		defer e.Close()
	}

	resp := testApp.PerformRequestNoError(testutil.NewGetRequest("/triggers/" + trigger.ID.String() + "/events/export"))
	testutil.AssertStatus(t, http.StatusTooManyRequests, resp)
}

// app.Test uses an in-memory conn that cannot show an aborted body, so this one
// goes through a real TCP listener.
func TestEventHandler_ExportEvents_MidStreamFailureAbortsBody(t *testing.T) {
	testApp, trigger, account := setupExportApp(t, "t")
	testApp.SetJWTAuth(account.ID)
	testApp.EventRepo.EventsResult = &port.EventsResult{Events: []*domain.Event{
		factory.NewEventBuilder().WithTriggerID(trigger.ID).Build(),
	}}
	testApp.EventRepo.ExportEventsErr = assert.AnError

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = testApp.App.Listener(ln) }()
	t.Cleanup(func() { _ = testApp.App.Shutdown() })

	// The abort may land before the client has parsed the headers (Get fails) or
	// after (the body read fails). Either way the download must not look complete.
	resp, err := http.Get("http://" + ln.Addr().String() + "/triggers/" + trigger.ID.String() + "/events/export")
	if err == nil {
		defer resp.Body.Close()
		_, err = io.ReadAll(resp.Body)
	}
	assert.Error(t, err, "client must see a failed download, not a complete 200")
}

// A response that never completes (stuck scan, client not reading) must be cut by
// the watchdog even though the SQL side is not failing.
func TestEventHandler_ExportEvents_WatchdogCutsStuckResponse(t *testing.T) {
	defer handler.SetExportWriteTimeout(150 * time.Millisecond)()

	testApp, trigger, account := setupExportApp(t, "t")
	testApp.SetJWTAuth(account.ID)
	testApp.EventRepo.ExportBlock = make(chan struct{})
	defer close(testApp.EventRepo.ExportBlock)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = testApp.App.Listener(ln) }()
	t.Cleanup(func() { _ = testApp.App.Shutdown() })

	done := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/triggers/" + trigger.ID.String() + "/events/export")
		if err == nil {
			defer resp.Body.Close()
			_, err = io.ReadAll(resp.Body)
		}
		done <- err
	}()

	select {
	case err := <-done:
		assert.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("stuck export was not cut by the watchdog")
	}
}
