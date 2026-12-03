package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MrVirul/mini-orders-service/internal/tenant"
)

const findByCodeQuery = `
SELECT id, x_tenant_code, site_name, host, port, database_name,
       username, password, currency, is_active
FROM tenants
WHERE x_tenant_code = ?`

// TenantRepository implements tenant.Finder against the master database.
type TenantRepository struct {
	db *sql.DB
}

var _ tenant.Finder = (*TenantRepository)(nil)

func NewTenantRepository(db *sql.DB) *TenantRepository {
	return &TenantRepository{db: db}
}

// FindByCode looks up a tenant by its X-Tenant-Code value. It returns
// tenant.ErrNotFound when no row matches; deciding whether the tenant may use
// the service is business logic and lives in tenant.Service.
func (r *TenantRepository) FindByCode(ctx context.Context, code string) (*tenant.Tenant, error) {
	var t tenant.Tenant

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
		return nil, tenant.ErrNotFound
	case err != nil:
		return nil, fmt.Errorf("find tenant by code: %w", err)
	}

	return &t, nil
}
