package handler

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

// OrderService defines the order operations used by OrderHandler.
type OrderService interface {
	Create(ctx context.Context, t *service.RequestTenant, req service.CreateOrderRequest) (*service.Order, error)
	Get(ctx context.Context, t *service.RequestTenant, id int64) (*service.Order, error)
	List(ctx context.Context, t *service.RequestTenant, opts service.ListOrdersOptions) ([]service.Order, error)
}

type OrderHandler struct {
	service OrderService
}

func NewOrderHandler(svc OrderService) *OrderHandler {
	return &OrderHandler{service: svc}
}

func (h *OrderHandler) Create(c fiber.Ctx) error {
	t, _ := middleware.TenantFrom(c)

	var req service.CreateOrderRequest
	if err := c.Bind().JSON(&req); err != nil {
		return httpx.WrapError(fiber.StatusBadRequest,
			"invalid_json", "Invalid request body", err)
	}

	order, err := h.service.Create(c.Context(), t, req)
	if err != nil {
		return orderError(t, err, "Could not create order")
	}

	return c.Status(fiber.StatusCreated).JSON(order)
}

func (h *OrderHandler) Get(c fiber.Ctx) error {
	t, _ := middleware.TenantFrom(c)

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return httpx.NewError(fiber.StatusBadRequest,
			"invalid_order_id", "Order id must be a positive integer")
	}

	order, err := h.service.Get(c.Context(), t, id)
	if err != nil {
		return orderError(t, err, "Could not load order")
	}

	return c.JSON(order)
}

func (h *OrderHandler) List(c fiber.Ctx) error {
	t, _ := middleware.TenantFrom(c)

	opts, err := parseListOrdersOptions(c)
	if err != nil {
		return orderError(t, err, "Could not load orders")
	}

	orders, err := h.service.List(c.Context(), t, opts)
	if err != nil {
		return orderError(t, err, "Could not load orders")
	}

	return c.JSON(fiber.Map{
		"items":  orders,
		"limit":  opts.Limit,
		"offset": opts.Offset,
	})
}

func parseListOrdersOptions(c fiber.Ctx) (service.ListOrdersOptions, error) {
	opts := service.ListOrdersOptions{
		Status: c.Query("status"),
		Limit:  service.DefaultOrderListLimit,
	}

	if raw := c.Query("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			return opts, &service.OrderValidationError{Message: "limit must be an integer"}
		}
		opts.Limit = limit
	}

	if raw := c.Query("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil {
			return opts, &service.OrderValidationError{Message: "offset must be an integer"}
		}
		opts.Offset = offset
	}

	return opts.Normalize()
}

func orderError(t *service.RequestTenant, err error, fallbackMessage string) error {
	var validationErr *service.OrderValidationError
	var itemErr *service.MenuItemError

	switch {
	case errors.Is(err, service.ErrTenantMissing):
		return httpx.WrapError(fiber.StatusInternalServerError,
			"internal_error", "Tenant missing from request context", err)
	case errors.Is(err, service.ErrOrderNotFound):
		return httpx.WrapError(fiber.StatusNotFound,
			"order_not_found", "Order not found", err)
	case errors.As(err, &validationErr):
		return httpx.WrapError(fiber.StatusBadRequest,
			"validation_error", validationErr.Error(), err)
	case errors.As(err, &itemErr):
		return httpx.WrapError(fiber.StatusUnprocessableEntity,
			itemErr.Code(), itemErr.Error(), err)
	default:
		tenantCode := ""
		if t != nil {
			tenantCode = t.Code
		}
		return httpx.WrapError(fiber.StatusInternalServerError,
			"internal_error", fallbackMessage,
			fmt.Errorf("%s (tenant_code=%q): %w", fallbackMessage, tenantCode, err))
	}
}
