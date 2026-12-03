package handler

import (
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
)

type TenantHandler struct{}

func NewTenantHandler() *TenantHandler { return &TenantHandler{} }

func (h *TenantHandler) Get(c fiber.Ctx) error {
	t, ok := middleware.TenantFrom(c)
	if !ok {
		return httpx.Error(c, fiber.StatusInternalServerError,
			"internal_error", "Tenant missing from request context")
	}
	return c.JSON(fiber.Map{
		"code":      t.Code,
		"site_name": t.SiteName,
		"currency":  t.Currency,
	})
}
