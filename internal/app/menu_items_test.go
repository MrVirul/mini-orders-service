package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/database"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

type fakeTenantService struct {
	*service.TenantService
	tenants map[string]*service.RequestTenant
}

func (f fakeTenantService) Resolve(_ context.Context, code string) (*service.RequestTenant, error) {
	if strings.TrimSpace(code) == "" {
		return nil, service.ErrTenantCodeMissing
	}
	t, ok := f.tenants[code]
	if !ok {
		return nil, service.ErrTenantNotFound
	}
	return t, nil
}

func TestMenuItems_TwoTenants(t *testing.T) {
	pizzaDB, pizzaMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer pizzaDB.Close()

	sushiDB, sushiMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sushiDB.Close()

	pizzaMock.ExpectQuery(`FROM menu_items`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "description", "price_minor", "is_available"}).
			AddRow(1, "Margherita", "Tomato, mozzarella, basil", 899, true).
			AddRow(2, "Pepperoni", "Spicy", 999, true).
			AddRow(3, "Garlic Bread", nil, 399, false),
	)
	sushiMock.ExpectQuery(`FROM menu_items`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "description", "price_minor", "is_available"}).
			AddRow(1, "Salmon Nigiri", "2 pieces", 650, true).
			AddRow(2, "Tuna Roll", "6 pieces", 550, true).
			AddRow(3, "Miso Soup", nil, 350, false),
	)

	tenantSvc := fakeTenantService{
		TenantService: service.NewTenantService(nil, nil),
		tenants: map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", SiteName: "Pizza Palace", Currency: "GBP", DB: pizzaDB},
			"sushi_house":  {Code: "sushi_house", SiteName: "Sushi House", Currency: "EUR", DB: sushiDB},
		},
	}
	menuSvc := service.NewMenuService(func(db *sql.DB) service.MenuRepository {
		return database.NewMenuRepository(db)
	})
	srv := New(service.NewHealthService(fakePinger{}), tenantSvc, menuSvc, nil)

	cases := []struct {
		tenantCode string
		wantFirst  string
	}{
		{"pizza_palace", "Margherita"},
		{"sushi_house", "Salmon Nigiri"},
	}

	for _, tc := range cases {
		t.Run(tc.tenantCode, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/menu-items", nil)
			req.Header.Set("X-Tenant-Code", tc.tenantCode)

			resp, err := srv.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}

			var body struct {
				Items []service.MenuItem `json:"items"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if len(body.Items) != 2 || body.Items[0].Name != tc.wantFirst {
				t.Fatalf("items = %+v, want first item %q", body.Items, tc.wantFirst)
			}
		})
	}

	if err := pizzaMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pizza mock: %v", err)
	}
	if err := sushiMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sushi mock: %v", err)
	}
}
