package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrTenantCodeMissing is returned when the provided tenant code is empty.
	ErrTenantCodeMissing = errors.New("tenant code is missing")
	// ErrTenantMissing is returned when a request lacks a resolved tenant context.
	ErrTenantMissing = errors.New("tenant missing from request context")
	// ErrTenantNotFound is returned when no tenant has the given code.
	ErrTenantNotFound = errors.New("tenant not found")
	// ErrTenantInactive is returned when the tenant exists but is suspended.
	ErrTenantInactive = errors.New("tenant is inactive")
	// ErrTenantDBUnavailable is returned when the tenant's database pool cannot be reached.
	ErrTenantDBUnavailable = errors.New("tenant database unavailable")
)

// Tenant is one row of the master registry: where a tenant's database lives.
type Tenant struct {
	ID           uint64
	Code         string
	SiteName     string
	Host         string
	Port         string
	DatabaseName string
	Username     string
	// Password is the tenant database credential. It is never serialized.
	Password string `json:"-"`
	Currency string
	IsActive bool
}

// String omits the password so a Tenant is safe to log with %v or %+v.
func (t Tenant) String() string {
	return fmt.Sprintf("Tenant{Code: %q, Database: %q}", t.Code, t.DatabaseName)
}

// RequestTenant holds the safe tenant metadata and database pool attached to a request.
type RequestTenant struct {
	Code     string
	SiteName string
	Currency string
	DB       *sql.DB
}

// TenantInfo is the public tenant summary returned by GET /tenant.
type TenantInfo struct {
	Code     string `json:"code"`
	SiteName string `json:"site_name"`
	Currency string `json:"currency"`
}

// TenantRepository loads tenant registry entries from the master database.
type TenantRepository interface {
	FindByCode(ctx context.Context, code string) (*Tenant, error)
}

// TenantPoolProvider returns a ready connection pool for a tenant's database.
type TenantPoolProvider interface {
	Get(ctx context.Context, t *Tenant) (*sql.DB, error)
}

type TenantService struct {
	repo  TenantRepository
	pools TenantPoolProvider
}

func NewTenantService(repo TenantRepository, pools TenantPoolProvider) *TenantService {
	return &TenantService{repo: repo, pools: pools}
}

func (s *TenantService) Resolve(ctx context.Context, code string) (*RequestTenant, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, ErrTenantCodeMissing
	}

	t, err := s.repo.FindByCode(ctx, code) // ErrTenantNotFound comes straight through
	if err != nil {
		return nil, err
	}
	if !t.IsActive {
		return nil, ErrTenantInactive
	}

	db, err := s.pools.Get(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTenantDBUnavailable, err)
	}
	return &RequestTenant{Code: t.Code, SiteName: t.SiteName, Currency: t.Currency, DB: db}, nil
}

// GetInfo validates the resolved tenant context and returns its public summary.
func (s *TenantService) GetInfo(t *RequestTenant) (TenantInfo, error) {
	if t == nil {
		return TenantInfo{}, ErrTenantMissing
	}
	return TenantInfo{
		Code:     t.Code,
		SiteName: t.SiteName,
		Currency: t.Currency,
	}, nil
}
