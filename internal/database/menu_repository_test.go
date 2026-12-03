package database

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMenuRepository_List_ReturnsAvailability(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM menu_items`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "description", "price_minor", "is_available"}).
			AddRow(1, "Margherita", "Tomato", 899, true).
			AddRow(3, "Garlic Bread", nil, 399, false))

	items, err := NewMenuRepository(db).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[1].Description != nil || items[0].PriceMinor != 899 {
		t.Fatalf("unexpected items: %+v", items)
	}
	if !items[0].Available || items[1].Available {
		t.Fatalf("availability not mapped: %+v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
