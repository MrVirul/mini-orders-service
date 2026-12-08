package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
)

func TestRequestLogger_DelegatesErrorToErrorHandlerOnceAndLogsFinalStatus(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	handlerCalls := 0
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c fiber.Ctx, err error) error {
			handlerCalls++
			return httpx.ErrorHandler(c, err)
		},
	})
	app.Use(RequestLogger())
	app.Get("/fail", func(fiber.Ctx) error {
		return httpx.NewError(fiber.StatusBadRequest, "bad_input", "Invalid request")
	})

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, fiber.StatusBadRequest)
	}
	if handlerCalls != 1 {
		t.Fatalf("ErrorHandler called %d times, want 1", handlerCalls)
	}

	var logEntry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("unmarshal log line %q: %v", buf.String(), err)
	}
	if got, ok := logEntry["status"].(float64); !ok || int(got) != fiber.StatusBadRequest {
		t.Fatalf("logged status = %v, want %d (log: %s)", logEntry["status"], fiber.StatusBadRequest, buf.String())
	}
}
