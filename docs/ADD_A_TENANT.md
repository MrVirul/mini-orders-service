# Adding a tenant

This guide shows how to onboard a new restaurant without changing or redeploying
the Go service. A tenant is three things:

1. a MySQL database with the standard tenant schema,
2. a MySQL user that can reach **only** that database,
3. one row in `mini_master.tenants` that tells the service where the database
   lives.

The service reads that registry row on every request, so once the row exists the
next request with `X-Tenant-Code: <new code>` works. The tenant connection pool
is created lazily and cached by `internal/database/pool_manager.go`.

> **Scope:** the checked-in seeds currently register two tenants,
> `pizza_palace` and `sushi_house`. This walkthrough adds `taco_town` as the next
> tenant. The procedure is the same no matter how many tenants already exist —
> for example, the assignment's `burger_barn` uses exactly these steps.

The proof below was executed against the already-running API process on
2026-12-08. No Go file was edited, nothing was rebuilt, and the process was not
restarted. The running process was identified with:

```bash
ps -p 13503 -o pid,lstart,command=
# 13503 Tue Dec  8 10:47:49 2026 /Users/virul/Library/Caches/go-build/.../api
```

## What the service does with the header

1. `middleware.Tenant` reads `X-Tenant-Code` and copies it.
2. `TenantService.Resolve` calls `TenantRepository.FindByCode` against
   `mini_master.tenants` using the read-only `master_reader` connection.
3. An unknown or inactive tenant stops here (`401 tenant_unknown`); a missing
   header stops earlier (`400 tenant_header_missing`).
4. `PoolManager.Get` opens or reuses the `*sql.DB` for that tenant's
   `host:port/database_name` and pings it. An unreachable database becomes
   `503 service_unavailable`.
5. The request proceeds with that pool attached. Handlers never choose a
   database themselves.

## Before you start

You need:

- the tenant code (lower-case, used verbatim in `X-Tenant-Code`), e.g. `taco_town`;
- a display name and ISO currency code, e.g. `Taco Town`, `GBP`;
- a MySQL server the **service** can reach, plus a free database name and user;
- an admin connection to that MySQL server and to `mini_master`.

`host` and `port` in the registry are resolved from the service's network
namespace, not from your laptop unless the service runs there. In this local
setup the API runs on the host, so the published Docker ports are correct:
master `3309`, pizza `3307`, sushi `3308`.

For this proof the taco database lives on the master MySQL container
(`127.0.0.1:3309`). That is a local convenience: the registry allows each tenant
to point at any server. In production, give a tenant its own server or managed
instance.

## Step 1 — Create the database

```bash
docker exec mini-orders-mysql-master sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e \
   "CREATE DATABASE IF NOT EXISTS tenant_taco_town \
    CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"'
```

## Step 2 — Apply the identical tenant schema

Use the same migration file as every other tenant. It deliberately has no
`USE` statement, so `-D tenant_taco_town` selects the target.

```bash
docker exec -i mini-orders-mysql-master sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -D tenant_taco_town' \
  < internal/database/migrations/tenant/001_init.sql
```

Do not edit the schema for one tenant. If a tenant database has different
tables, the onboarding is wrong.

## Step 3 — Create a least-privilege user

```bash
docker exec -i mini-orders-mysql-master sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot' <<'SQL'
CREATE USER IF NOT EXISTS 'taco_town_user'@'%' IDENTIFIED BY 'taco_local_pw';
GRANT ALL PRIVILEGES ON tenant_taco_town.* TO 'taco_town_user'@'%';
FLUSH PRIVILEGES;
SQL
```

The grant is scoped to `tenant_taco_town.*`. The service's registry credential
is only used to read `mini_master`; the tenant credential is only used to read
and write that tenant's own tables.

## Step 4 — Seed the menu (and optionally a seed order)

A tenant with no `menu_items` can serve `/tenant` and an empty `/menu-items`,
but `POST /orders` will reject every item as unknown. Seed at least the menu.
The seed below uses the same shape as the other tenants, including order
`id = 1`, so cross-tenant mistakes are easy to spot.

