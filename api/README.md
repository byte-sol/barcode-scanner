# POS API (Go)

The backend for the multi-tenant barcode POS: companies, admins, users, orders
with a serial order number per company, and a superadmin table browser.

It is plain Go: `net/http` with the standard router, `pgx` for Postgres, bcrypt
for passwords, and a hand-written HS256 token. There is no framework and no
generated code, so every line can be explained in an interview.

## Layout

```
cmd/server        the API
cmd/seed          creates the first superadmin (the one account the API cannot make)
internal/config   environment settings
internal/db       connection pool, transactions, migration runner
internal/auth     bcrypt hashing and the login token
internal/api      routes and handlers, one file per area
migrations        plain SQL, applied in file-name order on startup
```

## Run it locally

From the repository root, copy the example settings file and fill in your local values:

```sh
cp api/.env.example api/.env
# Edit api/.env and set DATABASE_URL and JWT_SECRET.
cd api
createdb pos

go run ./cmd/seed   # SUPERADMIN_USERNAME=owner SUPERADMIN_PASSWORD=... go run ./cmd/seed
go run ./cmd/server
```

The server applies any migration that has not run yet, then listens on `:8080`.
`GET /health` answers when the database is reachable. `LOGIN_ATTEMPTS_PER_MINUTE`
defaults to 10; the limit is counted per client address, read from the
`X-Forwarded-For` header Caddy sets.

## Tests

The tests use a real Postgres, not mocks. Give them an empty database:

```sh
createdb pos_test
TEST_DATABASE_URL='postgres://localhost/pos_test?sslmode=disable' go test ./...
```

They drop and recreate the `public` schema, run the migrations, and then drive the
HTTP API through `httptest`. The concurrency test opens a second real connection,
holds the company's counter row, and checks that a create waits and then takes the
next number.

## The rules worth knowing

- **The company key is the tenant.** One to ten characters of `A-Z`, `a-z` and
  `0-9`, stored exactly as it is typed and compared case-sensitively, so `sharma`
  and `SHARMA` are two different shops. It is the primary key of `companies`,
  carried on every tenant table, immutable by trigger. A request never carries a
  tenant: the API reads the caller's company from their user row.
- **One login, two fields.** Username and password. A username is unique across
  the whole application (a trigger keeps `users` and `superadmins` from sharing
  one), so the username alone decides the company.
- **The token lives 30 days and is not trusted for anything but the account id.**
  Every request reloads the user row, so deactivation and a password reset take
  effect on the next request.
- **Order numbers are serial per company** and are taken by one `INSERT ... ON
  CONFLICT DO UPDATE ... RETURNING` on `counters` inside the order's transaction.
  The row stays locked until commit, so two cashiers get consecutive numbers, and
  a failed submit rolls the increment back.
- **A repeated `clientRef` returns the order that already exists.** A double tap
  or a retry after a dropped response cannot create a second order.
- **There is no bill numbering here.** Another piece of software works out the
  number; `PUT /api/orders/{id}/bill` stores it with the amount and flips the
  order from `pending` to `generated`. The format is never checked.
- **The billing software can name the order the way the shop does.**
  `PUT /api/orders/bill` takes the company and the order number in the body, so
  a caller that printed "order 3" does not need the UUID this service minted.
  It takes no login: the shop's billing software sends one shared secret as a
  bearer token instead of a user's, so it never has to hold a password.

  ```sh
  curl -X PUT https://pos.example.com/api/orders/bill \
    -H "Authorization: Bearer $BILL_TOKEN" -H "Content-Type: application/json" \
    -d '{"companyKey":"SHOP000001","orderNumber":3,"billNumber":"BL/2026/00021","billAmount":286.5}'
  ```

  `companyKey` and `orderNumber` are required and are used together; the number
  is unique within its company for good, because `counters` only goes up and
  `(company_key, order_number)` is unique, so no date is needed. `billNumber`
  and `billAmount` are validated exactly as on the id route, and the answer is
  the same shape.

  The secret is read from `BILL_TOKEN` and falls back to `byte_solutions` when
  it is unset; set it in `api/.env` and in the billing software together to
  change it without a code change. It goes in the ordinary `Authorization:
  Bearer` header, so the call looks like any other, but it is not a login token:
  a user's token sent here is just a value that does not match. A missing or
  wrong token is 401 and is refused before the body is read, so it says nothing
  about any shop or order.
  Every other miss - an unknown company key, an unknown number, an order that
  belongs to another company - is the same 404 `{"code":"NOT_FOUND"}`, so the
  endpoint never confirms that another shop's order exists. The id route
  `PUT /api/orders/{id}/bill` keeps its bearer token unchanged.

  A full write-up of the two endpoints for the billing software, filter by
  filter and code by code, is in [`docs/billing-api.md`](../docs/billing-api.md).

