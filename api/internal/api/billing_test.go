package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// billingHeader is the shared secret the partner sends.
func billingHeader() map[string]string {
	return map[string]string{"Authorization": "Bearer test-bill-token"}
}

// newOrder creates one order and returns its number.
func newOrder(t *testing.T, token, seed, name, phone string) float64 {
	t.Helper()
	body := orderBody(uuid(seed), "890")
	body["customer"] = map[string]any{"name": name, "phone": phone, "address1": "12, Model Town"}
	status, created := call(t, http.MethodPost, "/api/orders", token, body)
	if status != http.StatusCreated {
		t.Fatalf("create %s: %d %v", name, status, created)
	}
	return created["orderNumber"].(float64)
}

// The tenant read needs the shared secret. A wrong one is a 401, and no
// Authorization header at all is a 401 too - never an anonymous read. A real
// login is not a shared secret either, so it gets the app's own list instead.
func TestTheTenantReadNeedsTheSharedToken(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	newOrder(t, token, "bill01", "Anita", "98765 43210")

	for _, headers := range []map[string]string{
		nil,
		{"Authorization": "Bearer not-the-token"},
	} {
		status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001", headers, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("headers %v: got %d %v, wanted 401", headers, status, body)
		}
	}

	// A login reaches the route too, but as the app: its own company's light
	// list, not the tenant envelope the shared token gets.
	status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001",
		map[string]string{"Authorization": "Bearer " + token}, nil)
	if status != http.StatusOK {
		t.Fatalf("a login on the read route: %d %v", status, body)
	}
	if _, isTenantRead := body["total"]; isTenantRead {
		t.Fatalf("a login got the tenant envelope: %v", body)
	}
}

// Every answer is one company's, and a key with no orders is an empty list
// rather than an error.
func TestBillingOrdersAreScopedToOneCompany(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")
	newOrder(t, ravi, "bill02", "Anita Sharma", "98765 43210")
	newOrder(t, neha, "bill03", "Kavita Rani", "99887 76655")

	for _, pair := range []struct{ key, name string }{
		{"SHOP000001", "Anita Sharma"},
		{"SHOP000002", "Kavita Rani"},
	} {
		status, body := callWith(t, http.MethodGet, "/api/orders?companyKey="+pair.key, billingHeader(), nil)
		if status != http.StatusOK {
			t.Fatalf("%s: %d %v", pair.key, status, body)
		}
		orders, _ := body["orders"].([]any)
		if len(orders) != 1 || body["total"] != float64(1) {
			t.Fatalf("%s saw %v", pair.key, body)
		}
		order, _ := orders[0].(map[string]any)
		customer, _ := order["customer"].(map[string]any)
		if customer["name"] != pair.name {
			t.Fatalf("%s saw another company's order: %v", pair.key, customer)
		}
	}

	// A key nobody has: an empty list, not an error, and not another shop's rows.
	status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000099", billingHeader(), nil)
	if status != http.StatusOK || body["total"] != float64(0) || len(body["orders"].([]any)) != 0 {
		t.Fatalf("an unknown key: %d %v", status, body)
	}

	// Order 1 exists in both shops. Each key sees its own, so the number alone
	// never crosses a company.
	for _, pair := range []struct{ key, name string }{
		{"SHOP000001", "Anita Sharma"},
		{"SHOP000002", "Kavita Rani"},
	} {
		status, body := callWith(t, http.MethodGet, "/api/orders?orderNumber=1&companyKey="+pair.key, billingHeader(), nil)
		if status != http.StatusOK || body["total"] != float64(1) {
			t.Fatalf("%s order 1: %d %v", pair.key, status, body)
		}
		order, _ := body["orders"].([]any)[0].(map[string]any)
		if customer, _ := order["customer"].(map[string]any); customer["name"] != pair.name {
			t.Fatalf("%s order 1 returned %v", pair.key, customer)
		}
	}

	// A number that key does not have is an empty list, not another shop's row.
	status, body = callWith(t, http.MethodGet, "/api/orders?orderNumber=99&companyKey=SHOP000001", billingHeader(), nil)
	if status != http.StatusOK || body["total"] != float64(0) || len(body["orders"].([]any)) != 0 {
		t.Fatalf("an unknown number: %d %v", status, body)
	}
}

