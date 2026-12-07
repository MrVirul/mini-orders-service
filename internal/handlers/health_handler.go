package handler

import (
	"context"
	"log"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

// HealthChecker defines the health service operations used by HealthHandler.
type HealthChecker interface {
	Check(ctx context.Context) (service.HealthStatus, error)
}

type HealthHandler struct {
	service HealthChecker
}

func NewHealthHandler(svc HealthChecker) *HealthHandler {
	return &HealthHandler{service: svc}
}

func (h *HealthHandler) Check(c fiber.Ctx) error {
	status, err := h.service.Check(c.Context())
	if err != nil {
		log.Printf("health check: master database ping failed: %v", err)
		return c.Status(fiber.StatusServiceUnavailable).JSON(status)
	}

	return c.JSON(status)
}
