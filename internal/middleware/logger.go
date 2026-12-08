package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
)

// RequestLogger logs one line per request. It runs before Tenant so it also
// records rejected requests; any error returned by downstream middleware or
// handlers is delegated to Fiber's ErrorHandler before logging so the recorded
// status code matches the final HTTP response. No headers, bodies or credentials.
func RequestLogger() fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		if err != nil {
			if handlerErr := c.App().ErrorHandler(c, err); handlerErr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		tenantCode := ""
		if t, ok := TenantFrom(c); ok {
			tenantCode = t.Code
		}
		slog.Info("request",
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"duration_ms", time.Since(start).Milliseconds(),
			"tenant_code", tenantCode,
		)
		return nil
	}
}
