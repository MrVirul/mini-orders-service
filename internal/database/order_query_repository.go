package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

const selectOrderColumns = `
	id, order_number, status, order_type, customer_name, total_minor, notes, created_at`

// FindByID returns one order and its lines from the tenant database.
func (r *OrderRepository) FindByID(ctx context.Context, id int64) (*service.Order, error) {
	var order service.Order
	err := r.db.QueryRowContext(ctx,
		`SELECT`+selectOrderColumns+`
		   FROM orders
		  WHERE id = ?`, id).
		Scan(
			&order.ID,
			&order.OrderNumber,
			&order.Status,
			&order.OrderType,
			&order.CustomerName,
			&order.TotalMinor,
			&order.Notes,
			&order.CreatedAt,
		)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, service.ErrOrderNotFound
	case err != nil:
		return nil, fmt.Errorf("find order by id: %w", err)
	}

	itemsByOrder, err := r.loadOrderItems(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	order.Items = itemsByOrder[id]
	if order.Items == nil {
		order.Items = []service.OrderItem{}
	}
	return &order, nil
}

// List returns orders filtered by status, newest first, with their lines.
func (r *OrderRepository) List(ctx context.Context, opts service.ListOrdersOptions) ([]service.Order, error) {
	query := `SELECT` + selectOrderColumns + `
		   FROM orders`
	args := make([]any, 0, 3)
	if opts.Status != "" {
		query += ` WHERE status = ?`
		args = append(args, opts.Status)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, opts.Limit, opts.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := []service.Order{}
	ids := make([]int64, 0)
	for rows.Next() {
		var order service.Order
		if err := rows.Scan(
			&order.ID,
			&order.OrderNumber,
			&order.Status,
			&order.OrderType,
			&order.CustomerName,
			&order.TotalMinor,
			&order.Notes,
			&order.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, order)
		ids = append(ids, order.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}

	itemsByOrder, err := r.loadOrderItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		orders[i].Items = itemsByOrder[orders[i].ID]
		if orders[i].Items == nil {
			orders[i].Items = []service.OrderItem{}
		}
	}
	return orders, nil
}

// loadOrderItems batch-loads the lines for every order in one query.
func (r *OrderRepository) loadOrderItems(ctx context.Context, orderIDs []int64) (map[int64][]service.OrderItem, error) {
	itemsByOrder := make(map[int64][]service.OrderItem, len(orderIDs))
	if len(orderIDs) == 0 {
		return itemsByOrder, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(orderIDs)), ",")
	args := make([]any, len(orderIDs))
	for i, id := range orderIDs {
		args[i] = id
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT order_id, menu_item_id, item_name, unit_price_minor, quantity, line_total_minor
		   FROM order_items
		  WHERE order_id IN (`+placeholders+`)
		  ORDER BY order_id, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID int64
		var item service.OrderItem
		if err := rows.Scan(
			&orderID,
			&item.MenuItemID,
			&item.Name,
			&item.UnitPriceMinor,
			&item.Quantity,
			&item.LineTotalMinor,
		); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		itemsByOrder[orderID] = append(itemsByOrder[orderID], item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate order items: %w", err)
	}
	return itemsByOrder, nil
}
