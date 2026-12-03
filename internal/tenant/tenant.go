package tenant

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is returned when no tenant has the given code.
	ErrNotFound = errors.New("tenant not found")
	// ErrInactive is returned when the tenant exists but is suspended.
	ErrInactive = errors.New("tenant is inactive")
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
