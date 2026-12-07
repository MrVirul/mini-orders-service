package handler

import (
	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/middleware"
)

// TenantService combines tenant resolution (for middleware) and tenant info lookup (for handlers).
type TenantService interface {
	middleware.Resolver
	TenantInfoProvider
}

// HTTPServer owns every route registered on the application router.
type HTTPServer struct {
	router        fiber.Router
	healthHandler fiber.Handler
	tenantHandler fiber.Handler
	menuHandler   fiber.Handler
	orderHandler  *OrderHandler
	resolver      middleware.Resolver
}

func NewHTTPServer(
	router fiber.Router,
	healthService HealthChecker,
	tenantService TenantService,
	menuService MenuLister,
	orderService OrderService,
) HTTPServer {
	return HTTPServer{
		router:        router,
		healthHandler: NewHealthHandler(healthService).Check,
		tenantHandler: NewTenantHandler(tenantService).Get,
		menuHandler:   NewMenuHandler(menuService).List,
		orderHandler:  NewOrderHandler(orderService),
		resolver:      tenantService,
	}
}

func (s HTTPServer) RegisterRoutes() {
	s.router.Get("/health", s.healthHandler)

	// Everything registered below this line requires a valid X-Tenant-Code.
	// /health is registered above, so it works without the header.
	s.router.Use(middleware.Tenant(s.resolver))

	s.router.Get("/tenant", s.tenantHandler)
	s.router.Get("/menu-items", s.menuHandler)
	s.router.Post("/orders", s.orderHandler.Create)
	s.router.Get("/orders/:id", s.orderHandler.Get)
	s.router.Get("/orders", s.orderHandler.List)
}
