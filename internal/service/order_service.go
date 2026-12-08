package service

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Order types accepted by POST /orders.
const (
	OrderTypeDineIn   = "DINE_IN"
	OrderTypeTakeaway = "TAKEAWAY"
	OrderTypeDelivery = "DELIVERY"

	OrderStatusPending   = "PENDING"
	OrderStatusConfirmed = "CONFIRMED"
	OrderStatusPreparing = "PREPARING"
	OrderStatusReady     = "READY"
	OrderStatusCompleted = "COMPLETED"
	OrderStatusCancelled = "CANCELLED"
)

// Input limits. They keep one request from creating an unreasonable order and
// keep every value inside the matching database column.
const (
	maxOrderItems         = 100
	maxItemQuantity       = 100
	maxCustomerNameRunes  = 120
	maxCustomerPhoneRunes = 32
	maxNotesRunes         = 500
)

// OrderValidationError reports an invalid field in a create-order request.
type OrderValidationError struct {
	Message string
}

func (e *OrderValidationError) Error() string {
	return e.Message
}

// MenuItemErrorReason explains why an ordered menu item cannot be sold.
type MenuItemErrorReason string

const (
	MenuItemNotFound    MenuItemErrorReason = "not_found"
	MenuItemUnavailable MenuItemErrorReason = "unavailable"
)

// MenuItemError reports a menu item that does not exist in this tenant or is
// currently unavailable. Both cases map to HTTP 422.
type MenuItemError struct {
	MenuItemID int64
	Reason     MenuItemErrorReason
}

func (e *MenuItemError) Error() string {
	if e.Reason == MenuItemNotFound {
		return fmt.Sprintf("menu item %d does not exist", e.MenuItemID)
	}
	return fmt.Sprintf("menu item %d is not available", e.MenuItemID)
}

func (e *MenuItemError) Code() string {
	if e.Reason == MenuItemNotFound {
		return "menu_item_not_found"
	}
	return "menu_item_unavailable"
}

// CreateOrderRequest is the client-supplied body for POST /orders. Prices are
// deliberately absent: the server always looks them up from menu_items.
type CreateOrderRequest struct {
	CustomerName  string                   `json:"customer_name"`
	CustomerPhone *string                  `json:"customer_phone"`
	OrderType     string                   `json:"order_type"`
	Notes         *string                  `json:"notes"`
	Items         []CreateOrderItemRequest `json:"items"`
}

// CreateOrderItemRequest is one requested line. No price is accepted from the
// client, so any price-like field in the JSON body is ignored by the decoder.
type CreateOrderItemRequest struct {
	MenuItemID int64 `json:"menu_item_id"`
	Quantity   int   `json:"quantity"`
}

// NewOrder is the price-resolved order handed to the repository for insertion.
type NewOrder struct {
	CustomerName  string
	CustomerPhone *string
	OrderType     string
	Notes         *string
	TotalMinor    int64
	Items         []NewOrderItem
	CreatedAt     time.Time
}

// NewOrderItem carries the menu snapshot taken when the order is created.
type NewOrderItem struct {
	MenuItemID     int64
	ItemName       string
	UnitPriceMinor int64
	Quantity       int
	LineTotalMinor int64
}

// CreatedOrder is the database-generated part of a newly inserted order.
type CreatedOrder struct {
	ID          int64
	OrderNumber string
	Status      string
	CreatedAt   time.Time
}

// Order is the full order shape returned by the create-order endpoint.
type Order struct {
	ID           int64       `json:"id"`
	OrderNumber  string      `json:"order_number"`
	Status       string      `json:"status"`
	OrderType    string      `json:"order_type"`
	CustomerName string      `json:"customer_name"`
	Notes        *string     `json:"notes"`
	Currency     string      `json:"currency"`
	Items        []OrderItem `json:"items"`
	TotalMinor   int64       `json:"total_minor"`
	CreatedAt    time.Time   `json:"created_at"`
}

// OrderItem is one line of the returned order, including its menu snapshot.
type OrderItem struct {
	MenuItemID     int64  `json:"menu_item_id"`
	Name           string `json:"name"`
	UnitPriceMinor int64  `json:"unit_price_minor"`
	Quantity       int    `json:"quantity"`
	LineTotalMinor int64  `json:"line_total_minor"`
}

// OrderRepository reads menu prices and inserts an order in a tenant database.
type OrderRepository interface {
	FindMenuItems(ctx context.Context, ids []int64) ([]MenuItem, error)
	Create(ctx context.Context, order NewOrder) (*CreatedOrder, error)
	FindByID(ctx context.Context, id int64) (*Order, error)
	List(ctx context.Context, opts ListOrdersOptions) ([]Order, error)
}

// OrderRepositoryFactory builds an OrderRepository bound to a tenant's database.
type OrderRepositoryFactory func(db *sql.DB) OrderRepository

type OrderService struct {
	repos OrderRepositoryFactory
}

func NewOrderService(repos OrderRepositoryFactory) *OrderService {
	return &OrderService{repos: repos}
}

