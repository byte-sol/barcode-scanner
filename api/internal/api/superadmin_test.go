package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Creating a tenant makes the company, its counter and its first admin in one
// transaction, so nobody has to sign in to an empty company.
func TestCreateCompanyWithItsFirstAdmin(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	status, body := call(t, http.MethodPost, "/api/superadmin/companies", owner, map[string]any{
		"companyKey": "shop000003", // stored exactly as it is typed
		"name":       "Verma Traders",
		"admin": map[string]any{
			"fullName": "Neha Verma", "username": "neha", "password": "password123",
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("create company: %d %v", status, body)
	}
	company, _ := body["company"].(map[string]any)
	if company["companyKey"] != "shop000003" {
		t.Fatalf("the key changed case: %v", company)
	}

	// The first admin can sign in and lands in the new company.
	status, loginBody := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "neha", "password": "password123",
	})
	if status != http.StatusOK {
		t.Fatalf("the first admin cannot sign in: %d %v", status, loginBody)
	}
	user, _ := loginBody["user"].(map[string]any)
	if user["companyKey"] != "shop000003" || user["role"] != "admin" {
		t.Fatalf("first admin: %v", user)
	}

	// The counter row exists, so the first order is number 1.
	token := loginBody["token"].(string)
	status, order := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("newco01"), "890"))
	if status != http.StatusCreated || order["orderNumber"] != float64(1) {
		t.Fatalf("first order in a new company: %d %v", status, order)
	}
}

// The key is validated by the API and again by the database: one to ten
// characters of A to Z, a to z and 0 to 9, and nothing else.
func TestCreateCompanyChecksItsKey(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	badKeys := []string{"", "   ", "AB-CD", "TOOLONGKEY1"}
	for _, key := range badKeys {
		status, body := call(t, http.MethodPost, "/api/superadmin/companies", owner, map[string]any{
			"companyKey": key, "name": "X",
			"admin": map[string]any{"fullName": "A", "username": "someone", "password": "password123"},
		})
		if status != http.StatusBadRequest || errorCode(body) != "INVALID_COMPANY_KEY" {
			t.Fatalf("%q: got %d %s", key, status, errorCode(body))
		}
	}

	// Lower case is accepted and kept; one character and ten characters are both
	// good keys. Case is part of the key, so "shop" and "SHOP" are two shops.
	create := func(key, username string) (int, map[string]any) {
		return call(t, http.MethodPost, "/api/superadmin/companies", owner, map[string]any{
			"companyKey": key, "name": "X",
			"admin": map[string]any{"fullName": "A", "username": username, "password": "password123"},
		})
	}
	if status, body := create("A", "shortkeyadmin"); status != http.StatusCreated {
		t.Fatalf("a one-character key: %d %v", status, body)
	}
	if status, body := create("shop", "lowercaseadmin"); status != http.StatusCreated {
		t.Fatalf("a lower case key: %d %v", status, body)
	}
	if status, body := create("SHOP", "uppercaseadmin"); status != http.StatusCreated {
		t.Fatalf("the upper case twin of a lower case key: %d %v", status, body)
	}
	if status, body := create("shop", "secondsameadmin"); status != http.StatusConflict {
		t.Fatalf("the same key twice: %d %v", status, body)
	}
	if status, body := create("SHOP000004", "longkeyadmin"); status != http.StatusCreated {
		t.Fatalf("a ten-character key: %d %v", status, body)
	}

	// A taken key is a conflict, not a silent overwrite.
	if status, body := create("SHOP000004", "secondadmin"); status != http.StatusConflict {
		t.Fatalf("duplicate key: %d %v", status, body)
	}
}