- **One read route, two callers.** `GET /api/orders` answers both the app and
  the billing partner, and which one you get depends only on what you present:

  - **A user's JWT** gets exactly what it always got: that user's own company,
    the light row list, `{"date", "totals", "orders"}`, where `totals` is that
    day's `orders`, `totalQuantity` and `totalValue` summed over the whole day,
    not over the page. A `companyKey` in the query changes nothing, so a shop
    user can never read another company.
  - **The shared `BILL_TOKEN`** gets the tenant read: the full order objects
    with their lines and totals, in the envelope below. **The token can read any
    company's orders if it names that company's key** - it is a partner secret,
    not a login, and it is the only thing standing between the partner and every
    tenant's data.

  ```sh
  curl -H "Authorization: Bearer $BILL_TOKEN" \
    "https://pos.example.com/api/orders?companyKey=SHOP000001&date=2026-12-25"
  ```

  | parameter | meaning |
  | --- | --- |
  | `companyKey` | Required. The only tenant boundary; every SQL predicate carries it. |
  | `date` | One business day, `YYYY-MM-DD`, the same day the shop's Today list shows (midnight to midnight IST). Wins over a range when both are sent. |
  | `dateFrom`, `dateTo` | An inclusive range of business days. |
  | `orderNumber` | One order by the number the shop knows it by. |
  | `billStatus` | `pending` or `billed` (`generated` is accepted too). Responses always say `generated`. |
  | `customerPhone` | Matched on digits only, so spaces and dashes do not matter. |
  | `page`, `pageSize` | Default 1 and 50; `pageSize` is capped at 200. |

  With no `date` and no range the list is every order the company has, however
  old; `page` and `pageSize` keep that answer finite. Newest first, with the
  total the filter matched:

  ```json
  {"orders": [ { ... } ], "total": 12, "page": 1, "pageSize": 50}
  ```

  Each order carries exactly what `GET /api/orders/{id}` returns: `id`,
  `orderNumber`, `clientRef`, `customer` (name, phone, address1-3, state,
  pincode, gstin), `bill` (status, number, amount), `items` (barcode, quantity,
  rate, value), `totals` (itemCount, totalQuantity, totalValue), `createdBy`,
  `createdAt`, `updatedAt`. Amounts are strings with two decimals and times are
  UTC RFC3339.

  `customer.gstin` is the customer's GST number, fifteen characters in capitals,
  or the empty string for a customer who is not registered. It is optional
  everywhere; when it is sent it has to look like a GSTIN
  (`22AAAAA0000A1Z5`), and a body that does not is a 400 `INVALID_CUSTOMER`.
  Everything a customer is sent in `POST /api/orders`, `PUT /api/orders/{id}`
  and `PATCH /api/orders/{id}/customer` alike.

  A company key nobody has, and a filter that matches nothing, are both
  `200 {"orders": [], "total": 0, ...}`: this route never says whether a company
  exists. A missing or wrong token is 401; a missing company key, an unreadable
  date, an unknown `billStatus` or a non-numeric `orderNumber` is 400 with
  `INVALID_COMPANY_KEY`, `INVALID_DATE`, `INVALID_BILL_STATUS` or
  `INVALID_ORDER_NUMBER`.

- **Tenancy is 404, not 403.** An order in another company is answered exactly
  like a missing one, so the API never confirms it exists.

## Endpoints

