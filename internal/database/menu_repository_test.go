package database

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMenuRepository_ListAvailable_FiltersUnavailable(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(`is_available = 1`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "description", "price_minor"}).
			AddRow(1, "Margherita", "Tomato", 899).
			AddRow(3, "Garlic Bread", nil, 399))

	items, err := NewMenuRepository(db).ListAvailable(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[1].Description != nil || items[0].PriceMinor != 899 {
		t.Fatalf("unexpected items: %+v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