// The key is stored exactly as it is typed and every lookup is case-sensitive:
// "sharma" is a shop of its own, and "SHARMA" is a different shop that does not
// exist until somebody creates it.
func TestCompanyKeyKeepsItsCase(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	status, body := call(t, http.MethodPost, "/api/superadmin/companies", owner, map[string]any{
		"companyKey": " sharma ", // the trim still applies
		"name":       "Sharma Kirana",
		"admin": map[string]any{
			"fullName": "Anita Sharma", "username": "anita", "password": "password123",
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("create company: %d %v", status, body)
	}
	company, _ := body["company"].(map[string]any)
	if company["companyKey"] != "sharma" {
		t.Fatalf("the key was not stored as typed: %v", company)
	}

	// The list reads it back the same way.
	status, body = call(t, http.MethodGet, "/api/superadmin/companies", owner, nil)
	if status != http.StatusOK {
		t.Fatalf("list companies: %d %v", status, body)
	}
	found := ""
	for _, row := range body["companies"].([]any) {
		if row.(map[string]any)["companyKey"] == "sharma" {
			found = "sharma"
		}
	}
	if found != "sharma" {
		t.Fatalf("the list does not show the key as typed: %v", body)
	}

	// The shop signs in and takes an order.
	token := login(t, "anita", "password123")
	number := newOrder(t, token, "case01", "Mohit Bansal", "99001 22334")

	// Billing software naming "SHARMA" is naming a shop that does not exist.
	status, body = callWith(t, http.MethodPut, "/api/orders/bill", billingHeader(), map[string]any{
		"companyKey": "SHARMA", "orderNumber": number, "billNumber": "17", "billAmount": 101,
	})
	if status != http.StatusNotFound {
		t.Fatalf("an upper case key billed the lower case shop: %d %v", status, body)
	}
	// The shop's own spelling works, and stray spaces are still dropped.
	status, body = callWith(t, http.MethodPut, "/api/orders/bill", billingHeader(), map[string]any{
		"companyKey": " sharma ", "orderNumber": number, "billNumber": "17", "billAmount": 101,
	})
	if status != http.StatusOK {
		t.Fatalf("bill with the shop's own key: %d %v", status, body)
	}

	// The read side is just as strict.
	status, body = callWith(t, http.MethodGet, "/api/billing/orders?companyKey=SHARMA", billingHeader(), nil)
	if status != http.StatusOK || body["total"] != float64(0) {
		t.Fatalf("SHARMA read %d %v", status, body)
	}
	status, body = callWith(t, http.MethodGet, "/api/billing/orders?companyKey=sharma", billingHeader(), nil)
	if status != http.StatusOK || body["total"] != float64(1) {
		t.Fatalf("sharma read %d %v", status, body)
	}

	// The superadmin PATCH trims its path and then matches the exact key.
	status, body = call(t, http.MethodPatch, "/api/superadmin/companies/SHARMA", owner, map[string]any{"name": "Nope"})
	if status != http.StatusNotFound {
		t.Fatalf("PATCH on SHARMA touched sharma: %d %v", status, body)
	}
	status, body = call(t, http.MethodPatch, "/api/superadmin/companies/%20sharma%20", owner, map[string]any{"name": "Sharma Kirana and Sons"})
	if status != http.StatusOK {
		t.Fatalf("PATCH on a padded sharma: %d %v", status, body)
	}
	if company, _ := body["company"].(map[string]any); company["companyKey"] != "sharma" {
		t.Fatalf("the PATCH answered with a different key: %v", body)
	}
}

// The console can take an order for any company. The number comes from the
// counter, the lines land with it, and the route keeps the superadmin guard.
func TestSuperadminCreatesAnOrder(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "admin")
	shopAdmin := login(t, "ravi", "password123")

	body := orderBody(uuid("console1"), "890")
	body["companyKey"] = "SHOP000001"

	if status, _ := call(t, http.MethodPost, "/api/superadmin/orders", "", body); status != http.StatusUnauthorized {
		t.Fatalf("no token: %d", status)
	}
	if status, _ := call(t, http.MethodPost, "/api/superadmin/orders", shopAdmin, body); status != http.StatusForbidden {
		t.Fatalf("a shop admin: %d", status)
	}

	status, answer := call(t, http.MethodPost, "/api/superadmin/orders", owner, body)
	if status != http.StatusCreated {
		t.Fatalf("console order: %d %v", status, answer)
	}
	if answer["orderNumber"] != float64(1) {
		t.Fatalf("the first console order did not take number 1: %v", answer)
	}
	orderID, _ := answer["id"].(string)
	var items int
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM order_items WHERE order_id = $1`, orderID).Scan(&items); err != nil {
		t.Fatalf("items: %v", err)
	}
	if items != 1 {
		t.Fatalf("the order has %d lines, wanted 1", items)
	}
	var last int64
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT last_value FROM counters WHERE company_key = 'SHOP000001' AND kind = 'order'`).Scan(&last); err != nil {
		t.Fatalf("counter: %v", err)
	}
	if last != 1 {
		t.Fatalf("the counter is at %d after one console order", last)
	}
	if status, answer := call(t, http.MethodPost, "/api/orders", shopAdmin, orderBody(uuid("console2"), "891")); status != http.StatusCreated {
		t.Fatalf("the shop's own order: %d %v", status, answer)
	} else if answer["orderNumber"] != float64(2) {
		t.Fatalf("the shop's order after a console one: %v", answer)
	}

	missing := orderBody(uuid("console3"), "890")
	missing["companyKey"] = "NOSUCHSHOP"
	if status, answer := call(t, http.MethodPost, "/api/superadmin/orders", owner, missing); status != http.StatusNotFound {
		t.Fatalf("unknown company: %d %v", status, answer)
	}
	empty := map[string]any{"companyKey": "SHOP000001", "customer": map[string]any{"name": "A", "phone": "98765 43210"}, "items": []any{}}
	if status, answer := call(t, http.MethodPost, "/api/superadmin/orders", owner, empty); status != http.StatusBadRequest {
		t.Fatalf("an order with no lines: %d %v", status, answer)
	}
}

