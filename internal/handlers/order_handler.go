package handler

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

// OrderCreator defines the order service operations used by OrderHandler.
type OrderCreator interface {
	Create(ctx context.Context, t *service.RequestTenant, req service.CreateOrderRequest) (*service.Order, error)
}

type OrderHandler struct {
	service OrderCreator
}

func NewOrderHandler(svc OrderCreator) *OrderHandler {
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
		return createOrderError(t, err)
	}

	return c.Status(fiber.StatusCreated).JSON(order)
}

func createOrderError(t *service.RequestTenant, err error) error {
	var validationErr *service.OrderValidationError
	var itemErr *service.MenuItemError

	switch {
	case errors.Is(err, service.ErrTenantMissing):
		return httpx.WrapError(fiber.StatusInternalServerError,
			"internal_error", "Tenant missing from request context", err)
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
			"internal_error", "Could not create order",
			fmt.Errorf("create order (tenant_code=%q): %w", tenantCode, err))
	}
}
