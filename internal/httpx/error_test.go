package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestErrorHandler(t *testing.T) {
	tests := []struct {
		name        string
		returnedErr error
		method      string
		path        string
		wantStatus  int
		wantCode    string
		wantMessage string
		mustNotLeak string
	}{
		{
			name:        "api 4xx error",
			returnedErr: NewError(fiber.StatusBadRequest, "tenant_header_missing", "Missing X-Tenant-Code header"),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusBadRequest,
			wantCode:    "tenant_header_missing",
			wantMessage: "Missing X-Tenant-Code header",
		},
		{
			name: "wrapped api 5xx error hides internal cause",
			returnedErr: WrapError(
				fiber.StatusServiceUnavailable,
				"service_unavailable",
				"Service temporarily unavailable",
				errors.New("dial tcp: user:s3cret@host refused"),
			),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusServiceUnavailable,
			wantCode:    "service_unavailable",
			wantMessage: "Service temporarily unavailable",
			mustNotLeak: "s3cret",
		},
		{
			name:        "fmt-wrapped api error is matched via errors.As",
			returnedErr: fmt.Errorf("middleware failed: %w", NewError(fiber.StatusUnauthorized, "tenant_unknown", "Unknown tenant")),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusUnauthorized,
			wantCode:    "tenant_unknown",
			wantMessage: "Unknown tenant",
		},
		{
			name:        "fiber 4xx error",
			returnedErr: fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid quantity"),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusUnprocessableEntity,
			wantCode:    "unprocessable_entity",
			wantMessage: "Invalid quantity",
		},
		{
			name:        "fiber 5xx error hides internal message",
			returnedErr: fiber.NewError(fiber.StatusInternalServerError, "raw sql failure: s3cret"),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusInternalServerError,
			wantCode:    "internal_error",
			wantMessage: "Internal server error",
			mustNotLeak: "s3cret",
		},
		{
			name:        "unexpected raw error falls back to 500 without leaking",
			returnedErr: errors.New("mysql: password=s3cret access denied"),
			method:      http.MethodGet,
			path:        "/test",
			wantStatus:  fiber.StatusInternalServerError,
			wantCode:    "internal_error",
			wantMessage: "Internal server error",
			mustNotLeak: "s3cret",
		},
		{
			name:        "unmatched route returns 404 json envelope",
			method:      http.MethodGet,
			path:        "/does-not-exist",
			wantStatus:  fiber.StatusNotFound,
			wantCode:    "not_found",
			wantMessage: "Not Found",
		},
		{
			name:        "wrong method returns 405 json envelope",
			method:      http.MethodPost,
			path:        "/test",
			wantStatus:  fiber.StatusMethodNotAllowed,
			wantCode:    "method_not_allowed",
			wantMessage: "Method Not Allowed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New(fiber.Config{
				ErrorHandler: ErrorHandler,
			})
			app.Get("/test", func(fiber.Ctx) error {
				return tc.returnedErr
			})

			req := httptest.NewRequest(tc.method, tc.path, nil)
			resp, err := app.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}

			var env errorEnvelope
			if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if env.Error.Message != tc.wantMessage {
				t.Fatalf("message = %q, want %q", env.Error.Message, tc.wantMessage)
			}
			if tc.mustNotLeak != "" && (strings.Contains(env.Error.Message, tc.mustNotLeak) || strings.Contains(env.Error.Code, tc.mustNotLeak)) {
				t.Fatalf("error envelope leaked sensitive detail %q: %+v", tc.mustNotLeak, env)
			}
		})
	}
}
