package database

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

var tenantColumns = []string{
	"id", "x_tenant_code", "site_name", "host", "port",
	"database_name", "username", "password", "currency", "is_active",
}

func TestTenantRepository_FindByCode_Found(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("FROM tenants").
		WithArgs("pizza_palace").
		WillReturnRows(sqlmock.NewRows(tenantColumns).AddRow(
			1, "pizza_palace", "Pizza Palace", "127.0.0.1", "3307",
			"tenant_pizza_palace", "pizza_palace_user", "pw", "GBP", true,
		))

	got, err := NewTenantRepository(db).FindByCode(context.Background(), "pizza_palace")
	if err != nil {
		t.Fatalf("FindByCode: %v", err)
	}
	if got.Code != "pizza_palace" || got.DatabaseName != "tenant_pizza_palace" ||
		got.Port != "3307" || got.Currency != "GBP" || !got.IsActive {
		t.Fatalf("unexpected tenant: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTenantRepository_FindByCode_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("FROM tenants").
		WithArgs("nope").
		WillReturnRows(sqlmock.NewRows(tenantColumns))

	got, err := NewTenantRepository(db).FindByCode(context.Background(), "nope")
	if !errors.Is(err, service.ErrTenantNotFound) {
		t.Fatalf("err = %v, want ErrTenantNotFound", err)
	}
	if got != nil {
		t.Fatalf("tenant = %+v, want nil", got)
	}
}

// The repository returns inactive tenants too: rejecting them is business
// logic owned by service.TenantService.
func TestTenantRepository_FindByCode_ReturnsInactive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("FROM tenants").
		WithArgs("sushi_house").
		WillReturnRows(sqlmock.NewRows(tenantColumns).AddRow(
			2, "sushi_house", "Sushi House", "127.0.0.1", "3308",
			"tenant_sushi_house", "sushi_house_user", "pw", "EUR", false,
		))

	got, err := NewTenantRepository(db).FindByCode(context.Background(), "sushi_house")
	if err != nil {
		t.Fatalf("FindByCode: %v", err)
	}
	if got == nil || got.IsActive {
		t.Fatalf("tenant = %+v, want inactive tenant", got)
	}
}
