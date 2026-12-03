package tenant

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

type fakeFinder struct {
	tenant *Tenant
	err    error
}

func (f fakeFinder) FindByCode(context.Context, string) (*Tenant, error) {
	return f.tenant, f.err
}

type fakePools struct {
	db  *sql.DB
	err error
}

func (f fakePools) Get(context.Context, *Tenant) (*sql.DB, error) {
	return f.db, f.err
}

func TestServiceResolve_Success(t *testing.T) {
	svc := NewService(
		fakeFinder{tenant: &Tenant{
			Code: "pizza_palace", SiteName: "Pizza Palace",
			Currency: "GBP", IsActive: true,
		}},
		fakePools{},
	)

	got, err := svc.Resolve(context.Background(), "pizza_palace")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Code != "pizza_palace" || got.SiteName != "Pizza Palace" || got.Currency != "GBP" {
		t.Fatalf("unexpected request tenant: %+v", got)
	}
}

func TestServiceResolve_Inactive(t *testing.T) {
	svc := NewService(
		fakeFinder{tenant: &Tenant{Code: "sushi_house", IsActive: false}},
		fakePools{},
	)

	_, err := svc.Resolve(context.Background(), "sushi_house")
	if !errors.Is(err, ErrInactive) {
		t.Fatalf("err = %v, want ErrInactive", err)
	}
}

func TestServiceResolve_NotFoundPassesThrough(t *testing.T) {
	svc := NewService(fakeFinder{err: ErrNotFound}, fakePools{})

	_, err := svc.Resolve(context.Background(), "nope")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestServiceResolve_PoolUnavailable(t *testing.T) {
	svc := NewService(
		fakeFinder{tenant: &Tenant{Code: "pizza_palace", IsActive: true}},
		fakePools{err: errors.New("connection refused")},
	)

	_, err := svc.Resolve(context.Background(), "pizza_palace")
	if !errors.Is(err, ErrTenantDBUnavailable) {
		t.Fatalf("err = %v, want ErrTenantDBUnavailable", err)
	}
}
