package app

import (
	"context"
	"log"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/handler"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
)

const healthPingTimeout = 2 * time.Second

// Pinger is satisfied by *sql.DB; it lets tests stub the master connection.
type Pinger interface {
	PingContext(ctx context.Context) error
}

func New(
	master Pinger,
	resolver middleware.Resolver,
	menuServices handler.MenuServiceProvider,
) *fiber.App {
	app := fiber.New()
	app.Use(middleware.RequestLogger())

	app.Get("/health", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), healthPingTimeout)
		defer cancel()

		if err := master.PingContext(ctx); err != nil {
			log.Printf("health check: master database ping failed: %v", err)

			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "unavailable",
				"master": "down",
			})
		}

		return c.JSON(fiber.Map{
			"status": "ok",
			"master": "up",
		})
	})

	// Everything registered below this line requires a valid X-Tenant-Code.
	// /health is registered above, so it works without the header.
	app.Use(middleware.Tenant(resolver))

	app.Get("/tenant", handler.NewTenantHandler().Get)
	app.Get("/menu-items", handler.NewMenuHandler(menuServices).List)

	return app
}

// fiber:context-methods migrated
