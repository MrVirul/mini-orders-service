package service

import "context"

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

type MenuService struct {
	repo MenuRepository
}

func NewMenuService(repo MenuRepository) *MenuService {
	return &MenuService{repo: repo}
}

// List returns the items customers can currently order.
func (s *MenuService) List(ctx context.Context) ([]MenuItem, error) {
	items, err := s.repo.List(ctx)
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