// The console's account routes: superadmin only, passwords hashed and never
// echoed, and a created account can actually sign in.
func TestSuperadminAccountRoutes(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "admin")
	shopAdmin := login(t, "ravi", "password123")

	// Every route keeps the guard: no token is 401, a shop admin is 403.
	guarded := []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodPost, "/api/superadmin/users", map[string]any{
			"companyKey": "SHOP000001", "fullName": "A", "username": "nobody1", "password": "x", "role": "user"}},
		{http.MethodPatch, "/api/superadmin/users/00000000-0000-0000-0000-000000000000",
			map[string]any{"isActive": false}},
		{http.MethodPost, "/api/superadmin/users/00000000-0000-0000-0000-000000000000/reset-password",
			map[string]any{"newPassword": "x"}},
		{http.MethodPost, "/api/superadmin/superadmins", map[string]any{"username": "nobody2", "password": "x"}},
		{http.MethodPatch, "/api/superadmin/superadmins/00000000-0000-0000-0000-000000000000",
			map[string]any{"isActive": false}},
		{http.MethodPost, "/api/superadmin/superadmins/00000000-0000-0000-0000-000000000000/reset-password",
			map[string]any{"newPassword": "x"}},
	}
	for _, route := range guarded {
		if status, body := call(t, route.method, route.path, "", route.body); status != http.StatusUnauthorized {
			t.Fatalf("%s %s without a token: %d %v", route.method, route.path, status, body)
		}
		if status, body := call(t, route.method, route.path, shopAdmin, route.body); status != http.StatusForbidden {
			t.Fatalf("%s %s as a shop admin: %d %v", route.method, route.path, status, body)
		}
	}

	// A user created through the console: 201, no password in the answer, and
	// the password it was given signs in.
	status, body := call(t, http.MethodPost, "/api/superadmin/users", owner, map[string]any{
		"companyKey": "SHOP000001", "fullName": "Meena Sharma", "username": "meena", "password": "x", "role": "user",
	})
	if status != http.StatusCreated {
		t.Fatalf("create user: %d %v", status, body)
	}
	if strings.Contains(fmt.Sprint(body), "password") {
		t.Fatalf("the answer carries a password: %v", body)
	}
	user, _ := body["user"].(map[string]any)
	userID, _ := user["id"].(string)
	login(t, "meena", "x")

	// What is stored is a hash, not what was typed.
	var stored string
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE username = 'meena'`).Scan(&stored); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if stored == "x" || !strings.HasPrefix(stored, "$2") {
		t.Fatalf("the password was not hashed: %q", stored)
	}

	// A reset changes what signs in, and the old password stops working.
	if status, body := call(t, http.MethodPost, "/api/superadmin/users/"+userID+"/reset-password", owner,
		map[string]any{"newPassword": "y"}); status != http.StatusNoContent {
		t.Fatalf("reset: %d %v", status, body)
	}
	login(t, "meena", "y")
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "meena", "password": "x"}); status != http.StatusUnauthorized {
		t.Fatalf("the old password still signs in: %d %v", status, body)
	}

	// A superadmin can change a user in any company.
	if status, body := call(t, http.MethodPatch, "/api/superadmin/users/"+userID, owner,
		map[string]any{"fullName": "Meena Sharma Devi", "isActive": true}); status != http.StatusOK {
		t.Fatalf("update user: %d %v", status, body)
	}

	// A platform account created through the console can sign in too.
	status, body = call(t, http.MethodPost, "/api/superadmin/superadmins", owner,
		map[string]any{"username": "second", "password": "z"})
	if status != http.StatusCreated {
		t.Fatalf("create superadmin: %d %v", status, body)
	}
	if strings.Contains(fmt.Sprint(body), "password") {
		t.Fatalf("the answer carries a password: %v", body)
	}
	second, _ := body["superadmin"].(map[string]any)
	secondID, _ := second["id"].(string)
	secondToken := login(t, "second", "z")
	if status, body := call(t, http.MethodGet, "/api/superadmin/companies", secondToken, nil); status != http.StatusOK {
		t.Fatalf("the new platform account cannot use the console: %d %v", status, body)
	}

	// Renaming it and resetting its password both work.
	if status, body := call(t, http.MethodPatch, "/api/superadmin/superadmins/"+secondID, owner,
		map[string]any{"username": "third"}); status != http.StatusOK {
		t.Fatalf("rename superadmin: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, "/api/superadmin/superadmins/"+secondID+"/reset-password", owner,
		map[string]any{"newPassword": "w"}); status != http.StatusNoContent {
		t.Fatalf("reset superadmin password: %d %v", status, body)
	}
	login(t, "third", "w")
}

// The browser fills what the server owns. A new order without a number takes the
// next one from its company's counter inside the same transaction, a supplied
// number is kept, a duplicate is refused, and a generated column cannot be typed
// in on insert or typed over on update.
func TestTableBrowserFillsGeneratedColumns(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")

	insertOrder := func(values map[string]any) (int, map[string]any) {
		return call(t, http.MethodPost, "/api/superadmin/tables/orders", owner, map[string]any{"values": values})
	}
	order := func(seed string, extra map[string]any) map[string]any {
		values := map[string]any{
			"company_key": "SHOP000001", "client_ref": uuid(seed),
			"customer_name": "Anita Sharma", "customer_phone": "98765 43210",
		}
		for key, value := range extra {
			values[key] = value
		}
		return values
	}

	// No number given: the counter hands out 1, then 2.
	for want := 1; want <= 2; want++ {
		status, body := insertOrder(order("tborder"+strconv.Itoa(want), nil))
		if status != http.StatusCreated {
			t.Fatalf("insert order %d: %d %v", want, status, body)
		}
		row, _ := body["row"].(map[string]any)
		if got := fmt.Sprint(row["order_number"]); got != strconv.Itoa(want) {
			t.Fatalf("the browser gave order_number %s, wanted %d: %v", got, want, row)
		}
	}
	var last int64
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT last_value FROM counters WHERE company_key = 'SHOP000001' AND kind = 'order'`).Scan(&last); err != nil {
		t.Fatalf("counter: %v", err)
	}
	if last != 2 {
		t.Fatalf("the counter drifted to %d", last)
	}

	// A number the caller names is kept.
	status, body := insertOrder(order("tborder41", map[string]any{"order_number": 41}))
	if status != http.StatusCreated {
		t.Fatalf("insert with a number: %d %v", status, body)
	}
	if row, _ := body["row"].(map[string]any); fmt.Sprint(row["order_number"]) != "41" {
		t.Fatalf("the number was not kept: %v", body)
	}

	// The same number again is refused by the unique index.
	status, body = insertOrder(order("tborder41b", map[string]any{"order_number": 41}))
	if status != http.StatusConflict {
		t.Fatalf("a duplicate order number: %d %v", status, body)
	}

	// A generated column is refused on insert, naming why.
	status, body = insertOrder(order("tbgen", map[string]any{"created_at": "2020-01-01T00:00:00Z"}))
	if status != http.StatusBadRequest || errorCode(body) != "COLUMN_READ_ONLY" {
		t.Fatalf("created_at on insert: %d %v", status, body)
	}

	// And it cannot be typed over on update either.
	status, body = call(t, http.MethodPatch, "/api/superadmin/tables/orders", owner, map[string]any{
		"key":     map[string]any{"id": "00000000-0000-0000-0000-000000000000"},
		"changes": map[string]any{"order_number": 99},
	})
	if status != http.StatusBadRequest || errorCode(body) != "COLUMN_READ_ONLY" {
		t.Fatalf("order_number on update: %d %v", status, body)
	}

	// Adding a row to a table with no generated value still works.
	status, body = call(t, http.MethodPost, "/api/superadmin/tables/companies", owner, map[string]any{
		"values": map[string]any{"company_key": "SHOP000002", "name": "Verma Traders"},
	})
	if status != http.StatusCreated {
		t.Fatalf("insert company: %d %v", status, body)
	}
}

