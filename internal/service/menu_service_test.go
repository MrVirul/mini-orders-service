package service

import (
	"context"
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

func TestMenuServiceList_FiltersUnavailable(t *testing.T) {
	svc := NewMenuService(fakeMenuRepository{items: []MenuItem{
		{ID: 1, Name: "Margherita", Available: true},
		{ID: 2, Name: "Sold out", Available: false},
		{ID: 3, Name: "Garlic Bread", Available: true},
	}})

	items, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 || items[0].Name != "Margherita" || items[1].Name != "Garlic Bread" {
		t.Fatalf("items = %+v, want only available items", items)
	}
}

func TestMenuServiceList_RepositoryError(t *testing.T) {
	wantErr := errors.New("db down")
	svc := NewMenuService(fakeMenuRepository{err: wantErr})

	_, err := svc.List(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
