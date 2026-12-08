package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MrVirul/mini-orders-service/internal/service"
)

const findByCodeQuery = `
SELECT id, x_tenant_code, site_name, host, port, database_name,
       username, password, currency, is_active
FROM tenants
WHERE x_tenant_code = ?`

// TenantRepository implements service.TenantRepository against the master database.
type TenantRepository struct {
	db *sql.DB
}

var _ service.TenantRepository = (*TenantRepository)(nil)

func NewTenantRepository(db *sql.DB) *TenantRepository {
	return &TenantRepository{db: db}
}

// FindByCode looks up a tenant by its X-Tenant-Code value. It returns
// service.ErrTenantNotFound when no row matches; deciding whether the tenant may use
// the service is business logic and lives in service.TenantService.
func (r *TenantRepository) FindByCode(ctx context.Context, code string) (*service.Tenant, error) {
	var t service.Tenant

	err := r.db.QueryRowContext(ctx, findByCodeQuery, code).Scan(
		&t.ID,
		&t.Code,
		&t.SiteName,
		&t.Host,
		&t.Port,
		&t.DatabaseName,
		&t.Username,
		&t.Password,
		&t.Currency,
		&t.IsActive,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, service.ErrTenantNotFound
	case err != nil:
		return nil, fmt.Errorf("find tenant by code: %w", err)
	}

	return &t, nil
}
