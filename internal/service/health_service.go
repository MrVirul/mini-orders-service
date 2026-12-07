package service

import (
	"context"
	"time"
)

const defaultHealthPingTimeout = 2 * time.Second

// Pinger is satisfied by *sql.DB; it lets tests stub the master connection.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// HealthStatus is the health check result returned to callers.
type HealthStatus struct {
	Status string `json:"status"`
	Master string `json:"master"`
}

type HealthService struct {
	master  Pinger
	timeout time.Duration
}

func NewHealthService(master Pinger) *HealthService {
	return &HealthService{
		master:  master,
		timeout: defaultHealthPingTimeout,
	}
}

// Check verifies master database connectivity and returns the service health status.
func (s *HealthService) Check(ctx context.Context) (HealthStatus, error) {
	pingCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if err := s.master.PingContext(pingCtx); err != nil {
		return HealthStatus{
			Status: "unavailable",
			Master: "down",
		}, err
	}

	return HealthStatus{
		Status: "ok",
		Master: "up",
	}, nil
}
