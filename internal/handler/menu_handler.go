package handler

import (
	"database/sql"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

// MenuServiceProvider builds a menu service bound to one tenant's database.
type MenuServiceProvider func(db *sql.DB) *service.MenuService

type MenuHandler struct {
	services MenuServiceProvider
}

func NewMenuHandler(services MenuServiceProvider) *MenuHandler {
	return &MenuHandler{services: services}
}

func (h *MenuHandler) List(c fiber.Ctx) error {
	t, ok := middleware.TenantFrom(c)
	if !ok || t.DB == nil {
		return httpx.Error(c, fiber.StatusInternalServerError,
			"internal_error", "Tenant missing from request context")
	}

	items, err := h.services(t.DB).List(c.Context())
	if err != nil {
		slog.Error("list menu items failed", "tenant_code", t.Code, "error", err)
		return httpx.Error(c, fiber.StatusInternalServerError,
			"internal_error", "Could not load menu")
	}
	return c.JSON(fiber.Map{"items": items})
}

// fiber:context-methods migrated