// Create validates the request, resolves every price from the tenant's menu,
// and inserts the order and its lines in one transaction.
func (s *OrderService) Create(ctx context.Context, t *RequestTenant, req CreateOrderRequest) (*Order, error) {
	if t == nil || t.DB == nil {
		return nil, ErrTenantMissing
	}

	if err := normalizeCreateOrder(&req); err != nil {
		return nil, err
	}

	repo := s.repos(t.DB)

	ids := make([]int64, 0, len(req.Items))
	seen := make(map[int64]struct{}, len(req.Items))
	for _, item := range req.Items {
		if _, ok := seen[item.MenuItemID]; ok {
			continue
		}
		seen[item.MenuItemID] = struct{}{}
		ids = append(ids, item.MenuItemID)
	}

	menuItems, err := repo.FindMenuItems(ctx, ids)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]MenuItem, len(menuItems))
	for _, item := range menuItems {
		byID[item.ID] = item
	}

	draft := NewOrder{
		CustomerName:  req.CustomerName,
		CustomerPhone: req.CustomerPhone,
		OrderType:     req.OrderType,
		Notes:         req.Notes,
		Items:         make([]NewOrderItem, 0, len(req.Items)),
		CreatedAt:     time.Now().UTC().Truncate(time.Second),
	}

	var total int64
	for _, item := range req.Items {
		menuItem, ok := byID[item.MenuItemID]
		if !ok {
			return nil, &MenuItemError{MenuItemID: item.MenuItemID, Reason: MenuItemNotFound}
		}
		if !menuItem.Available {
			return nil, &MenuItemError{MenuItemID: item.MenuItemID, Reason: MenuItemUnavailable}
		}

		lineTotal := menuItem.PriceMinor * int64(item.Quantity)
		total += lineTotal
		if total > math.MaxUint32 {
			return nil, &OrderValidationError{Message: "order total is too large"}
		}

		draft.Items = append(draft.Items, NewOrderItem{
			MenuItemID:     menuItem.ID,
			ItemName:       menuItem.Name,
			UnitPriceMinor: menuItem.PriceMinor,
			Quantity:       item.Quantity,
			LineTotalMinor: lineTotal,
		})
	}
	draft.TotalMinor = total

	created, err := repo.Create(ctx, draft)
	if err != nil {
		return nil, err
	}

	items := make([]OrderItem, len(draft.Items))
	for i, item := range draft.Items {
		items[i] = OrderItem{
			MenuItemID:     item.MenuItemID,
			Name:           item.ItemName,
			UnitPriceMinor: item.UnitPriceMinor,
			Quantity:       item.Quantity,
			LineTotalMinor: item.LineTotalMinor,
		}
	}

	return &Order{
		ID:           created.ID,
		OrderNumber:  created.OrderNumber,
		Status:       created.Status,
		OrderType:    req.OrderType,
		CustomerName: req.CustomerName,
		Notes:        req.Notes,
		Currency:     t.Currency,
		Items:        items,
		TotalMinor:   total,
		CreatedAt:    created.CreatedAt,
	}, nil
}

// normalizeCreateOrder trims optional text and validates every field. It
// mutates req so the caller stores exactly what was validated.
func normalizeCreateOrder(req *CreateOrderRequest) error {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	if req.CustomerName == "" {
		return &OrderValidationError{Message: "customer_name is required"}
	}
	if utf8.RuneCountInString(req.CustomerName) > maxCustomerNameRunes {
		return &OrderValidationError{Message: fmt.Sprintf("customer_name must be at most %d characters", maxCustomerNameRunes)}
	}

	switch req.OrderType {
	case OrderTypeDineIn, OrderTypeTakeaway, OrderTypeDelivery:
	default:
		return &OrderValidationError{Message: "order_type must be one of DINE_IN, TAKEAWAY or DELIVERY"}
	}

	req.CustomerPhone = normalizeOptionalText(req.CustomerPhone)
	if req.CustomerPhone != nil && utf8.RuneCountInString(*req.CustomerPhone) > maxCustomerPhoneRunes {
		return &OrderValidationError{Message: fmt.Sprintf("customer_phone must be at most %d characters", maxCustomerPhoneRunes)}
	}

	req.Notes = normalizeOptionalText(req.Notes)
	if req.Notes != nil && utf8.RuneCountInString(*req.Notes) > maxNotesRunes {
		return &OrderValidationError{Message: fmt.Sprintf("notes must be at most %d characters", maxNotesRunes)}
	}

	if len(req.Items) == 0 {
		return &OrderValidationError{Message: "items must contain at least one item"}
	}
	if len(req.Items) > maxOrderItems {
		return &OrderValidationError{Message: fmt.Sprintf("items must contain at most %d items", maxOrderItems)}
	}

	for i, item := range req.Items {
		if item.MenuItemID <= 0 {
			return &OrderValidationError{Message: fmt.Sprintf("items[%d].menu_item_id must be a positive integer", i)}
		}
		if item.Quantity < 1 {
			return &OrderValidationError{Message: fmt.Sprintf("items[%d].quantity must be at least 1", i)}
		}
		if item.Quantity > maxItemQuantity {
			return &OrderValidationError{Message: fmt.Sprintf("items[%d].quantity must be at most %d", i, maxItemQuantity)}
		}
	}

	return nil
}

func normalizeOptionalText(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
