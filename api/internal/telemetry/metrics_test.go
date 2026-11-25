package telemetry

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func newMetricsApp() *fiber.App {
	app := fiber.New()
	app.Use(NewMetrics().Middleware())

	v1 := app.Group("/api/v1")
	v1.Get("/triggers/:id", func(c *fiber.Ctx) error { return c.SendString("ok") })
	v1.Post("/triggers/:id/events", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusAccepted) })
	v1.Post("/public/batch", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusAccepted) })
	v1.Delete("/keys/:id", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("root") })
	return app
}

func TestMiddleware_ConcurrentRequestsKeepSeriesConsistent(t *testing.T) {
	app := newMetricsApp()

	reqs := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/triggers/%d"},
		{http.MethodPost, "/api/v1/triggers/%d/events"},
		{http.MethodPost, "/api/v1/public/batch"},
		{http.MethodDelete, "/api/v1/keys/%d"},
		{http.MethodGet, "/"},
		{http.MethodGet, "/nope/%d"},
		{http.MethodPost, "/nope/%d"},
	}

	var wg sync.WaitGroup
	for w := 0; w < 16; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				r := reqs[(w+i)%len(reqs)]
				path := r.path
				if strings.Contains(path, "%d") {
					path = fmt.Sprintf(path, w*1000+i)
				}
				resp, err := app.Test(httptest.NewRequest(r.method, path, nil), -1)
				if err != nil {
					t.Errorf("request %s %s: %v", r.method, path, err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}(w)
	}
	wg.Wait()

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather failed: %v", err)
	}

	allowed := map[string]bool{
		"/api/v1/triggers/:id":        true,
		"/api/v1/triggers/:id/events": true,
		"/api/v1/public/batch":        true,
		"/api/v1/keys/:id":            true,
		"/":                           true,
		"unmatched":                   true,
	}

	seen := 0
	for _, mf := range families {
		if mf.GetName() != "ostrakon_http_requests_total" && mf.GetName() != "ostrakon_http_request_duration_seconds" {
			continue
		}
		keys := map[string]bool{}
		for _, m := range mf.GetMetric() {
			key := labelKey(m.GetLabel())
			if keys[key] {
				t.Errorf("%s: duplicate series %s", mf.GetName(), key)
			}
			keys[key] = true
			for _, l := range m.GetLabel() {
				if l.GetName() == "path" && !allowed[l.GetValue()] {
					t.Errorf("%s: unexpected path label %q", mf.GetName(), l.GetValue())
				}
			}
			seen++
		}
	}
	if seen == 0 {
		t.Fatal("no http metrics gathered")
	}
}

func TestMiddleware_UnmatchedRouteUsesFixedLabel(t *testing.T) {
	app := newMetricsApp()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/does/not/exist/42", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, mf := range families {
		if mf.GetName() != "ostrakon_http_requests_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			lbl := labelKey(m.GetLabel())
			if strings.Contains(lbl, "/does/not/exist") {
				t.Errorf("raw path leaked into labels: %s", lbl)
			}
			if strings.Contains(lbl, `path="unmatched"`) && strings.Contains(lbl, `status="404"`) {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no 404 series with path=unmatched")
	}
}

func labelKey(ls []*dto.LabelPair) string {
	parts := make([]string, 0, len(ls))
	for _, l := range ls {
		parts = append(parts, fmt.Sprintf("%s=%q", l.GetName(), l.GetValue()))
	}
	return strings.Join(parts, ",")
}

// TestNoIdentifyingLabelNames guards the cardinality rule across every metric
// registered by the process: no label may carry an id or a user-derived value.
func TestNoIdentifyingLabelNames(t *testing.T) {
	forbidden := map[string]bool{
		"trigger" + "_id": true, "account_id": true, "tenant_id": true, "group_id": true,
		"session_id": true, "email": true, "ip": true, "user_id": true,
	}
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if forbidden[l.GetName()] {
					t.Errorf("metric %s has label %s", f.GetName(), l.GetName())
				}
			}
		}
	}
}

// TestMetricNamesUseOneCoherentPrefix guards the BEC-335 rename: every
// application metric starts with ostrakon_, none with the old becounted_.
func TestMetricNamesUseOneCoherentPrefix(t *testing.T) {
	RecordSSEBroadcastPanic()

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var ours int
	for _, mf := range families {
		name := mf.GetName()
		if strings.HasPrefix(name, "becounted_") {
			t.Errorf("metric %q still carries the old prefix", name)
		}
		if strings.HasPrefix(name, "ostrakon_") {
			ours++
		}
	}
	if ours == 0 {
		t.Error("no ostrakon_ metric registered")
	}
}