// The table browser only knows the tables on its whitelist, and only the columns
// the catalogue reported.
func TestTableBrowserRefusesNamesOffTheWhitelist(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	if status, body := call(t, http.MethodGet, "/api/superadmin/tables/secrets", owner, nil); status != http.StatusNotFound {
		t.Fatalf("an unknown table was accepted: %d %v", status, body)
	}
	status, body := call(t, http.MethodGet, "/api/superadmin/tables/orders", owner, nil)
	if status != http.StatusOK {
		t.Fatalf("browse orders: %d %v", status, body)
	}

	// A column that is not in the table is refused before any SQL is built.
	status, body = call(t, http.MethodPatch, "/api/superadmin/tables/companies", owner, map[string]any{
		"key":     map[string]any{"company_key": "SHOP000001"},
		"changes": map[string]any{"name; DROP TABLE orders": "x"},
	})
	if status != http.StatusBadRequest || errorCode(body) != "UNKNOWN_COLUMN" {
		t.Fatalf("an invented column was accepted: %d %v", status, body)
	}

	// The company key is the tenancy root, so the browser cannot change it.
	createCompany(t, "SHOP000001", "Sharma Kirana")
	status, body = call(t, http.MethodPatch, "/api/superadmin/tables/companies", owner, map[string]any{
		"key":     map[string]any{"company_key": "SHOP000001"},
		"changes": map[string]any{"company_key": "SHOP000009"},
	})
	if status != http.StatusBadRequest || errorCode(body) != "COLUMN_READ_ONLY" {
		t.Fatalf("the browser changed a company key: %d %v", status, body)
	}

	// A password hash is never typed into a grid either.
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	status, body = call(t, http.MethodPatch, "/api/superadmin/tables/users", owner, map[string]any{
		"key":     map[string]any{"id": "00000000-0000-0000-0000-000000000000"},
		"changes": map[string]any{"password_hash": "x"},
	})
	if status != http.StatusBadRequest || errorCode(body) != "COLUMN_READ_ONLY" {
		t.Fatalf("the browser wrote a password hash: %d %v", status, body)
	}
}

