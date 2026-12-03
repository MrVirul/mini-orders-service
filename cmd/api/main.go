package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MrVirul/mini-orders-service/internal/app"
	"github.com/MrVirul/mini-orders-service/internal/config"
	"github.com/MrVirul/mini-orders-service/internal/database"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

const (
	port            = "3000"
	shutdownTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("fatal: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	db, err := database.Connect(cfg.MasterDSN)
	if err != nil {
		return fmt.Errorf("connect to master database: %w", err)
	}
	defer db.Close()

	log.Println("connected to master database")

	pools := database.NewPoolManager()
	defer pools.Close()

	healthSvc := service.NewHealthService(db)
	tenantSvc := service.NewTenantService(database.NewTenantRepository(db), pools)
	menuSvc := service.NewMenuService(func(db *sql.DB) service.MenuRepository {
		return database.NewMenuRepository(db)
	})

	srv := app.New(healthSvc, tenantSvc, menuSvc)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	errCh := make(chan error, 1)

	go func() {
		errCh <- srv.Listen(":" + port)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("server error: %w", err)
		}
		return nil

	case <-ctx.Done():
		log.Println("shutdown signal received")

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			shutdownTimeout,
		)
		defer cancel()

		if err := srv.ShutdownWithContext(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown failed: %w", err)
		}

		log.Println("server stopped cleanly")
		return nil
	}
}
