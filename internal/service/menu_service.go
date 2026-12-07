package service

import (
	"context"
	"database/sql"
)

// MenuItem is a sellable item on a tenant's menu.
type MenuItem struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PriceMinor  int64   `json:"price_minor"`
	// Available is used by the service to decide what customers may order.
	// It is not part of the public API response.
	Available bool `json:"-"`
}

// MenuRepository loads menu data from a tenant database.
type MenuRepository interface {
	List(ctx context.Context) ([]MenuItem, error)
}

// MenuRepositoryFactory builds a MenuRepository bound to a tenant's database.
type MenuRepositoryFactory func(db *sql.DB) MenuRepository

type MenuService struct {
	repos MenuRepositoryFactory
}

func NewMenuService(repos MenuRepositoryFactory) *MenuService {
	return &MenuService{repos: repos}
}

// List validates the tenant context and returns the items customers can currently order.
func (s *MenuService) List(ctx context.Context, t *RequestTenant) ([]MenuItem, error) {
	if t == nil || t.DB == nil {
		return nil, ErrTenantMissing
	}

	items, err := s.repos(t.DB).List(ctx)
	if err != nil {
		return nil, err
	}

	available := make([]MenuItem, 0, len(items))
	for _, item := range items {
		if item.Available {
			available = append(available, item)
		}
	}

	return available, nil
}