// Full CRUD through the table browser: create a row, change a cell, delete it.
func TestTableBrowserCreateUpdateDelete(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	status, body := call(t, http.MethodPost, "/api/superadmin/tables/companies", owner, map[string]any{
		"values": map[string]any{"company_key": "SHOP000005", "name": "Gupta Store"},
	})
	if status != http.StatusCreated {
		t.Fatalf("insert row: %d %v", status, body)
	}
	row, _ := body["row"].(map[string]any)
	if row["company_key"] != "SHOP000005" || row["name"] != "Gupta Store" {
		t.Fatalf("inserted row: %v", row)
	}

	status, body = call(t, http.MethodPatch, "/api/superadmin/tables/companies", owner, map[string]any{
		"key":     map[string]any{"company_key": "SHOP000005"},
		"changes": map[string]any{"name": "Gupta General Store", "is_active": false},
	})
	if status != http.StatusOK {
		t.Fatalf("update row: %d %v", status, body)
	}
	row, _ = body["row"].(map[string]any)
	if row["name"] != "Gupta General Store" || row["is_active"] != "false" {
		t.Fatalf("updated row: %v", row)
	}

	status, body = call(t, http.MethodGet, "/api/superadmin/tables/companies?q=Gupta", owner, nil)
	if status != http.StatusOK {
		t.Fatalf("search: %d %v", status, body)
	}
	rows, _ := body["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("search returned %d rows: %v", len(rows), body)
	}

	if status, body := call(t, http.MethodDelete, "/api/superadmin/tables/companies", owner, map[string]any{
		"key": map[string]any{"company_key": "SHOP000005"},
	}); status != http.StatusNoContent {
		t.Fatalf("delete row: %d %v", status, body)
	}
	status, body = call(t, http.MethodGet, "/api/superadmin/tables/companies?q=Gupta", owner, nil)
	if rows, _ := body["rows"].([]any); status != http.StatusOK || len(rows) != 0 {
		t.Fatalf("the row survived the delete: %d %v", status, body)
	}
}

