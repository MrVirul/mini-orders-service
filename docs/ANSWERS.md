## **1. Why a database per tenant instead of one database with a&#x20;**`tenant_id`**&#x20;column?**

Using a separate database for each tenant makes data isolation much easier. Each restaurant has its own database, so queries only access that restaurant's data. This also avoids situations where a developer forgets to add a `WHERE tenant_id = ?` condition and accidentally accesses another restaurant's data.

It also allows us to manage backups, restores and maintenance separately for each tenant. But the disadvantage is that managing multiple databases becomes more difficult, especially when applying database migrations. We also need to handle backups and monitoring for all those databases. Cross-tenant reports are also more complicated because the data is stored separately.

## **2. What would happen if the tenant middleware were skipped on one route?**

If the tenant middleware is skipped, the request will reach the handler without a tenant being set in Fiber locals. So when we call `middleware.TenantFrom(c)`, it will return `nil, false`.

Currently, our handlers ignore the boolean value and pass the nil tenant to the service. Then the service checks it and returns `ErrTenantMissing`. Finally, the handler returns a `500 internal_error` with the message "Tenant missing from request context".

The important thing is that the request will not access the tenant registry or select any database. We also don't have a default database pool as a fallback. So the request will fail instead of accidentally accessing another tenant's data.

## **3. Why must the tenant code come from the header and never from the request body?**

We use the header because it is available at the request level, and the middleware can read it before processing the request body.

If we use the request body, every handler may need to check the tenant code separately. Also, some requests like GET don't normally have a body. There could also be situations where the tenant code in the body is different from the one in the header.

By using one header, we have a single place to identify the tenant. The middleware handles this check for all routes, so we don't need to repeat the same logic in every handler.

## **4. Why cache one connection pool per tenant instead of opening a connection per request?**

Opening a new MySQL connection for every request takes extra time because it needs to establish a TCP connection and authenticate with the database. In production, it may also need to handle TLS.

Instead, our `PoolManager` creates a `*sql.DB` for each tenant when it is needed for the first time and keeps it in a map. We use a mutex to make sure multiple requests can safely access that map.

Also, `database/sql` manages the actual connections inside each pool. In our current configuration, we allow a maximum of 10 open connections and 5 idle connections per tenant.

This helps us reuse existing connections instead of creating new ones for every request. Also, because we create pools only when needed, inactive tenants don't use database connections unnecessarily.

## **5. Order&#x20;**`id = 1`**&#x20;exists in all three tenants. Why is that a good thing during development?**

Because each tenant has a separate database, each database has its own `orders` table and AUTO_INCREMENT value. So having order ID 1 in all three databases is completely normal.

Actually, this is useful when testing tenant isolation. For example, if we call `GET /orders/1` using different tenant headers, we should get different orders depending on the tenant.

This makes it easier to identify if our application accidentally uses the wrong database. We can also use the same IDs in our test data and compare the results between tenants. If we used globally unique IDs, it might be harder to notice some tenant isolation issues.

## **6. A new restaurant signs up. List every step needed to onboard them, and which steps need a code deployment.**

First, we need to create a new database for the restaurant. Then we need to run the existing migration file `internal/database/migrations/tenant/001_init.sql` to create the required tables.

After that, we need to create a separate MySQL user and give permissions only for that restaurant's database. Then we can add the initial data, such as menu items.

Next, we need to insert a new record into `mini_master.tenants` with the tenant code, restaurant name, database host, port, database name, credentials, currency and `is_active = 1`.

Finally, we should test the new tenant using its header. We need to check `/tenant`, `/menu-items`, `POST /orders` and `GET /orders`. We should also test whether one tenant can access another tenant's data.

The good thing is that none of these steps requires a code deployment or service restart. Our application reads tenant information from the registry for each request and creates the database pool when the tenant is first used. The `taco_town` walkthrough demonstrates this process.

Only external infrastructure-related tasks like DNS, firewall configuration, secret management and backups need to be handled separately.

## **7. Why are prices looked up on the server rather than accepted from the client?**

We should not trust prices coming from the client because users can modify the request. For example, someone could change an expensive item's price to one penny or even send a negative price.

Instead, the client only sends the item IDs and quantities. The server gets the actual prices from `menu_items.price_minor` and checks whether the items are available.

Then the server calculates the line totals and the final order total. We also save the item name and unit price in `order_items` when creating the order.

This is important because if the restaurant changes the menu price later, it should not change the price of an order that was already placed. So all price calculations are handled by the backend.

## **8. You are halfway through a feature when someone merges to&#x20;**`dev`**. What do you do, and why rebase rather than merge?**

First, I would fetch the latest changes from `origin`. Then I would rebase my feature branch on top of the latest `origin/dev`.

If there are any conflicts, I would resolve them one by one and continue the rebase. Since I'm the only person working on my feature branch, I can force-push the updated branch using `--force-with-lease`.

We use rebase because it keeps the Git history clean and linear. It puts my commits on top of the latest changes from `dev`, which makes it easier to understand the changes during code review.

If we merge `dev` into our feature branch, it will create extra merge commits and make the history harder to follow. Also, our assignment specifically says not to merge `dev` into a feature branch.

After rebasing, I would run `gofmt`, `go vet` and `go test` again to make sure everything is working before updating the pull request.

## **9. Why is nobody — not even your mentor — allowed to push directly to&#x20;**`qa`**&#x20;or&#x20;**`prod`**?**

The `qa` and `prod` branches are used for testing and production releases. They should only receive code that has gone through the proper review and testing process.

If someone pushes directly to these branches, it bypasses the pull request, code review, CI checks and approval process. This could introduce bugs into the application without anyone properly checking the changes.

Even if it is an experienced developer or mentor, mistakes can happen. So these rules apply to everyone, not just junior developers.

It also helps us maintain a proper release process. The code in `prod` should be the code that has already been tested in `qa`. If something goes wrong, we can also track the changes and roll back when needed.

These restrictions are handled through GitHub branch protection rules, so it is not just something developers are expected to follow manually.