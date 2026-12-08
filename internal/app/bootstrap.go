package app

import (
	"database/sql"
	"fmt"
	"log"

	"github.com/gofiber/fiber/v3"

	"github.com/MrVirul/mini-orders-service/internal/config"
	"github.com/MrVirul/mini-orders-service/internal/database"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

// Application holds the initialized HTTP server and the resources that must be
// closed on shutdown.
type Application struct {
	Server *fiber.App
	db     *sql.DB
	pools  *database.PoolManager
}

// Bootstrap runs startup checks (config loading and master database connectivity)
// and wires the repositories, services, and HTTP server.
func Bootstrap() (*Application, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	db, err := database.Connect(cfg.MasterDSN)
	if err != nil {
		return nil, fmt.Errorf("connect to master database: %w", err)
	}

	log.Println("connected to master database")

	pools := database.NewPoolManager()

	healthSvc := service.NewHealthService(db)
	tenantSvc := service.NewTenantService(database.NewTenantRepository(db), pools)
	menuSvc := service.NewMenuService(func(db *sql.DB) service.MenuRepository {
		return database.NewMenuRepository(db)
	})
	orderSvc := service.NewOrderService(func(db *sql.DB) service.OrderRepository {
		return database.NewOrderRepository(db)
	})

	return &Application{
		Server: New(healthSvc, tenantSvc, menuSvc, orderSvc),
		db:     db,
		pools:  pools,
	}, nil
}

// Close releases database pools opened during bootstrap.
func (a *Application) Close() {
	if a.pools != nil {
		a.pools.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}