// A row other rows still point at comes back as a foreign key error, and the
// database's own message is shown.
func TestTableBrowserShowsForeignKeyErrors(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	if status, body := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("fk01"), "890")); status != http.StatusCreated {
		t.Fatalf("create order: %d %v", status, body)
	}

	status, body := call(t, http.MethodDelete, "/api/superadmin/tables/companies", owner, map[string]any{
		"key": map[string]any{"company_key": "SHOP000001"},
	})
	if status != http.StatusConflict || errorCode(body) != "FK_VIOLATION" {
		t.Fatalf("deleting a company with orders: %d %v", status, body)
	}
	detail, _ := body["error"].(map[string]any)
	if message, _ := detail["message"].(string); message == "" {
		t.Fatalf("the foreign key error carried no message: %v", body)
	}
}

// The superadmin sees every company with its counts, and can rename one but not
// re-key it.
func TestCompanyListAndRename(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("listco1"), "890"))

	status, body := call(t, http.MethodGet, "/api/superadmin/companies", owner, nil)
	if status != http.StatusOK {
		t.Fatalf("companies: %d %v", status, body)
	}
	companies, _ := body["companies"].([]any)
	if len(companies) != 1 {
		t.Fatalf("companies: %v", body)
	}
	first, _ := companies[0].(map[string]any)
	if first["userCount"] != float64(1) || first["orderCount"] != float64(1) {
		t.Fatalf("counts: %v", first)
	}

	status, body = call(t, http.MethodPatch, "/api/superadmin/companies/SHOP000001", owner,
		map[string]any{"name": "Sharma Kirana and Sons"})
	if status != http.StatusOK {
		t.Fatalf("rename: %d %v", status, body)
	}
	company, _ := body["company"].(map[string]any)
	if company["name"] != "Sharma Kirana and Sons" || company["companyKey"] != "SHOP000001" {
		t.Fatalf("renamed company: %v", company)
	}
}
