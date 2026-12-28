# Billing software API

Base URL: `https://157.230.90.0.nip.io/retail`

Both operations exist twice, at the same base URL: once behind a shared secret,
and once with no authentication at all. The paths differ only by `/public/`.

| Operation | With the secret | Open, no header |
| --- | --- | --- |
| Read orders | `GET /api/orders` | `GET /api/public/orders` |
| Write the bill on an order | `PUT /api/orders/bill` | `PUT /api/public/orders/bill` |

The pair behaves identically: same filters, same body, same answer, same status
codes. The two sections below each describe one operation and both of its paths.
Pick the pair your software can use.

## With the secret

The token pair takes one shared secret instead of a user login:

```
Authorization: Bearer <BILL_TOKEN>
```

The secret is `BILL_TOKEN` in `/opt/pos/api.env` on the server, and it is set in
the billing software's own configuration to match. Whoever holds it can read any
company's orders by naming that company's key, so treat it as a shop-wide
secret: never in a browser, never in a public repository, never in a chat
message.

## Open, with no token

The `/api/public/` pair asks for no credential at all: no `Authorization`
header, no login, nothing. It exists for a billing integration that cannot send
a header. Since there is no secret, the company key is the only thing that says
whose data a call is about, and anyone who knows a shop's key can read that
shop's orders and write bills on them. That is the whole trade, so keep a key
treated like a password, and use the token pair instead wherever the software
can send a header.

Every error comes back in one shape:

```json
{ "error": { "code": "INVALID_COMPANY_KEY", "message": "companyKey is required" } }
```

---

## 1. Read orders

```
GET /api/orders                  (with the secret)
GET /api/public/orders           (open)
```

### Filters (query string)

| Parameter | Required | Meaning |
| --- | --- | --- |
| `companyKey` | yes | The shop. Compared exactly as stored: `sharma` and `SHARMA` are different shops. |
| `date` | no | One business day, `YYYY-MM-DD`, midnight to midnight IST. Wins over a range if both are sent. |
| `dateFrom`, `dateTo` | no | Inclusive range of IST days. |
| `orderNumber` | no | One order, by the number the shop prints. Whole number above zero. |
| `billStatus` | no | `pending` or `billed` (`generated` is accepted too). |
| `customerPhone` | no | Matched on digits only, so spaces and dashes do not matter. |
| `page` | no | Default 1. |
| `pageSize` | no | Default 50, maximum 200. |

With no `date` and no range you get every order the company has, newest first,
paged.

### Example request

```
GET https://157.230.90.0.nip.io/retail/api/orders?companyKey=SHOP000001&date=2026-12-26&billStatus=pending&page=1&pageSize=50
Authorization: Bearer <your BILL_TOKEN>
```

```bash
curl -H "Authorization: Bearer $BILL_TOKEN" \
  "https://157.230.90.0.nip.io/retail/api/orders?companyKey=SHOP000001&date=2026-12-26&billStatus=pending"

# the same call with no header at all
curl "https://157.230.90.0.nip.io/retail/api/public/orders?companyKey=SHOP000001&date=2026-12-26&billStatus=pending"
```

### Response 200

```json
{
  "orders": [
    {
      "id": "c011e2af-7f27-43fb-8e3d-a08dd98e9705",
      "orderNumber": 2,
      "clientRef": "1ef06971-561c-4d78-a25e-125fb64d1a10",
      "customer": {
        "name": "Dviti",
        "phone": "9876543210",
        "address1": "12 Model Town",
        "address2": "",
        "address3": "",
        "state": "Punjab",
        "pincode": "147001",
        "gstin": ""
      },
      "bill": { "status": "pending", "number": null, "amount": null },
      "items": [
        { "id": "5d1c...", "barcode": "8901234567890", "quantity": 3, "rate": "99.50", "value": "298.50" }
      ],
      "totals": { "itemCount": 1, "totalQuantity": 3, "totalValue": "298.50" },
      "createdBy": { "id": "0b2f...", "fullName": "Ramesh Kumar" },
      "createdAt": "2026-12-26T19:19:42Z",
      "updatedAt": "2026-12-26T19:24:50Z"
    }
  ],
  "total": 12,
  "page": 1,
  "pageSize": 50
}
```

Money is a string with two decimals (`"298.50"`), never a float. `createdAt` and
`updatedAt` are UTC instants in RFC 3339; the shop's day is IST, so an order
taken at half past midnight in the shop carries the UTC instant of the evening
before. `createdBy` is `null` when the order has no creator recorded. `gstin` is
the customer's GST number, fifteen characters, or the empty string.

