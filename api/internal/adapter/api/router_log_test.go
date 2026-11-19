package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRequestLoggerNeverWritesCredentials(t *testing.T) {
	var buf bytes.Buffer
	app := fiber.New()
	app.Use(requestLogger(&buf))
	app.Post("/api/v1/invitations/:token/accept", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) })
	app.Post("/api/v1/auth/refresh", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest("POST", "/api/v1/auth/refresh?token=canary-query", strings.NewReader(`{"refresh_token":"canary-body","osp":"canary-osp"}`))
	req.Header.Set("X-API-Key", "canary-apikey")
	req.Header.Set("Authorization", "Bearer canary-bearer")
	req.Header.Set("Cookie", "refresh_token=canary-cookie")
	if _, err := app.Test(req); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Test(httptest.NewRequest("POST", "/api/v1/invitations/canary-invite/accept", nil)); err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if strings.Contains(out, "canary") {
		t.Fatalf("log leaks a credential:\n%s", out)
	}
	for _, want := range []string{"POST", "/api/v1/auth/refresh", "200", "/api/v1/invitations/REDACTED/accept", "204"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lost %q:\n%s", want, out)
		}
	}
}
