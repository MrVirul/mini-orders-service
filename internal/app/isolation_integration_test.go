package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"

	"github.com/MrVirul/mini-orders-service/internal/database"
	"github.com/MrVirul/mini-orders-service/internal/service"
)

const (
	isolationTenantA = "pizza_palace"
	isolationTenantB = "sushi_house"
)

// isolationEnv is one bootstrapped application, started on a real TCP port and
// backed by the Docker MySQL tenant databases.
type isolationEnv struct {
	app     *Application
	baseURL string
	tenants map[string]*sql.DB
	prefix  string
	client  *http.Client
}

func newIsolationEnv(t *testing.T) *isolationEnv {
	t.Helper()

	loadIsolationEnvFile()

	application, err := Bootstrap()
	if err != nil {
		skipOrFailIntegration(t, "integration database unavailable: %v", err)
	}
	t.Cleanup(application.Close)

	tenants := openIsolationTenantDBs(t, application)
	prefix := fmt.Sprintf("isolation-%d-", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanupIsolationOrders(t, tenants, prefix)
	})

	return &isolationEnv{
		app:     application,
		baseURL: startIsolationServer(t, application.Server),
		tenants: tenants,
		prefix:  prefix,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func loadIsolationEnvFile() {
	for _, path := range []string{"../../.env", ".env"} {
		if err := godotenv.Load(path); err == nil {
			return
		}
	}
}

func skipOrFailIntegration(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("INTEGRATION_REQUIRED") == "1" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

func openIsolationTenantDBs(t *testing.T, application *Application) map[string]*sql.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := application.db.QueryContext(ctx,
		`SELECT x_tenant_code, host, port, database_name, username, password
		   FROM tenants
		  WHERE x_tenant_code IN (?, ?)`,
		isolationTenantA, isolationTenantB)
	if err != nil {
		skipOrFailIntegration(t, "query tenant registry: %v", err)
	}
	defer rows.Close()

	dbs := make(map[string]*sql.DB, 2)
	for rows.Next() {
		var code, host, port, databaseName, username, password string
		if err := rows.Scan(&code, &host, &port, &databaseName, &username, &password); err != nil {
			t.Fatalf("scan tenant registry: %v", err)
		}

		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&loc=UTC&timeout=3s",
			username, password, host, port, databaseName)
		db, err := database.Connect(dsn)
		if err != nil {
			skipOrFailIntegration(t, "connect to tenant %s: %v", code, err)
		}
		t.Cleanup(func() {
			_ = db.Close()
		})
		dbs[code] = db
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tenant registry: %v", err)
	}
	if len(dbs) != 2 {
		t.Fatalf("tenant DBs = %v, want %s and %s", dbs, isolationTenantA, isolationTenantB)
	}
	return dbs
}

func startIsolationServer(t *testing.T, app *fiber.App) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	started := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Listener(ln, fiber.ListenConfig{
			DisableStartupMessage: true,
			BeforeServeFunc: func(*fiber.App) error {
				close(started)
				return nil
			},
		})
	}()

	select {
	case <-started:
	case err := <-errCh:
		t.Fatalf("start isolation test server: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("isolation test server did not start")
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.ShutdownWithContext(ctx); err != nil {
			t.Errorf("shutdown isolation test server: %v", err)
		}
		select {
		case <-errCh:
		case <-time.After(5 * time.Second):
			t.Error("isolation test server did not stop")
		}
	})

	return "http://" + ln.Addr().String()
}

