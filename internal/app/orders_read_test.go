package app

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

func getOrder(t *testing.T, srv *fiber.App, tenantCode, path string) (int, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Tenant-Code", tenantCode)
	resp, err := srv.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, body
}

func TestGetOrder_TwoTenantsReturnDifferentOrders(t *testing.T) {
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

	createdAt := time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)

	pizzaMock.ExpectQuery(`FROM orders`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
		}).AddRow(1, "ORD-0001", "CONFIRMED", "TAKEAWAY", "Seed Customer", 1798, nil, createdAt))
	pizzaMock.ExpectQuery(`FROM order_items`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"order_id", "menu_item_id", "item_name", "unit_price_minor", "quantity", "line_total_minor",
		}).AddRow(1, 1, "Margherita", 899, 2, 1798))

	sushiMock.ExpectQuery(`FROM orders`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
		}).AddRow(1, "ORD-0001", "PREPARING", "DINE_IN", "Seed Customer", 1000, nil, createdAt))
	sushiMock.ExpectQuery(`FROM order_items`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"order_id", "menu_item_id", "item_name", "unit_price_minor", "quantity", "line_total_minor",
		}).AddRow(1, 1, "Salmon Nigiri", 650, 1, 650))

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: pizzaDB},
		"sushi_house":  {Code: "sushi_house", Currency: "EUR", DB: sushiDB},
	})

	tests := []struct {
		tenantCode   string
		wantCurrency string
		wantItem     string
	}{
		{tenantCode: "pizza_palace", wantCurrency: "GBP", wantItem: "Margherita"},
		{tenantCode: "sushi_house", wantCurrency: "EUR", wantItem: "Salmon Nigiri"},
	}

	for _, tc := range tests {
		t.Run(tc.tenantCode, func(t *testing.T) {
			status, body := getOrder(t, srv, tc.tenantCode, "/orders/1")
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", status, body)
			}
			if strings.Contains(string(body), "customer_phone") {
				t.Fatalf("response leaked customer_phone: %s", body)
			}

			var order service.Order
			if err := json.Unmarshal(body, &order); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if order.ID != 1 || order.OrderNumber != "ORD-0001" || order.Currency != tc.wantCurrency {
				t.Fatalf("order = %+v, want id 1 in %s", order, tc.wantCurrency)
			}
			if len(order.Items) != 1 || order.Items[0].Name != tc.wantItem {
				t.Fatalf("items = %+v, want %q from this tenant", order.Items, tc.wantItem)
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

func TestGetOrder_NotFoundAndInvalidID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM orders`).
		WithArgs(int64(99)).
		WillReturnError(sql.ErrNoRows)

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
	})

	status, body := getOrder(t, srv, "pizza_palace", "/orders/99")
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", status, body)
	}
	var errBody struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if errBody.Error.Code != "order_not_found" {
		t.Fatalf("error.code = %q, want order_not_found", errBody.Error.Code)
	}

	status, body = getOrder(t, srv, "pizza_palace", "/orders/abc")
	if status != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, want 400: %s", status, body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListOrders_StatusLimitOffset(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)
	mock.ExpectQuery(`FROM orders`).
		WithArgs("PENDING", 1, 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
		}).AddRow(2, "ORD-0002", "PENDING", "TAKEAWAY", "Asha Perera", 1798, nil, createdAt))
	mock.ExpectQuery(`FROM order_items`).
		WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{
			"order_id", "menu_item_id", "item_name", "unit_price_minor", "quantity", "line_total_minor",
		}).AddRow(2, 1, "Margherita", 899, 2, 1798))

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
	})

	status, body := getOrder(t, srv, "pizza_palace", "/orders?status=PENDING&limit=1&offset=1")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	if strings.Contains(string(body), "customer_phone") {
		t.Fatalf("list leaked customer_phone: %s", body)
	}

	var list struct {
		Items  []service.Order `json:"items"`
		Limit  int             `json:"limit"`
		Offset int             `json:"offset"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != 2 || list.Items[0].Currency != "GBP" {
		t.Fatalf("items = %+v, want one GBP order", list.Items)
	}
	if list.Limit != 1 || list.Offset != 1 {
		t.Fatalf("pagination = limit %d offset %d, want 1/1", list.Limit, list.Offset)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListOrders_DefaultAndCappedLimit(t *testing.T) {
	t.Run("default limit", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(`FROM orders`).WithArgs(20, 0).WillReturnRows(sqlmock.NewRows([]string{
			"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
		}))
		srv := newOrderTestServer(t, map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
		})

		status, body := getOrder(t, srv, "pizza_palace", "/orders")
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", status, body)
		}
		var list struct {
			Items []service.Order `json:"items"`
			Limit int             `json:"limit"`
		}
		if err := json.Unmarshal(body, &list); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if list.Items == nil || len(list.Items) != 0 || list.Limit != 20 {
			t.Fatalf("list = %+v, want empty items and limit 20", list)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("limit is capped", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(`FROM orders`).WithArgs(100, 0).WillReturnRows(sqlmock.NewRows([]string{
			"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
		}))
		srv := newOrderTestServer(t, map[string]*service.RequestTenant{
			"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
		})

		status, body := getOrder(t, srv, "pizza_palace", "/orders?limit=500")
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", status, body)
		}
		var list struct {
			Limit int `json:"limit"`
		}
		if err := json.Unmarshal(body, &list); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if list.Limit != 100 {
			t.Fatalf("limit = %d, want 100", list.Limit)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestListOrders_InvalidQuery(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	srv := newOrderTestServer(t, map[string]*service.RequestTenant{
		"pizza_palace": {Code: "pizza_palace", Currency: "GBP", DB: db},
	})

	tests := []string{
		"/orders?status=SHIPPED",
		"/orders?limit=nope",
		"/orders?offset=-1",
	}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			status, body := getOrder(t, srv, "pizza_palace", path)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", status, body)
			}
		})
	}
}
