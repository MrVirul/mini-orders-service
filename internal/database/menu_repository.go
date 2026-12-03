package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

// MenuRepository implements service.MenuRepository against a tenant database.
type MenuRepository struct {
	db *sql.DB
}

var _ service.MenuRepository = (*MenuRepository)(nil)

func NewMenuRepository(db *sql.DB) *MenuRepository {
	return &MenuRepository{db: db}
}

// List returns every menu item for the tenant. Deciding which items are
// orderable is business logic and lives in service.MenuService.
func (r *MenuRepository) List(ctx context.Context) ([]service.MenuItem, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, description, price_minor, is_available
		   FROM menu_items
		  ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query menu items: %w", err)
	}
	defer rows.Close()

	items := []service.MenuItem{}
	for rows.Next() {
		var it service.MenuItem
		if err := rows.Scan(
			&it.ID,
			&it.Name,
			&it.Description,
			&it.PriceMinor,
			&it.Available,
		); err != nil {
			return nil, fmt.Errorf("scan menu item: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate menu items: %w", err)
	}
	return items, nil
}
