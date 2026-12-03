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

// MenuLister defines the menu service operations used by MenuHandler.
type MenuLister interface {
	List(ctx context.Context, t *service.RequestTenant) ([]service.MenuItem, error)
}

type MenuHandler struct {
	service MenuLister
}

func NewMenuHandler(svc MenuLister) *MenuHandler {
	return &MenuHandler{service: svc}
}

func (h *MenuHandler) List(c fiber.Ctx) error {
	t, _ := middleware.TenantFrom(c)

	items, err := h.service.List(c.Context(), t)
	if err != nil {
		if errors.Is(err, service.ErrTenantMissing) {
			return httpx.WrapError(fiber.StatusInternalServerError,
				"internal_error", "Tenant missing from request context", err)
		}
		tenantCode := ""
		if t != nil {
			tenantCode = t.Code
		}
		return httpx.WrapError(fiber.StatusInternalServerError,
			"internal_error", "Could not load menu",
			fmt.Errorf("list menu items (tenant_code=%q): %w", tenantCode, err))
	}

	return c.JSON(fiber.Map{"items": items})
}

// fiber:context-methods migrated
