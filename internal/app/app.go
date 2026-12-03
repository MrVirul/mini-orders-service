package app

import (
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/handlers"
	"github.com/MrVirul/mini-orders-service/internal/middleware"
)

func New(
	healthService handler.HealthChecker,
	tenantService handler.TenantService,
	menuService handler.MenuLister,
) *fiber.App {
	app := fiber.New()
	app.Use(middleware.RequestLogger())

	handler.NewHTTPServer(app, healthService, tenantService, menuService).RegisterRoutes()

	return app
}