func (e *isolationEnv) do(t *testing.T, method, path, tenantCode, body string) (int, []byte) {
	t.Helper()
	status, raw, err := e.request(method, path, tenantCode, body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return status, raw
}

func (e *isolationEnv) request(method, path, tenantCode, body string) (int, []byte, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	req, err := http.NewRequest(method, e.baseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if tenantCode != "" {
		req.Header.Set("X-Tenant-Code", tenantCode)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, raw, nil
}

func (e *isolationEnv) createOrder(t *testing.T, tenantCode, customerName string) service.Order {
	t.Helper()

	body := fmt.Sprintf(
		`{"customer_name":%q,"order_type":"TAKEAWAY","items":[{"menu_item_id":1,"quantity":1}]}`,
		customerName)
	status, raw := e.do(t, http.MethodPost, "/orders", tenantCode, body)
	if status != http.StatusCreated {
		t.Fatalf("create order for %s: status %d body %s", tenantCode, status, raw)
	}

	var order service.Order
	if err := json.Unmarshal(raw, &order); err != nil {
		t.Fatalf("decode created order: %v body %s", err, raw)
	}
	return order
}

func (e *isolationEnv) listOrders(t *testing.T, tenantCode string) []service.Order {
	t.Helper()

	status, raw := e.do(t, http.MethodGet, "/orders?limit=100", tenantCode, "")
	if status != http.StatusOK {
		t.Fatalf("list orders for %s: status %d body %s", tenantCode, status, raw)
	}

	var list struct {
		Items []service.Order `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("decode order list: %v body %s", err, raw)
	}
	return list.Items
}

func cleanupIsolationOrders(t *testing.T, dbs map[string]*sql.DB, prefix string) {
	t.Helper()
	for code, db := range dbs {
		if _, err := db.Exec(`DELETE FROM orders WHERE customer_name LIKE ?`, prefix+"%"); err != nil {
			t.Errorf("cleanup orders in %s: %v", code, err)
		}
	}
}

func TestIsolation_OrderCreatedInTenantAIsNotFoundInTenantB(t *testing.T) {
	env := newIsolationEnv(t)

	customerName := env.prefix + "pizza-only"
	created := env.createOrderWithIDAbsentFrom(t, isolationTenantA, isolationTenantB, customerName)

	status, raw := env.do(t, http.MethodGet, fmt.Sprintf("/orders/%d", created.ID), isolationTenantB, "")
	if status != http.StatusNotFound {
		t.Fatalf("tenant B fetch of tenant A order: status %d, want 404; body %s", status, raw)
	}
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode 404 body: %v body %s", err, raw)
	}
	if envelope.Error.Code != "order_not_found" {
		t.Fatalf("error.code = %q, want order_not_found", envelope.Error.Code)
	}

	status, raw = env.do(t, http.MethodGet, fmt.Sprintf("/orders/%d", created.ID), isolationTenantA, "")
	if status != http.StatusOK {
		t.Fatalf("tenant A fetch of its own order: status %d body %s", status, raw)
	}
	var fetched service.Order
	if err := json.Unmarshal(raw, &fetched); err != nil {
		t.Fatalf("decode tenant A order: %v body %s", err, raw)
	}
	if fetched.CustomerName != customerName {
		t.Fatalf("tenant A fetched %q, want %q", fetched.CustomerName, customerName)
	}
}

// createOrderWithIDAbsentFrom creates an order in source and guarantees its
// numeric id is absent from other. The 404 assertion is only meaningful when
// the other tenant has no row with the same numeric id.
func (e *isolationEnv) createOrderWithIDAbsentFrom(t *testing.T, source, other, customerName string) service.Order {
	t.Helper()

	var maxOther sql.NullInt64
	if err := e.tenants[other].QueryRow(`SELECT MAX(id) FROM orders`).Scan(&maxOther); err != nil {
		t.Fatalf("read max id from %s: %v", other, err)
	}
	if maxOther.Valid {
		// Move the source sequence past the other tenant's highest id. InnoDB
		// ignores a lower value, so this never rewinds an already higher sequence.
		if _, err := e.tenants[source].Exec(
			fmt.Sprintf(`ALTER TABLE orders AUTO_INCREMENT = %d`, maxOther.Int64+1)); err != nil {
			t.Fatalf("advance %s order sequence: %v", source, err)
		}
	}

	return e.createOrder(t, source, customerName)
}

func TestIsolation_ListNeverContainsAnotherTenantOrder(t *testing.T) {
	env := newIsolationEnv(t)

	pizzaName := env.prefix + "pizza-list"
	sushiName := env.prefix + "sushi-list"
	env.createOrder(t, isolationTenantA, pizzaName)
	env.createOrder(t, isolationTenantB, sushiName)

	pizzaNames := isolationCustomerNames(env.listOrders(t, isolationTenantA))
	if !pizzaNames[pizzaName] {
		t.Fatalf("tenant A list is missing its own order %q", pizzaName)
	}
	if pizzaNames[sushiName] {
		t.Fatalf("tenant A list leaked tenant B order %q", sushiName)
	}

	sushiNames := isolationCustomerNames(env.listOrders(t, isolationTenantB))
	if !sushiNames[sushiName] {
		t.Fatalf("tenant B list is missing its own order %q", sushiName)
	}
	if sushiNames[pizzaName] {
		t.Fatalf("tenant B list leaked tenant A order %q", pizzaName)
	}
}

func isolationCustomerNames(orders []service.Order) map[string]bool {
	names := make(map[string]bool, len(orders))
	for _, order := range orders {
		names[order.CustomerName] = true
	}
	return names
}

func TestIsolation_TenantCodeRejectedOnEveryTenantRoute(t *testing.T) {
	env := newIsolationEnv(t)

	cases := []struct {
		name       string
		code       string
		wantStatus int
		wantCode   string
	}{
		{name: "missing", wantStatus: http.StatusBadRequest, wantCode: "tenant_header_missing"},
		{name: "unknown", code: "isolation_unknown_" + env.prefix, wantStatus: http.StatusUnauthorized, wantCode: "tenant_unknown"},
	}
	if inactiveCode, ok := createInactiveIsolationTenant(t); ok {
		cases = append(cases, struct {
			name       string
			code       string
			wantStatus int
			wantCode   string
		}{name: "inactive", code: inactiveCode, wantStatus: http.StatusUnauthorized, wantCode: "tenant_unknown"})
	}

	routes := env.app.Server.GetRoutes(true)
	if len(routes) == 0 {
		t.Fatal("no routes registered")
	}

	tested := 0
	for _, route := range routes {
		if route.Path == "/health" {
			continue
		}
		tested++

		path := strings.ReplaceAll(route.Path, ":id", "1")
		for _, tc := range cases {
			route, tc := route, tc
			name := strings.NewReplacer("/", "_", ":", "", " ", "_").Replace(route.Method + "_" + route.Path + "_" + tc.name)
			t.Run(name, func(t *testing.T) {
				body := ""
				switch route.Method {
				case http.MethodPost, http.MethodPut, http.MethodPatch:
					body = "{}"
				}

				status, raw := env.do(t, route.Method, path, tc.code, body)
				if status != tc.wantStatus {
					t.Fatalf("status = %d, want %d; body %s", status, tc.wantStatus, raw)
				}
				if route.Method == http.MethodHead {
					return
				}

				var envelope struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				if err := json.Unmarshal(raw, &envelope); err != nil {
					t.Fatalf("decode error body: %v body %s", err, raw)
				}
				if envelope.Error.Code != tc.wantCode {
					t.Fatalf("error.code = %q, want %q", envelope.Error.Code, tc.wantCode)
				}
			})
		}
	}
	if tested == 0 {
		t.Fatal("no tenant-scoped routes were tested")
	}
}

func createInactiveIsolationTenant(t *testing.T) (string, bool) {
	t.Helper()

	root, err := openRootMasterDB()
	if err != nil {
		if os.Getenv("INTEGRATION_REQUIRED") == "1" {
			t.Fatalf("open root master DB for inactive tenant fixture: %v", err)
		}
		t.Logf("inactive tenant case skipped: %v", err)
		return "", false
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	code := "isolation_inactive_" + suffix
	databaseName := "tenant_isolation_inactive_" + suffix

	_, err = root.Exec(
		`INSERT INTO tenants
		    (x_tenant_code, site_name, host, port, database_name, username, password, currency, is_active)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		code, "Inactive Isolation Tenant", "127.0.0.1", "3306", databaseName, "nobody", "nobody", "GBP")
	if err != nil {
		_ = root.Close()
		if os.Getenv("INTEGRATION_REQUIRED") == "1" {
			t.Fatalf("insert inactive tenant fixture: %v", err)
		}
		t.Logf("inactive tenant case skipped: insert fixture: %v", err)
		return "", false
	}

	t.Cleanup(func() {
		defer root.Close()
		if _, err := root.Exec(`DELETE FROM tenants WHERE x_tenant_code = ?`, code); err != nil {
			t.Errorf("delete inactive tenant fixture: %v", err)
		}
	})
	return code, true
}

func openRootMasterDB() (*sql.DB, error) {
	password := os.Getenv("MYSQL_ROOT_PASSWORD")
	if password == "" {
		return nil, fmt.Errorf("MYSQL_ROOT_PASSWORD is not set")
	}

	username := isolationEnvOr("MYSQL_ROOT_USER", "root")
	host := isolationEnvOr("MASTER_DB_HOST", "127.0.0.1")
	port := isolationEnvOr("MASTER_DB_PORT", "3306")
	name := isolationEnvOr("MASTER_DB_NAME", "mini_master")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&loc=UTC&timeout=3s",
		username, password, host, port, name)
	return database.Connect(dsn)
}

func isolationEnvOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func TestIsolation_ConcurrentOrdersNeverCrossContaminate(t *testing.T) {
	env := newIsolationEnv(t)

	const perTenant = 10
	type createdOrder struct {
		tenant string
		name   string
		id     int64
	}

	var (
		mu       sync.Mutex
		created  []createdOrder
		failures []string
		wg       sync.WaitGroup
	)

	for _, tenantCode := range []string{isolationTenantA, isolationTenantB} {
		for i := 0; i < perTenant; i++ {
			tenantCode, i := tenantCode, i
			wg.Add(1)
			go func() {
				defer wg.Done()

				name := fmt.Sprintf("%s%s-%02d", env.prefix, tenantCode, i)
				body := fmt.Sprintf(
					`{"customer_name":%q,"order_type":"TAKEAWAY","items":[{"menu_item_id":1,"quantity":1}]}`,
					name)
				status, raw, err := env.request(http.MethodPost, "/orders", tenantCode, body)
				if err != nil {
					mu.Lock()
					failures = append(failures, fmt.Sprintf("%s create: %v", tenantCode, err))
					mu.Unlock()
					return
				}
				if status != http.StatusCreated {
					mu.Lock()
					failures = append(failures, fmt.Sprintf("%s create: status %d body %s", tenantCode, status, raw))
					mu.Unlock()
					return
				}

				var order service.Order
				if err := json.Unmarshal(raw, &order); err != nil {
					mu.Lock()
					failures = append(failures, fmt.Sprintf("%s decode: %v", tenantCode, err))
					mu.Unlock()
					return
				}

				mu.Lock()
				created = append(created, createdOrder{tenant: tenantCode, name: name, id: order.ID})
				mu.Unlock()
			}()
		}
	}
	wg.Wait()

	if len(failures) > 0 {
		t.Fatalf("concurrent creates failed: %v", failures)
	}
	if len(created) != perTenant*2 {
		t.Fatalf("created %d orders, want %d", len(created), perTenant*2)
	}

	for _, tenantCode := range []string{isolationTenantA, isolationTenantB} {
		own := make(map[string]bool, perTenant)
		other := make(map[string]bool, perTenant)
		for _, order := range created {
			if order.tenant == tenantCode {
				own[order.name] = true
			} else {
				other[order.name] = true
			}
		}

		for _, order := range env.listOrders(t, tenantCode) {
			if other[order.CustomerName] {
				t.Fatalf("tenant %s list leaked %q from the other tenant", tenantCode, order.CustomerName)
			}
			delete(own, order.CustomerName)
		}
		if len(own) > 0 {
			t.Fatalf("tenant %s list is missing its own orders: %v", tenantCode, own)
		}
	}

	for _, order := range created {
		otherTenant := isolationTenantB
		if order.tenant == isolationTenantB {
			otherTenant = isolationTenantA
		}

		status, raw := env.do(t, http.MethodGet, fmt.Sprintf("/orders/%d", order.id), otherTenant, "")
		switch status {
		case http.StatusNotFound:
			continue
		case http.StatusOK:
			var fetched service.Order
			if err := json.Unmarshal(raw, &fetched); err != nil {
				t.Fatalf("decode cross-tenant order: %v body %s", err, raw)
			}
			if fetched.CustomerName == order.name {
				t.Fatalf("tenant %s fetched tenant %s order %q by id %d", otherTenant, order.tenant, order.name, order.id)
			}
		default:
			t.Fatalf("cross-tenant fetch by id %d: status %d body %s", order.id, status, raw)
		}
	}
}