| Method | Path | Who |
| --- | --- | --- |
| POST | `/api/auth/login` | anyone |
| GET | `/api/auth/me` | signed in |
| POST | `/api/orders` | user, admin |
| GET | `/api/orders?date=YYYY-MM-DD` | user, admin (own orders) |
| GET | `/api/orders/{id}` | creator, or an admin of the company |
| PUT | `/api/orders/{id}` | creator or admin, while pending |
| DELETE | `/api/orders/{id}` | creator or admin, while pending |
| PUT | `/api/orders/{id}/bill` | creator or admin |
| GET | `/api/admin/orders` | admin |
| GET | `/api/admin/users` | admin |
| POST | `/api/admin/users` | admin |
| PATCH | `/api/admin/users/{id}` | admin |
| POST | `/api/admin/users/{id}/reset-password` | admin |
| POST | `/api/superadmin/companies` | superadmin |
| GET | `/api/superadmin/companies` | superadmin |
| PATCH | `/api/superadmin/companies/{key}` | superadmin |
| GET | `/api/superadmin/tables` | superadmin |
| GET | `/api/superadmin/tables/{table}` | superadmin |
| POST | `/api/superadmin/tables/{table}` | superadmin |
| PATCH | `/api/superadmin/tables/{table}` | superadmin |
| DELETE | `/api/superadmin/tables/{table}` | superadmin |

Errors are `{"error": {"code": "...", "message": "..."}}`. Money leaves as a
string with two decimals, `"101.00"`, because Postgres formats it and JavaScript
never rounds it.

The table browser is the one place that does not answer in UTC: a
`timestamp with time zone` cell comes back as the shop's wall clock with the zone
beside it, `2026-12-26 00:49:42 IST`, and a day picked in its date filter runs
midnight to midnight IST, the same as the shop's own lists. Those columns are
generated, so the format never travels back in an edit.

Its `q` search box matches every column of the table, not only the text ones: an
id, an order number, a boolean or a timestamp is matched as the text it is shown
as, case-insensitively and with a typed `%` or `_` taken literally. A timestamp
is therefore searchable as the shop's day, `2026-12-26`, and not as the UTC
instant behind it.

## Where this differs from the build spec

The spec is the approved document; these are the eight decisions it left open,
plus four small changes the Go service needed.

Decisions, as settled: username and password instead of email; no bill serial and
no bill numbering, one endpoint that stores the number the other software sends;
admins manage every order of their company while users manage their own; barcode
entry is camera-only on the frontend, so the API just accepts a string; the
superadmin has full create, update and delete in the table browser; no backup job;
no bill printing; customer phone and the first address line are required (the address is three lines of VARCHAR(125)).

Small changes:

1. **A username is unique across the whole application, including across the two
   account tables.** Two unique indexes cannot express that, so a trigger refuses
   a username already present in the other table.
2. **`counters.kind` only allows `'order'`**, since nothing allocates bill numbers
   here any more.
3. **The order number is taken with `INSERT ... ON CONFLICT DO UPDATE`** rather
   than a plain `UPDATE`, so a company whose counter row is missing (created by
   hand in the table browser) still gets number 1 instead of an error. It is the
   same single statement and the same row lock.
4. **The table browser refuses to write `password_hash`.** Passwords are set
   through the admin endpoints, where they are hashed; a hash pasted into a grid
   would silently break that person's login. Everything else, including creating
   rows, is open to the superadmin.

Deploy files (`docker-compose.yml`, `Caddyfile`, `.env.example`) sit at the repo
root and build this folder as the `api` service.

## Deploying

Every push to `main` runs `.github/workflows/deploy.yml`: it vets and builds the
API first, then builds the image on the box and swaps the container. The image is
named after the commit, and the job fails if the box does not answer
`http://127.0.0.1:8099/health` with 200.

The deploy prints the image it replaced. To roll back, run this on the box with
that tag:

    docker rm -f pos-api && docker run -d --name pos-api --network pos-net \
      --restart unless-stopped -m 128m --env-file /opt/pos/api.env \
      -p 127.0.0.1:8099:8080 pos-api:<previous short sha>

### Which one runs where

`docker-compose.yml` at the repo root is the shape of the whole stack on a fresh
machine: Postgres on a named volume and the API built from `api/Dockerfile`, both
on a private network with only `127.0.0.1` ports published, reading
`/opt/pos/postgres.env` and `/opt/pos/api.env`. It is not what runs on the live
box.

On the box the source of truth is `.github/workflows/deploy.yml`, which builds the
image from the commit and swaps the container by hand:

    docker build -t pos-api:<short sha> -f api/Dockerfile api/
    docker rm -f pos-api
    docker run -d --name pos-api --network pos-net --restart unless-stopped \
      -m 128m --env-file /opt/pos/api.env -p 127.0.0.1:8099:8080 pos-api:<short sha>

So: compose for a new machine, the workflow for this one. If the two ever
disagree, the workflow is what is actually running.
