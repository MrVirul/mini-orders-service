package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

const insertOrderQuery = `
INSERT INTO orders
    (order_number, customer_name, customer_phone, order_type, status, total_minor, notes, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

const updateOrderNumberQuery = `UPDATE orders SET order_number = ? WHERE id = ?`

const insertOrderItemQuery = `
INSERT INTO order_items
    (order_id, menu_item_id, item_name, unit_price_minor, quantity, line_total_minor)
VALUES (?, ?, ?, ?, ?, ?)`

// OrderRepository implements service.OrderRepository against a tenant database.
type OrderRepository struct {
	db *sql.DB
}

var _ service.OrderRepository = (*OrderRepository)(nil)

func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

// FindMenuItems reads the current name, price and availability for the requested
// menu item ids. The service uses the result to build the order snapshot.
func (r *OrderRepository) FindMenuItems(ctx context.Context, ids []int64) ([]service.MenuItem, error) {
	if len(ids) == 0 {
		return []service.MenuItem{}, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, price_minor, is_available
		   FROM menu_items
		  WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("query menu items by id: %w", err)
	}
	defer rows.Close()

	items := []service.MenuItem{}
	for rows.Next() {
		var item service.MenuItem
		if err := rows.Scan(&item.ID, &item.Name, &item.PriceMinor, &item.Available); err != nil {
			return nil, fmt.Errorf("scan menu item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate menu items: %w", err)
	}
	return items, nil
}

// Create inserts the order and all of its lines in one transaction. The order
// number depends on the auto-increment id, so the row is first inserted with a
// unique temporary number and updated once MySQL has assigned the id.
func (r *OrderRepository) Create(ctx context.Context, order service.NewOrder) (*service.CreatedOrder, error) {
	tempNumber, err := temporaryOrderNumber()
	if err != nil {
		return nil, fmt.Errorf("generate temporary order number: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create order transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	res, err := tx.ExecContext(ctx, insertOrderQuery,
		tempNumber,
		order.CustomerName,
		order.CustomerPhone,
		order.OrderType,
		service.OrderStatusPending,
		order.TotalMinor,
		order.Notes,
		order.CreatedAt,
		order.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read new order id: %w", err)
	}

	orderNumber := fmt.Sprintf("ORD-%04d", id)
	res, err = tx.ExecContext(ctx, updateOrderNumberQuery, orderNumber, id)
	if err != nil {
		return nil, fmt.Errorf("set order number: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("read order number update result: %w", err)
	}
	if affected != 1 {
		return nil, fmt.Errorf("set order number: updated %d rows, want 1", affected)
	}

	for _, item := range order.Items {
		if _, err := tx.ExecContext(ctx, insertOrderItemQuery,
			id,
			item.MenuItemID,
			item.ItemName,
			item.UnitPriceMinor,
			item.Quantity,
			item.LineTotalMinor,
		); err != nil {
			return nil, fmt.Errorf("insert order item (menu_item_id=%d): %w", item.MenuItemID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create order transaction: %w", err)
	}

	return &service.CreatedOrder{
		ID:          id,
		OrderNumber: orderNumber,
		Status:      service.OrderStatusPending,
		CreatedAt:   order.CreatedAt,
	}, nil
}

// temporaryOrderNumber fills the NOT NULL UNIQUE order_number column before the
// final id-based number exists. It is replaced inside the same transaction.
func temporaryOrderNumber() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "TMP-" + hex.EncodeToString(b[:]), nil
}
