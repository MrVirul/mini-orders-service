package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

type fakeMenuRepository struct {
	items []MenuItem
	err   error
}

func (f fakeMenuRepository) List(context.Context) ([]MenuItem, error) {
	return f.items, f.err
}

func newFakeMenuService(repo MenuRepository) *MenuService {
	return NewMenuService(func(*sql.DB) MenuRepository { return repo })
}

func TestMenuServiceList_FiltersUnavailable(t *testing.T) {
	svc := newFakeMenuService(fakeMenuRepository{items: []MenuItem{
		{ID: 1, Name: "Margherita", Available: true},
		{ID: 2, Name: "Sold out", Available: false},
		{ID: 3, Name: "Garlic Bread", Available: true},
	}})

	items, err := svc.List(context.Background(), &RequestTenant{Code: "pizza_palace", DB: new(sql.DB)})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 || items[0].Name != "Margherita" || items[1].Name != "Garlic Bread" {
		t.Fatalf("items = %+v, want only available items", items)
	}
}

func TestMenuServiceList_MissingTenant(t *testing.T) {
	svc := newFakeMenuService(fakeMenuRepository{})

	if _, err := svc.List(context.Background(), nil); !errors.Is(err, ErrTenantMissing) {
		t.Fatalf("nil tenant err = %v, want ErrTenantMissing", err)
	}
	if _, err := svc.List(context.Background(), &RequestTenant{Code: "pizza_palace"}); !errors.Is(err, ErrTenantMissing) {
		t.Fatalf("nil DB err = %v, want ErrTenantMissing", err)
	}
}

func TestMenuServiceList_RepositoryError(t *testing.T) {
	wantErr := errors.New("db down")
	svc := newFakeMenuService(fakeMenuRepository{err: wantErr})

	_, err := svc.List(context.Background(), &RequestTenant{Code: "pizza_palace", DB: new(sql.DB)})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
