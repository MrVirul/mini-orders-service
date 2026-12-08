package handler

import (
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

// TenantInfoProvider defines the tenant service operations used by TenantHandler.
type TenantInfoProvider interface {
	GetInfo(t *service.RequestTenant) (service.TenantInfo, error)
}

type TenantHandler struct {
	service TenantInfoProvider
}

func NewTenantHandler(svc TenantInfoProvider) *TenantHandler {
	return &TenantHandler{service: svc}
}

func (h *TenantHandler) Get(c fiber.Ctx) error {
	t, _ := middleware.TenantFrom(c)

	info, err := h.service.GetInfo(t)
	if err != nil {
		return httpx.WrapError(fiber.StatusInternalServerError,
			"internal_error", "Tenant missing from request context", err)
	}

	return c.JSON(info)
}
