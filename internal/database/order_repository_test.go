package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

func TestOrderRepositoryFindMenuItems(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT id, name, price_minor, is_available`).
		WithArgs(int64(1), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "price_minor", "is_available"}).
			AddRow(1, "Margherita", 899, true).
			AddRow(3, "Garlic Bread", 399, false))

	items, err := NewOrderRepository(db).FindMenuItems(context.Background(), []int64{1, 3})
	if err != nil {
		t.Fatalf("FindMenuItems: %v", err)
	}
	if len(items) != 2 || items[0].Name != "Margherita" || items[1].Available {
		t.Fatalf("items = %+v, want menu rows", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderRepositoryCreate_InsertsOrderAndItemsInTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)
	phone := "+447700900123"
	notes := "No onions please"

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO orders`).
		WithArgs(sqlmock.AnyArg(), "Asha Perera", phone, "TAKEAWAY", "PENDING", int64(2197), notes, createdAt, createdAt).
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE orders SET order_number`).
		WithArgs("ORD-0002", int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO order_items`).
		WithArgs(int64(2), int64(1), "Margherita", int64(899), 2, int64(1798)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO order_items`).
		WithArgs(int64(2), int64(3), "Garlic Bread", int64(399), 1, int64(399)).
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectCommit()

	order := service.NewOrder{
		CustomerName:  "Asha Perera",
		CustomerPhone: &phone,
		OrderType:     service.OrderTypeTakeaway,
		Notes:         &notes,
		TotalMinor:    2197,
		CreatedAt:     createdAt,
		Items: []service.NewOrderItem{
			{MenuItemID: 1, ItemName: "Margherita", UnitPriceMinor: 899, Quantity: 2, LineTotalMinor: 1798},
			{MenuItemID: 3, ItemName: "Garlic Bread", UnitPriceMinor: 399, Quantity: 1, LineTotalMinor: 399},
		},
	}

	created, err := NewOrderRepository(db).Create(context.Background(), order)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != 2 || created.OrderNumber != "ORD-0002" || created.Status != service.OrderStatusPending {
		t.Fatalf("created = %+v, want id 2 / ORD-0002 / PENDING", created)
	}
	if !created.CreatedAt.Equal(createdAt) {
		t.Fatalf("created_at = %v, want %v", created.CreatedAt, createdAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderRepositoryCreate_RollsBackWhenAnItemFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	createdAt := time.Date(2026, 12, 7, 12, 30, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO orders`).
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(`UPDATE orders SET order_number`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO order_items`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO order_items`).
		WillReturnError(errors.New("insert failed"))
	mock.ExpectRollback()

	order := service.NewOrder{
		CustomerName: "Asha Perera",
		OrderType:    service.OrderTypeTakeaway,
		TotalMinor:   2197,
		CreatedAt:    createdAt,
		Items: []service.NewOrderItem{
			{MenuItemID: 1, ItemName: "Margherita", UnitPriceMinor: 899, Quantity: 2, LineTotalMinor: 1798},
			{MenuItemID: 3, ItemName: "Garlic Bread", UnitPriceMinor: 399, Quantity: 1, LineTotalMinor: 399},
		},
	}

	if _, err := NewOrderRepository(db).Create(context.Background(), order); err == nil {
		t.Fatal("Create succeeded, want item insert error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
