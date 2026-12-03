package handler

import (
	"context"
	"errors"
	"log/slog"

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
			return httpx.Error(c, fiber.StatusInternalServerError,
				"internal_error", "Tenant missing from request context")
		}
		tenantCode := ""
		if t != nil {
			tenantCode = t.Code
		}
		slog.Error("list menu items failed", "tenant_code", tenantCode, "error", err)
		return httpx.Error(c, fiber.StatusInternalServerError,
			"internal_error", "Could not load menu")
	}

	return c.JSON(fiber.Map{"items": items})
}

// fiber:context-methods migrated
