package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

func timeValue() time.Time {
	return time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)
}

var orderListColumns = []string{
	"id", "order_number", "status", "order_type", "customer_name", "total_minor", "notes", "created_at",
}

var orderItemListColumns = []string{
	"order_id", "menu_item_id", "item_name", "unit_price_minor", "quantity", "line_total_minor",
}

func TestOrderRepositoryFindByID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM orders`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(orderListColumns).
			AddRow(1, "ORD-0001", "CONFIRMED", "TAKEAWAY", "Seed Customer", 1798, nil, timeValue()))
	mock.ExpectQuery(`FROM order_items`).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(orderItemListColumns).
			AddRow(1, 1, "Margherita", 899, 2, 1798))

	order, err := NewOrderRepository(db).FindByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if order.ID != 1 || order.OrderNumber != "ORD-0001" || order.CustomerName != "Seed Customer" {
		t.Fatalf("order = %+v, want seed order", order)
	}
	if len(order.Items) != 1 || order.Items[0].Name != "Margherita" || order.Items[0].LineTotalMinor != 1798 {
		t.Fatalf("items = %+v, want Margherita line", order.Items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderRepositoryFindByID_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM orders`).
		WithArgs(int64(99)).
		WillReturnError(sql.ErrNoRows)

	_, err = NewOrderRepository(db).FindByID(context.Background(), 99)
	if !errors.Is(err, service.ErrOrderNotFound) {
		t.Fatalf("err = %v, want ErrOrderNotFound", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderRepositoryList(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM orders`).
		WithArgs("PENDING", 20, 5).
		WillReturnRows(sqlmock.NewRows(orderListColumns).
			AddRow(2, "ORD-0002", "PENDING", "TAKEAWAY", "Asha Perera", 1798, "No onions", timeValue()).
			AddRow(1, "ORD-0001", "PENDING", "DINE_IN", "Seed Customer", 650, nil, timeValue()))
	mock.ExpectQuery(`FROM order_items`).
		WithArgs(int64(2), int64(1)).
		WillReturnRows(sqlmock.NewRows(orderItemListColumns).
			AddRow(2, 1, "Margherita", 899, 2, 1798).
			AddRow(1, 1, "Salmon Nigiri", 650, 1, 650))

	orders, err := NewOrderRepository(db).List(context.Background(), service.ListOrdersOptions{
		Status: service.OrderStatusPending,
		Limit:  20,
		Offset: 5,
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(orders) != 2 || orders[0].ID != 2 || orders[1].ID != 1 {
		t.Fatalf("orders = %+v, want newest first", orders)
	}
	if len(orders[0].Items) != 1 || orders[0].Items[0].Name != "Margherita" {
		t.Fatalf("first order items = %+v, want Margherita", orders[0].Items)
	}
	if len(orders[1].Items) != 1 || orders[1].Items[0].Name != "Salmon Nigiri" {
		t.Fatalf("second order items = %+v, want Salmon Nigiri", orders[1].Items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderRepositoryList_NoStatus(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM orders`).
		WithArgs(20, 0).
		WillReturnRows(sqlmock.NewRows(orderListColumns))

	orders, err := NewOrderRepository(db).List(context.Background(), service.ListOrdersOptions{
		Limit: 20,
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if orders == nil || len(orders) != 0 {
		t.Fatalf("orders = %#v, want empty slice", orders)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
