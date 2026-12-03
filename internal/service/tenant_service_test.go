package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

type fakeTenantRepository struct {
	tenant *Tenant
	err    error
}

func (f fakeTenantRepository) FindByCode(context.Context, string) (*Tenant, error) {
	return f.tenant, f.err
}

type fakeTenantPools struct {
	db  *sql.DB
	err error
}

func (f fakeTenantPools) Get(context.Context, *Tenant) (*sql.DB, error) {
	return f.db, f.err
}

func TestTenantServiceResolve_Success(t *testing.T) {
	svc := NewTenantService(
		fakeTenantRepository{tenant: &Tenant{
			Code: "pizza_palace", SiteName: "Pizza Palace",
			Currency: "GBP", IsActive: true,
		}},
		fakeTenantPools{},
	)

	got, err := svc.Resolve(context.Background(), " pizza_palace ")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Code != "pizza_palace" || got.SiteName != "Pizza Palace" || got.Currency != "GBP" {
		t.Fatalf("unexpected request tenant: %+v", got)
	}
}

func TestTenantServiceResolve_EmptyCode(t *testing.T) {
	svc := NewTenantService(fakeTenantRepository{}, fakeTenantPools{})

	for _, code := range []string{"", "   "} {
		_, err := svc.Resolve(context.Background(), code)
		if !errors.Is(err, ErrTenantCodeMissing) {
			t.Fatalf("Resolve(%q) err = %v, want ErrTenantCodeMissing", code, err)
		}
	}
}

func TestTenantServiceGetInfo(t *testing.T) {
	svc := NewTenantService(fakeTenantRepository{}, fakeTenantPools{})

	if _, err := svc.GetInfo(nil); !errors.Is(err, ErrTenantMissing) {
		t.Fatalf("GetInfo(nil) err = %v, want ErrTenantMissing", err)
	}

	info, err := svc.GetInfo(&RequestTenant{
		Code: "pizza_palace", SiteName: "Pizza Palace", Currency: "GBP",
	})
	if err != nil {
		t.Fatalf("GetInfo: %v", err)
	}
	if info.Code != "pizza_palace" || info.SiteName != "Pizza Palace" || info.Currency != "GBP" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestTenantServiceResolve_Inactive(t *testing.T) {
	svc := NewTenantService(
		fakeTenantRepository{tenant: &Tenant{Code: "sushi_house", IsActive: false}},
		fakeTenantPools{},
	)

	_, err := svc.Resolve(context.Background(), "sushi_house")
	if !errors.Is(err, ErrTenantInactive) {
		t.Fatalf("err = %v, want ErrTenantInactive", err)
	}
}

func TestTenantServiceResolve_NotFoundPassesThrough(t *testing.T) {
	svc := NewTenantService(fakeTenantRepository{err: ErrTenantNotFound}, fakeTenantPools{})

	_, err := svc.Resolve(context.Background(), "nope")
	if !errors.Is(err, ErrTenantNotFound) {
		t.Fatalf("err = %v, want ErrTenantNotFound", err)
	}
}

func TestTenantServiceResolve_PoolUnavailable(t *testing.T) {
	svc := NewTenantService(
		fakeTenantRepository{tenant: &Tenant{Code: "pizza_palace", IsActive: true}},
		fakeTenantPools{err: errors.New("connection refused")},
	)

	_, err := svc.Resolve(context.Background(), "pizza_palace")
	if !errors.Is(err, ErrTenantDBUnavailable) {
		t.Fatalf("err = %v, want ErrTenantDBUnavailable", err)
	}
}
