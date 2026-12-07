package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/database"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

type failingTenantService struct {
	*service.TenantService
	tenants map[string]*service.RequestTenant
}

func (f failingTenantService) Resolve(_ context.Context, code string) (*service.RequestTenant, error) {
	if strings.TrimSpace(code) == "" {
		return nil, service.ErrTenantCodeMissing
	}
	t, ok := f.tenants[code]
	if !ok {
		return nil, service.ErrTenantNotFound
	}
	return t, nil
}

func TestApp_CentralizedErrorHandling(t *testing.T) {
	pizzaDB, pizzaMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer pizzaDB.Close()

	pizzaMock.ExpectQuery(`FROM menu_items`).WillReturnError(errors.New("db password=s3cret refused"))

	tenantSvc := failingTenantService{
		TenantService: service.NewTenantService(nil, nil),
		tenants: map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", SiteName: "Pizza Palace", Currency: "GBP", DB: pizzaDB},
		},
	}
	menuSvc := service.NewMenuService(func(db *sql.DB) service.MenuRepository {
		return database.NewMenuRepository(db)
	})
	srv := New(service.NewHealthService(fakePinger{}), tenantSvc, menuSvc, nil)

	tests := []struct {
		name        string
		path        string
		tenantCode  string
		wantStatus  int
		wantCode    string
		wantMessage string
		mustNotLeak string
	}{
		{
			name:        "missing tenant header handled centrally",
			path:        "/tenant",
			wantStatus:  fiber.StatusBadRequest,
			wantCode:    "tenant_header_missing",
			wantMessage: "Missing X-Tenant-Code header",
		},
		{
			name:        "unknown tenant handled centrally",
			path:        "/tenant",
			tenantCode:  "nope",
			wantStatus:  fiber.StatusUnauthorized,
			wantCode:    "tenant_unknown",
			wantMessage: "Unknown tenant",
		},
		{
			name:        "menu db failure handled centrally without leaking cause",
			path:        "/menu-items",
			tenantCode:  "pizza_palace",
			wantStatus:  fiber.StatusInternalServerError,
			wantCode:    "internal_error",
			wantMessage: "Could not load menu",
			mustNotLeak: "s3cret",
		},
		{
			name:       "unknown route returns 404 json envelope",
			path:       "/unknown",
			tenantCode: "pizza_palace",
			wantStatus: fiber.StatusNotFound,
			wantCode:   "not_found",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.tenantCode != "" {
				req.Header.Set("X-Tenant-Code", tc.tenantCode)
			}

			resp, err := srv.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}

			var body struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if tc.wantMessage != "" && body.Error.Message != tc.wantMessage {
				t.Fatalf("error.message = %q, want %q", body.Error.Message, tc.wantMessage)
			}
			if tc.mustNotLeak != "" && strings.Contains(body.Error.Message, tc.mustNotLeak) {
				t.Fatalf("error.message leaked %q: %q", tc.mustNotLeak, body.Error.Message)
			}
		})
	}

	if err := pizzaMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pizza mock: %v", err)
	}
}