```bash
docker exec -i mini-orders-mysql-master sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -D tenant_taco_town' <<'SQL'
INSERT INTO menu_items (id, name, description, price_minor)
VALUES
    (1, 'Taco al Pastor',    'Pork, pineapple, onion, coriander', 750),
    (2, 'Chicken Taco',      'Grilled chicken, salsa verde',       800),
    (3, 'Guacamole & Chips', NULL,                                 450)
AS new
ON DUPLICATE KEY UPDATE
    name        = new.name,
    description = new.description,
    price_minor = new.price_minor;

INSERT INTO orders (id, order_number, customer_name, order_type, status, total_minor)
VALUES
    (1, 'ORD-0001', 'Seed Customer', 'TAKEAWAY', 'CONFIRMED', 750)
AS new
ON DUPLICATE KEY UPDATE
    order_number  = new.order_number,
    customer_name = new.customer_name,
    order_type    = new.order_type,
    status        = new.status,
    total_minor   = new.total_minor;

INSERT INTO order_items (id, order_id, menu_item_id, item_name, unit_price_minor, quantity, line_total_minor)
VALUES
    (1, 1, 1, 'Taco al Pastor', 750, 1, 750)
AS new
ON DUPLICATE KEY UPDATE
    order_id         = new.order_id,
    menu_item_id     = new.menu_item_id,
    item_name        = new.item_name,
    unit_price_minor = new.unit_price_minor,
    quantity         = new.quantity,
    line_total_minor = new.line_total_minor;
SQL
```

## Step 5 — Register the tenant

Insert the row with the service's admin/root connection, not with
`master_reader` (that user is read-only by design).

```bash
docker exec -i mini-orders-mysql-master sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -D mini_master' <<'SQL'
INSERT INTO tenants
    (x_tenant_code, site_name, host, port, database_name,
     username, password, currency)
VALUES
    ('taco_town', 'Taco Town', '127.0.0.1', '3309',
     'tenant_taco_town', 'taco_town_user', 'taco_local_pw', 'GBP')
AS new
ON DUPLICATE KEY UPDATE
    site_name     = new.site_name,
    host          = new.host,
    port          = new.port,
    database_name = new.database_name,
    username      = new.username,
    password      = new.password,
    currency      = new.currency,
    is_active     = 1;
SQL
```

The registry now looks like this:

```text
pizza_palace  127.0.0.1  3307  tenant_pizza_palace  GBP  1
sushi_house   127.0.0.1  3308  tenant_sushi_house   EUR  1
taco_town     127.0.0.1  3309  tenant_taco_town     GBP  1
```

No restart is needed. The next request resolves the new row and creates the
taco pool on demand.

## Step 6 — Verify against the running binary

### Tenant resolution

```bash
curl -i -H 'X-Tenant-Code: taco_town' http://127.0.0.1:3000/tenant
```

```http
HTTP/1.1 200 OK
Content-Type: application/json; charset=utf-8

{"code":"taco_town","site_name":"Taco Town","currency":"GBP"}
```

### Menu

```bash
curl -i -H 'X-Tenant-Code: taco_town' http://127.0.0.1:3000/menu-items
```

```json
{"items":[
  {"id":1,"name":"Taco al Pastor","description":"Pork, pineapple, onion, coriander","price_minor":750},
  {"id":2,"name":"Chicken Taco","description":"Grilled chicken, salsa verde","price_minor":800},
  {"id":3,"name":"Guacamole & Chips","description":null,"price_minor":450}
]}
```

### Same id, different tenant

`GET /orders/1` is the canonical isolation check: every tenant has id 1, but the
content must come from that tenant's database.

```bash
curl -sS -H 'X-Tenant-Code: taco_town'    http://127.0.0.1:3000/orders/1
curl -sS -H 'X-Tenant-Code: pizza_palace' http://127.0.0.1:3000/orders/1
```

```text
taco_town:   {"id":1,...,"customer_name":"Seed Customer","currency":"GBP",
              "items":[{"name":"Taco al Pastor","unit_price_minor":750,...}],
              "total_minor":750}

pizza_palace:{"id":1,...,"customer_name":"Seed Customer","currency":"GBP",
              "items":[{"name":"Margherita","unit_price_minor":899,...}],
              "total_minor":1798}
```

### Create an order

```bash
curl -i -X POST \
  -H 'X-Tenant-Code: taco_town' \
  -H 'Content-Type: application/json' \
  --data '{
    "customer_name":"Asha Perera",
    "customer_phone":"+447700900123",
    "order_type":"TAKEAWAY",
    "notes":"No onions please",
    "items":[
      {"menu_item_id":2,"quantity":2},
      {"menu_item_id":3,"quantity":1}
    ]
  }' \
  http://127.0.0.1:3000/orders
```

```http
HTTP/1.1 201 Created

{"id":2,"order_number":"ORD-0002","status":"PENDING","order_type":"TAKEAWAY",
 "customer_name":"Asha Perera","notes":"No onions please","currency":"GBP",
 "items":[
   {"menu_item_id":2,"name":"Chicken Taco","unit_price_minor":800,"quantity":2,"line_total_minor":1600},
   {"menu_item_id":3,"name":"Guacamole & Chips","unit_price_minor":450,"quantity":1,"line_total_minor":450}
 ],
 "total_minor":2050,"created_at":"2026-12-08T05:22:35Z"}
```

