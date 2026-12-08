package app

import (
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

func newOrderTestServer(t *testing.T, tenants map[string]*service.RequestTenant) *fiber.App {
	t.Helper()

	tenantSvc := fakeTenantService{
		TenantService: service.NewTenantService(nil, nil),
		tenants:       tenants,
	}
	orderSvc := service.NewOrderService(func(db *sql.DB) service.OrderRepository {
		return database.NewOrderRepository(db)
	})
	return New(service.NewHealthService(fakePinger{}), tenantSvc, nil, orderSvc)
}

func postOrder(t *testing.T, srv *fiber.App, tenantCode, body string) *http.Response {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Code", tenantCode)

	resp, err := srv.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	return resp
}

func TestCreateOrder_TwoTenantsUseTheirOwnDatabase(t *testing.T) {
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
		sqlmock.NewRows([]string{"id", "name", "price_minor", "is_available"}).
			AddRow(1, "Margherita", 899, true))
	pizzaMock.ExpectBegin()
	pizzaMock.ExpectExec(`INSERT INTO orders`).WillReturnResult(sqlmock.NewResult(2, 1))
	pizzaMock.ExpectExec(`UPDATE orders`).WillReturnResult(sqlmock.NewResult(0, 1))
	pizzaMock.ExpectExec(`INSERT INTO order_items`).
		WithArgs(int64(2), int64(1), "Margherita", int64(899), 2, int64(1798)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	pizzaMock.ExpectCommit()

	sushiMock.ExpectQuery(`FROM menu_items`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "price_minor", "is_available"}).
			AddRow(1, "Salmon Nigiri", 650, true))
	sushiMock.ExpectBegin()
	sushiMock.ExpectExec(`INSERT INTO orders`).WillReturnResult(sqlmock.NewResult(2, 1))
	sushiMock.ExpectExec(`UPDATE orders`).WillReturnResult(sqlmock.NewResult(0, 1))
	sushiMock.ExpectExec(`INSERT INTO order_items`).
		WithArgs(int64(2), int64(1), "Salmon Nigiri", int64(650), 1, int64(650)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	sushiMock.ExpectCommit()

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", SiteName: "Pizza Palace", Currency: "GBP", DB: pizzaDB},
		"sushi_house":  {Code: "sushi_house", SiteName: "Sushi House", Currency: "EUR", DB: sushiDB},
	})

	tests := []struct {
		tenantCode    string
		body          string
		wantCurrency  string
		wantName      string
		wantUnitPrice int64
		wantTotal     int64
	}{
		{
			tenantCode: "pizza_palace",
			body: `{
				"customer_name": "Asha Perera",
				"order_type": "TAKEAWAY",
				"items": [{"menu_item_id": 1, "quantity": 2, "unit_price_minor": 1, "price_minor": 1}]
			}`,
			wantCurrency:  "GBP",
			wantName:      "Margherita",
			wantUnitPrice: 899,
			wantTotal:     1798,
		},
		{
			tenantCode: "sushi_house",
			body: `{
				"customer_name": "Kenji Sato",
				"order_type": "DINE_IN",
				"items": [{"menu_item_id": 1, "quantity": 1, "unit_price_minor": 1, "price_minor": 1}]
			}`,
			wantCurrency:  "EUR",
			wantName:      "Salmon Nigiri",
			wantUnitPrice: 650,
			wantTotal:     650,
		},
	}

	for _, tc := range tests {
		t.Run(tc.tenantCode, func(t *testing.T) {
			resp := postOrder(t, srv, tc.tenantCode, tc.body)
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("status = %d, want 201", resp.StatusCode)
			}

			var order service.Order
			if err := json.NewDecoder(resp.Body).Decode(&order); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if order.ID != 2 || order.OrderNumber != "ORD-0002" {
				t.Fatalf("order id/number = %d/%q, want 2/ORD-0002", order.ID, order.OrderNumber)
			}
			if order.Currency != tc.wantCurrency || order.TotalMinor != tc.wantTotal {
				t.Fatalf("order = %+v, want currency %q total %d", order, tc.wantCurrency, tc.wantTotal)
			}
			if len(order.Items) != 1 || order.Items[0].Name != tc.wantName || order.Items[0].UnitPriceMinor != tc.wantUnitPrice {
				t.Fatalf("items = %+v, want server price for %q", order.Items, tc.wantName)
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

func TestCreateOrder_RequiresTenant(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
	})

	tests := []struct {
		name       string
		tenantCode string
		wantStatus int
	}{
		{name: "missing header", wantStatus: http.StatusBadRequest},
		{name: "unknown tenant", tenantCode: "nope", wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := postOrder(t, srv, tc.tenantCode, `{"customer_name":"Asha","order_type":"TAKEAWAY","items":[{"menu_item_id":1,"quantity":1}]}`)
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}

func TestCreateOrder_RejectsInvalidRequests(t *testing.T) {
	t.Run("invalid json", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		srv := newOrderTestServer(t, map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
		})

		resp := postOrder(t, srv, "pizza_palace", "{")
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
	})

	t.Run("validation error", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		srv := newOrderTestServer(t, map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
		})

		resp := postOrder(t, srv, "pizza_palace", `{"customer_name":"Asha","order_type":"TAKEAWAY","items":[]}`)
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", resp.StatusCode)
		}
	})

	tests := []struct {
		name     string
		menuRows *sqlmock.Rows
		body     string
		wantCode string
	}{
		{
			name: "unknown menu item",
			menuRows: sqlmock.NewRows([]string{"id", "name", "price_minor", "is_available"}).
				AddRow(1, "Margherita", 899, true),
			body:     `{"customer_name":"Asha","order_type":"TAKEAWAY","items":[{"menu_item_id":99,"quantity":1}]}`,
			wantCode: "menu_item_not_found",
		},
		{
			name: "unavailable menu item",
			menuRows: sqlmock.NewRows([]string{"id", "name", "price_minor", "is_available"}).
				AddRow(3, "Garlic Bread", 399, false),
			body:     `{"customer_name":"Asha","order_type":"TAKEAWAY","items":[{"menu_item_id":3,"quantity":1}]}`,
			wantCode: "menu_item_unavailable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectQuery(`FROM menu_items`).WillReturnRows(tc.menuRows)

			srv := newOrderTestServer(t, map[string]*service.RequestTenant{
				"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
			})

			resp := postOrder(t, srv, "pizza_palace", tc.body)
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", resp.StatusCode)
			}

			var body struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