// The business date is the shop's own day, and each filter narrows the list.
func TestBillingOrdersFilters(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	first := newOrder(t, token, "bill04", "Anita Sharma", "98765 43210")
	newOrder(t, token, "bill05", "Sunita Devi", "98123 45678")
	third := newOrder(t, token, "bill06", "Mohit Bansal", "99001 22334")

	// Bill the first one.
	status, body := callWith(t, http.MethodPut, "/api/orders/bill", billingHeader(), map[string]any{
		"companyKey": "SHOP000001", "orderNumber": first, "billNumber": "17", "billAmount": 101,
	})
	if status != http.StatusOK {
		t.Fatalf("bill: %d %v", status, body)
	}

	// Move the third order three days back, so the day filters have something
	// to leave out.
	oldDay := time.Now().In(ist).AddDate(0, 0, -3).Format("2006-01-02")
	if _, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE orders SET created_at = $2::timestamptz WHERE company_key = 'SHOP000001' AND order_number = $1`,
		int64(third), oldDay+"T10:00:00+05:30"); err != nil {
		t.Fatalf("backdate: %v", err)
	}

	list := func(query string) map[string]any {
		t.Helper()
		status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001"+query, billingHeader(), nil)
		if status != http.StatusOK {
			t.Fatalf("%s: %d %v", query, status, body)
		}
		return body
	}
	total := func(query string) float64 {
		t.Helper()
		return list(query)["total"].(float64)
	}

	// With no date at all the list is every order the company has, however old.
	if got := total(""); got != 3 {
		t.Fatalf("no date: %v", got)
	}
	// Today is the two that were made today.
	if got := total("&date=" + time.Now().In(ist).Format("2006-01-02")); got != 2 {
		t.Fatalf("today: %v", got)
	}
	if got := total("&date=" + oldDay); got != 1 {
		t.Fatalf("the old day: %v", got)
	}
	if got := total("&dateFrom=" + oldDay + "&dateTo=" + time.Now().In(ist).Format("2006-01-02")); got != 3 {
		t.Fatalf("a range covering both days: %v", got)
	}
	// date wins over a range when both are sent.
	if got := total("&date=" + oldDay + "&dateFrom=2000-01-01&dateTo=2000-01-02"); got != 1 {
		t.Fatalf("date beside a range: %v", got)
	}
	if got := total(fmt.Sprintf("&orderNumber=%d", int64(first))); got != 1 {
		t.Fatalf("by number: %v", got)
	}
	if got := total("&billStatus=billed"); got != 1 {
		t.Fatalf("billed: %v", got)
	}
	if got := total("&billStatus=pending"); got != 2 {
		t.Fatalf("every pending order: %v", got)
	}
	if got := total("&billStatus=pending&date=" + time.Now().In(ist).Format("2006-01-02")); got != 1 {
		t.Fatalf("pending today: %v", got)
	}
	// A phone written with spaces still matches the digits.
	if got := total("&customerPhone=9812345678"); got != 1 {
		t.Fatalf("by phone: %v", got)
	}
	if got := total("&customerPhone=0000000000"); got != 0 {
		t.Fatalf("by a phone nobody has: %v", got)
	}

	// Bad input is refused, and says which field.
	for _, c := range []struct{ query, code string }{
		{"&billStatus=paid", "INVALID_BILL_STATUS"},
		{"&date=25-12-2026", "INVALID_DATE"},
		{"&orderNumber=zero", "INVALID_ORDER_NUMBER"},
	} {
		status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001"+c.query, billingHeader(), nil)
		if status != http.StatusBadRequest || errorCode(body) != c.code {
			t.Fatalf("%s: %d %v", c.query, status, body)
		}
	}
	status, body = callWith(t, http.MethodGet, "/api/orders", billingHeader(), nil)
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_COMPANY_KEY" {
		t.Fatalf("no company key: %d %v", status, body)
	}
}

// A page says how many orders the filter matched, and the newest comes first.
func TestBillingOrdersPage(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	for at := 0; at < 5; at++ {
		newOrder(t, token, fmt.Sprintf("page%02d", at), fmt.Sprintf("Customer %d", at), "98765 43210")
	}

	status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001&pageSize=2", billingHeader(), nil)
	if status != http.StatusOK {
		t.Fatalf("page one: %d %v", status, body)
	}
	if body["total"] != float64(5) || body["page"] != float64(1) || body["pageSize"] != float64(2) {
		t.Fatalf("page one: %v", body)
	}
	orders, _ := body["orders"].([]any)
	if len(orders) != 2 {
		t.Fatalf("page one had %d orders", len(orders))
	}
	first, _ := orders[0].(map[string]any)
	second, _ := orders[1].(map[string]any)
	if first["orderNumber"].(float64) <= second["orderNumber"].(float64) {
		t.Fatalf("not newest first: %v then %v", first["orderNumber"], second["orderNumber"])
	}

	// The last page holds the remainder and still reports the whole count.
	status, body = callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001&page=3&pageSize=2", billingHeader(), nil)
	if status != http.StatusOK || body["total"] != float64(5) || len(body["orders"].([]any)) != 1 {
		t.Fatalf("page three: %d %v", status, body)
	}

	// A page beyond the end is an empty list, not an error.
	status, body = callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001&page=9&pageSize=2", billingHeader(), nil)
	if status != http.StatusOK || len(body["orders"].([]any)) != 0 || body["total"] != float64(5) {
		t.Fatalf("past the end: %d %v", status, body)
	}

	// The ceiling is 200 a page.
	status, body = callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001&pageSize=500", billingHeader(), nil)
	if status != http.StatusOK || body["pageSize"] != float64(200) {
		t.Fatalf("a page size over the ceiling: %d %v", status, body)
	}
}

// One order, read out of the list, in the same vocabulary the shop's own order
// screen uses.
func TestBillingOrderDetailByNumber(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	number := newOrder(t, token, "single01", "Anita Sharma", "98765 43210")
	status, body := callWith(t, http.MethodPut, "/api/orders/bill", billingHeader(), map[string]any{
		"companyKey": "SHOP000001", "orderNumber": number, "billNumber": "BL/2026/00021", "billAmount": 101,
	})
	if status != http.StatusOK {
		t.Fatalf("bill: %d %v", status, body)
	}

	status, listed := callWith(t, http.MethodGet,
		fmt.Sprintf("/api/orders?companyKey=SHOP000001&orderNumber=%d", int64(number)), billingHeader(), nil)
	if status != http.StatusOK || listed["total"] != float64(1) {
		t.Fatalf("single: %d %v", status, listed)
	}
	body, _ = listed["orders"].([]any)[0].(map[string]any)
	if body["orderNumber"].(float64) != number || body["id"] == "" {
		t.Fatalf("single: %v", body)
	}
	customer, _ := body["customer"].(map[string]any)
	if customer["name"] != "Anita Sharma" || customer["phone"] != "98765 43210" || customer["address1"] != "12, Model Town" {
		t.Fatalf("customer: %v", customer)
	}
	bill, _ := body["bill"].(map[string]any)
	if bill["status"] != "generated" || bill["number"] != "BL/2026/00021" || bill["amount"] != "101.00" {
		t.Fatalf("bill: %v", bill)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items: %v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["barcode"] != "890" || item["quantity"] != float64(2) || item["rate"] != "50.50" || item["value"] != "101.00" {
		t.Fatalf("item: %v", item)
	}
	totals, _ := body["totals"].(map[string]any)
	if totals["itemCount"] != float64(1) || totals["totalQuantity"] != float64(2) || totals["totalValue"] != "101.00" {
		t.Fatalf("totals: %v", totals)
	}
	if body["createdAt"] == "" || body["createdBy"] == nil {
		t.Fatalf("missing the timestamps or the creator: %v", body)
	}

	// A missing company key is refused; the number filter itself is covered with
	// the other filters.
	status, body = callWith(t, http.MethodGet, "/api/orders", billingHeader(), nil)
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_COMPANY_KEY" {
		t.Fatalf("no company key: %d %v", status, body)
	}
}

// One read route, two callers. The shared token names the company and gets the
// full orders, lines and totals included; a signed-in user gets their own
// company's light list and cannot reach another company whatever the query says.
func TestOneOrderReadRouteTwoCallers(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "admin")
	createUser(t, "SHOP000002", "neha", "password123", "admin")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")

	raviOrder := newOrder(t, ravi, "read01", "Anita Sharma", "98765 43210")
	nehaOrder := newOrder(t, neha, "read02", "Kavita Rani", "98123 45678")

	status, body := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000002", billingHeader(), nil)
	if status != http.StatusOK {
		t.Fatalf("the shared token could not read: %d %v", status, body)
	}
	if body["total"] != float64(1) || body["page"] != float64(1) || body["pageSize"] != float64(50) {
		t.Fatalf("the envelope changed: %v", body)
	}
	orders, _ := body["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("wanted one order: %v", body)
	}
	first, _ := orders[0].(map[string]any)
	if first["orderNumber"] != nehaOrder {
		t.Fatalf("read the wrong company's order: %v", first)
	}
	if items, _ := first["items"].([]any); len(items) != 1 {
		t.Fatalf("the lines are missing: %v", first)
	}

	if status, body := callWith(t, http.MethodGet, "/api/orders", billingHeader(), nil); status != http.StatusBadRequest || errorCode(body) != "INVALID_COMPANY_KEY" {
		t.Fatalf("no companyKey: %d %v", status, body)
	}
	if status, _ := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001",
		map[string]string{"Authorization": "Bearer wrong-token"}, nil); status != http.StatusUnauthorized {
		t.Fatalf("a wrong token: %d", status)
	}
	if status, _ := call(t, http.MethodGet, "/api/orders?companyKey=SHOP000001", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("no token: %d", status)
	}

	status, body = call(t, http.MethodGet, "/api/orders?companyKey=SHOP000002", ravi, nil)
	if status != http.StatusOK {
		t.Fatalf("the app's own list: %d %v", status, body)
	}
	if _, isBilling := body["total"]; isBilling {
		t.Fatalf("the app's list took the billing envelope: %v", body)
	}
	orders, _ = body["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("wanted one order for ravi: %v", body)
	}
	first, _ = orders[0].(map[string]any)
	if first["orderNumber"] != raviOrder {
		t.Fatalf("ravi read another company's order: %v", first)
	}
	if _, hasItems := first["items"]; hasItems {
		t.Fatalf("the light list carries lines now: %v", first)
	}
}