The server looked up both prices; the request sent none. The row landed in
`tenant_taco_town` only.

### Isolation in the other direction

Taco order id 5 was created after the existing tenants' highest id, so it does
not exist in pizza:

```bash
curl -i -H 'X-Tenant-Code: taco_town'    http://127.0.0.1:3000/orders/5   # 200
curl -i -H 'X-Tenant-Code: pizza_palace' http://127.0.0.1:3000/orders/5   # 404
```

```text
taco_town:    200 {"id":5,...,"customer_name":"Taco Proof 5",...}
pizza_palace: 404 {"error":{"code":"order_not_found","message":"Order not found"}}
```

### List

```bash
curl -sS -H 'X-Tenant-Code: taco_town' \
  'http://127.0.0.1:3000/orders?status=PENDING&limit=5'
```

The list contains only taco orders. `customer_phone` is absent, as required.

## Least-privilege proof

The tenant user can see only its own database:

```bash
docker exec mini-orders-mysql-master sh -c \
  'MYSQL_PWD=taco_local_pw mysql -utaco_town_user -N -e "SHOW DATABASES"'
# information_schema
# performance_schema
# tenant_taco_town
```

It cannot read the master registry:

```bash
docker exec mini-orders-mysql-master sh -c \
  'MYSQL_PWD=taco_local_pw mysql -utaco_town_user -N -e \
   "SELECT COUNT(*) FROM mini_master.tenants"'
# ERROR 1142 (42000): SELECT command denied to user 'taco_town_user'@'localhost' for table 'tenants'
```

Even if the taco credentials leaked, they would not open another tenant's data.

## Day-2 operations

### Change display name or currency

```sql
UPDATE mini_master.tenants
SET site_name = 'Taco Town Camden', currency = 'GBP'
WHERE x_tenant_code = 'taco_town';
```

The change is visible on the next request; no restart. The cached pool only
holds the database connection, not the display metadata.

### Suspend a tenant

```sql
UPDATE mini_master.tenants SET is_active = 0 WHERE x_tenant_code = 'taco_town';
```

```text
GET /tenant with X-Tenant-Code: taco_town
HTTP/1.1 401 Unauthorized
{"error":{"code":"tenant_unknown","message":"Unknown tenant"}}
```

Set `is_active = 1` to restore it. The resolver checks the flag before using the
pool, so a suspended tenant stops working immediately even if its pool is still
cached.

### Rotate database credentials

```sql
ALTER USER 'taco_town_user'@'%' IDENTIFIED BY '<new password>';
UPDATE mini_master.tenants
SET password = '<new password>'
WHERE x_tenant_code = 'taco_town';
```

This is the one operation that may need a restart: `PoolManager` caches the
`*sql.DB` built from the old credentials. Existing idle connections may continue
to work until they are recycled, but new connections will fail. Restart the
service (or add an eviction path) after rotating credentials.

### Remove a tenant

Deactivate first, keep the data for the agreed retention period, then:

```sql
DELETE FROM mini_master.tenants WHERE x_tenant_code = 'taco_town';
DROP DATABASE IF EXISTS tenant_taco_town;
DROP USER IF EXISTS 'taco_town_user'@'%';
```

Dropping the database is irreversible. Back it up first if the contract
requires it.

## Production notes

- This walkthrough uses throw-away local Docker credentials. In production,
  create the user and password through the secret manager, grant only the
  tenant's schema, and never commit the password.
- Prefer a dedicated MySQL server or managed instance per tenant. The registry's
  `host`/`port` fields already support that; the taco-on-master choice here is
  only to keep the local proof to three Docker containers.
- Apply the tenant migration with the same controlled migration job used for
  the other tenants. The file must stay identical.
- The service's `master_reader` user is read-only. Onboarding writes use a
  separate admin connection; the API never needs write access to the registry.
- Monitor each tenant's database (connections, disk, slow queries) separately;
  one tenant's load must not degrade another's.

## Checklist

- [ ] Database created with `utf8mb4` / `utf8mb4_unicode_ci`
- [ ] `internal/database/migrations/tenant/001_init.sql` applied unchanged
- [ ] Dedicated MySQL user granted only `<tenant_database>.*`
- [ ] Menu seeded; optional seed order `id = 1`
- [ ] `mini_master.tenants` row has the correct code, site name, host, port,
      database, credentials, currency, and `is_active = 1`
- [ ] `GET /tenant`, `GET /menu-items`, `POST /orders`, `GET /orders/{id}`,
      `GET /orders` smoke-tested with the new header
- [ ] Cross-tenant check: the same id returns different data, and an id that
      exists only in the new tenant returns `404` for the others
- [ ] No Go change, no rebuild, no restart
