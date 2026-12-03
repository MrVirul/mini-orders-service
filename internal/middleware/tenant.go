package middleware

import (
	"context"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/utils/v2"

	"github.com/MrVirul/mini-orders-service/internal/httpx"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

const localsKey = "tenant"

type Resolver interface {
	Resolve(ctx context.Context, code string) (*service.RequestTenant, error)
}

func Tenant(r Resolver) fiber.Handler {
	return func(c fiber.Ctx) error {
		// copy the header: Fiber reuses this memory after the request ends
		code := utils.CopyString(c.Get("X-Tenant-Code"))

		t, err := r.Resolve(c.RequestCtx(), code)
		switch {
		case err == nil:
			// fine, continue below
		case errors.Is(err, service.ErrTenantCodeMissing):
			return httpx.Error(c, fiber.StatusBadRequest,
				"tenant_header_missing", "Missing X-Tenant-Code header")
		case errors.Is(err, service.ErrTenantNotFound), errors.Is(err, service.ErrTenantInactive):
			return httpx.Error(c, fiber.StatusUnauthorized,
				"tenant_unknown", "Unknown tenant")
		default:
			slog.Error("tenant resolve failed", "tenant_code", code, "error", err)
			return httpx.Error(c, fiber.StatusServiceUnavailable,
				"service_unavailable", "Service temporarily unavailable")
		}

		c.Locals(localsKey, t)
		return c.Next()
	}
}

func TenantFrom(c fiber.Ctx) (*service.RequestTenant, bool) {
	t, ok := c.Locals(localsKey).(*service.RequestTenant)
	return t, ok
}

// fiber:context-methods migrated