`total` counts every order the filter matches, not just the page.

### Status codes

| Code | When | `code` in the body |
| --- | --- | --- |
| 200 | OK | - |
| 400 | `companyKey` missing | `INVALID_COMPANY_KEY` |
| 400 | a date is not `YYYY-MM-DD` | `INVALID_DATE` |
| 400 | `billStatus` is not pending/billed | `INVALID_BILL_STATUS` |
| 400 | `orderNumber` is not a whole number above zero | `INVALID_ORDER_NUMBER` |
| 401 | missing or wrong token on the token route | `UNAUTHENTICATED` |
| 500 | server side | `INTERNAL` |

An unknown `companyKey` is not an error: it returns `200` with an empty `orders`
and `total: 0`.

---

## 2. Write the bill on an order

```
PUT /api/orders/bill             (with the secret)
PUT /api/public/orders/bill      (open)
```

### Inputs (JSON body)

| Field | Required | Meaning |
| --- | --- | --- |
| `companyKey` | yes | The shop, exactly as stored. |
| `orderNumber` | yes | The order, by the number the shop prints. A JSON number, whole, above zero. |
| `billNumber` | yes | The bill number from the billing software. Up to 64 characters. Format is not checked. |
| `billAmount` | no | A JSON number, zero or more. Omitted or `0` means a free line. The column keeps two decimals, so a third is rounded rather than refused. |

### Example request

```
PUT https://157.230.90.0.nip.io/retail/api/orders/bill
Authorization: Bearer <your BILL_TOKEN>
Content-Type: application/json

{
  "companyKey": "SHOP000001",
  "orderNumber": 2,
  "billNumber": "BL/2026/00021",
  "billAmount": 298.50
}
```

```bash
curl -X PUT https://157.230.90.0.nip.io/retail/api/orders/bill \
  -H "Authorization: Bearer $BILL_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"companyKey":"SHOP000001","orderNumber":2,"billNumber":"BL/2026/00021","billAmount":298.50}'

# the same call with no header at all
curl -X PUT https://157.230.90.0.nip.io/retail/api/public/orders/bill \
  -H "Content-Type: application/json" \
  -d '{"companyKey":"SHOP000001","orderNumber":2,"billNumber":"BL/2026/00021","billAmount":298.50}'
```

### Response 200

The bill it stored, and nothing else:

```json
{
  "billStatus": "generated",
  "billNumber": "BL/2026/00021",
  "billAmount": "298.50"
}
```

Read the order back with `GET /api/orders?companyKey=SHOP000001&orderNumber=2`
when you need the rest of it.

Once an order is `generated`, the shop's app stops letting anyone change its
items or its customer. Calling this endpoint again replaces the number and the
amount, which is how a bill is corrected.

### Status codes

| Code | When | `code` in the body |
| --- | --- | --- |
| 200 | saved | - |
| 400 | body is not valid JSON | `INVALID_BODY` |
| 400 | `companyKey` missing | `INVALID_COMPANY_KEY` |
| 400 | `orderNumber` not a whole number above zero | `INVALID_ORDER_NUMBER` |
| 400 | `billNumber` empty or over 64 characters | `INVALID_BILL` |
| 400 | `billAmount` negative or not a number | `INVALID_BILL` |
| 401 | missing or wrong token on the token route (checked before the body is read) | `UNAUTHENTICATED` |
| 404 | unknown company, unknown order number, or an order of another company | `NOT_FOUND` |
| 500 | server side | `INTERNAL` |

Every miss is the same `404 NOT_FOUND`, deliberately: the endpoint never
confirms that another shop's order exists.

---

The shop's own app writes bills through `PUT /api/orders/{id}/bill`, which names
the order by the id this service minted and takes a user's login instead of the
shared secret. It answers with the same three fields. It is not for the billing
software: use the company-and-order-number route above.

---

## Turning the open routes off

The two open routes are the only ones in this service that ask for no
credential. They are two lines in `api/internal/api/server.go`:

```go
mux.HandleFunc("GET /api/public/orders", s.handlePublicBillingOrders)
mux.HandleFunc("PUT /api/public/orders/bill", s.handlePublicSetBillByNumber)
```

Deleting them, committing and pushing closes both: the deploy workflow rebuilds
the container and the paths answer `404`. The token pair is untouched by that,
and so is the shop's own app.
