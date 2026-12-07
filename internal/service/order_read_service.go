package service

import (
	"context"
	"errors"
	"strings"
)

// ErrOrderNotFound means the id does not exist in the current tenant database.
var ErrOrderNotFound = errors.New("order not found")

const (
	DefaultOrderListLimit = 20
	MaxOrderListLimit     = 100
)

var validOrderStatuses = map[string]struct{}{
	OrderStatusPending:   {},
	OrderStatusConfirmed: {},
	OrderStatusPreparing: {},
	OrderStatusReady:     {},
	OrderStatusCompleted: {},
	OrderStatusCancelled: {},
}

// ListOrdersOptions carries the validated query parameters for GET /orders.
type ListOrdersOptions struct {
	Status string
	Limit  int
	Offset int
}

// Normalize applies the default limit, caps the maximum page size, and rejects
// an unknown status or negative pagination values.
func (o ListOrdersOptions) Normalize() (ListOrdersOptions, error) {
	o.Status = strings.TrimSpace(o.Status)
	if o.Status != "" {
		if _, ok := validOrderStatuses[o.Status]; !ok {
			return o, &OrderValidationError{Message: "status is not a valid order status"}
		}
	}

	if o.Limit == 0 {
		o.Limit = DefaultOrderListLimit
	}
	if o.Limit < 0 {
		return o, &OrderValidationError{Message: "limit must be at least 1"}
	}
	if o.Limit > MaxOrderListLimit {
		o.Limit = MaxOrderListLimit
	}

	if o.Offset < 0 {
		return o, &OrderValidationError{Message: "offset must be zero or greater"}
	}

	return o, nil
}

// Get returns one order and its lines from the request's tenant database.
func (s *OrderService) Get(ctx context.Context, t *RequestTenant, id int64) (*Order, error) {
	if t == nil || t.DB == nil {
		return nil, ErrTenantMissing
	}
	if id <= 0 {
		return nil, ErrOrderNotFound
	}

	order, err := s.repos(t.DB).FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	order.Currency = t.Currency
	return order, nil
}

// List returns orders from the request's tenant database, newest first.
func (s *OrderService) List(ctx context.Context, t *RequestTenant, opts ListOrdersOptions) ([]Order, error) {
	if t == nil || t.DB == nil {
		return nil, ErrTenantMissing
	}

	opts, err := opts.Normalize()
	if err != nil {
		return nil, err
	}

	orders, err := s.repos(t.DB).List(ctx, opts)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		orders[i].Currency = t.Currency
	}
	if orders == nil {
		orders = []Order{}
	}
	return orders, nil
}
