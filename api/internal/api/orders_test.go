package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Order numbers are serial per company and come from the counter inside the
// same transaction as the order.
func TestOrderNumbersAreSerialPerCompany(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "user")
	tokenA := login(t, "ravi", "password123")
	tokenB := login(t, "neha", "password123")

	for i, want := range []float64{1, 2, 3} {
		status, body := call(t, http.MethodPost, "/api/orders", tokenA,
			orderBody(uuid("serial"+string(rune('a'+i))), "890123456789"+string(rune('0'+i))))
		if status != http.StatusCreated {
			t.Fatalf("create %d: %d %v", i, status, body)
		}
		if body["orderNumber"] != want {
			t.Fatalf("order %d got number %v, wanted %v", i, body["orderNumber"], want)
		}
	}

	// The other company starts its own series.
	status, body := call(t, http.MethodPost, "/api/orders", tokenB, orderBody(uuid("other1"), "999"))
	if status != http.StatusCreated || body["orderNumber"] != float64(1) {
		t.Fatalf("second company's first order: %d %v", status, body)
	}
}

// A double tap or a retry after a dropped response must not create two orders.
func TestRepeatedClientRefReturnsTheSameOrder(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	ref := uuid("replay01")

	status, first := call(t, http.MethodPost, "/api/orders", token, orderBody(ref, "8901234567890"))
	if status != http.StatusCreated {
		t.Fatalf("first create: %d %v", status, first)
	}
	status, second := call(t, http.MethodPost, "/api/orders", token, orderBody(ref, "8901234567890"))
	if status != http.StatusOK {
		t.Fatalf("replay answered %d, wanted 200: %v", status, second)
	}
	if first["id"] != second["id"] || first["orderNumber"] != second["orderNumber"] {
		t.Fatalf("replay made a different order: %v then %v", first, second)
	}

	var count int
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM orders WHERE company_key = 'SHOP000001'`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("%d orders were stored, wanted 1", count)
	}
}

// The item rules: quantity zero, a blank barcode, a duplicate barcode, and the
// customer fields that are required because they are NOT NULL.
func TestOrderItemAndCustomerValidation(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	cases := []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{
			name: "quantity zero",
			body: map[string]any{"clientRef": uuid("v1"), "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"},
				"items": []map[string]any{{"barcode": "890", "quantity": 0, "rate": 10}}},
			status: http.StatusBadRequest, code: "INVALID_ITEM",
		},
		{
			name: "blank barcode",
			body: map[string]any{"clientRef": uuid("v2"), "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"},
				"items": []map[string]any{{"barcode": "   ", "quantity": 1, "rate": 10}}},
			status: http.StatusBadRequest, code: "INVALID_ITEM",
		},
		{
			name: "duplicate barcode",
			body: map[string]any{"clientRef": uuid("v3"), "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"},
				"items": []map[string]any{
					{"barcode": "890", "quantity": 1, "rate": 10},
					{"barcode": "890", "quantity": 2, "rate": 10}}},
			status: http.StatusConflict, code: "DUPLICATE_BARCODE",
		},
		{
			name: "no items",
			body: map[string]any{"clientRef": uuid("v4"), "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"}, "items": []map[string]any{}},
			status: http.StatusBadRequest, code: "EMPTY_ORDER",
		},
		{
			name: "no phone",
			body: map[string]any{"clientRef": uuid("v5"), "customer": map[string]any{
				"name": "A", "address1": "x"},
				"items": []map[string]any{{"barcode": "890", "quantity": 1, "rate": 10}}},
			status: http.StatusBadRequest, code: "INVALID_CUSTOMER",
		},
		{
			name: "no name",
			body: map[string]any{"clientRef": uuid("v6"), "customer": map[string]any{
				"phone": "1"},
				"items": []map[string]any{{"barcode": "890", "quantity": 1, "rate": 10}}},
			status: http.StatusBadRequest, code: "INVALID_CUSTOMER",
		},
		{
			name: "negative rate",
			body: map[string]any{"clientRef": uuid("v7"), "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"},
				"items": []map[string]any{{"barcode": "890", "quantity": 1, "rate": -1}}},
			status: http.StatusBadRequest, code: "INVALID_ITEM",
		},
		{
			name: "clientRef is not a uuid",
			body: map[string]any{"clientRef": "not-a-uuid", "customer": map[string]any{
				"name": "A", "phone": "1", "address1": "x"},
				"items": []map[string]any{{"barcode": "890", "quantity": 1, "rate": 10}}},
			status: http.StatusBadRequest, code: "INVALID_CLIENT_REF",
		},
	}
	for _, c := range cases {
		status, body := call(t, http.MethodPost, "/api/orders", token, c.body)
		if status != c.status || errorCode(body) != c.code {
			t.Fatalf("%s: got %d %s, wanted %d %s (%v)", c.name, status, errorCode(body), c.status, c.code, body)
		}
	}

	var count int
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM orders`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("%d orders were stored by requests that should have failed", count)
	}
}

// Only the customer's name and phone are required. The address, the state and
// the PIN code may all be left out, and the state and PIN are stored on their
// own columns.
func TestOnlyNameAndPhoneAreRequired(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", token, map[string]any{
		"clientRef": uuid("bare"),
		"customer":  map[string]any{"name": "Sunita Devi", "phone": "98765 43210"},
		"items":     []map[string]any{{"barcode": "890", "quantity": 1, "rate": 10}},
	})
	if status != http.StatusCreated {
		t.Fatalf("an order with no address was refused: %d %v", status, created)
	}

	_, detail := call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	customer, _ := detail["customer"].(map[string]any)
	if customer["address1"] != "" || customer["state"] != "" || customer["pincode"] != "" {
		t.Fatalf("an empty address came back as %v", customer)
	}

	// The state and the PIN are kept as their own fields, not inside the city line.
	status, created = call(t, http.MethodPost, "/api/orders", token, map[string]any{
		"clientRef": uuid("stated"),
		"customer": map[string]any{
			"name": "Ravi Kumar", "phone": "98765",
			"address1": "12, Model Town", "address3": "Patiala",
			"state": "Punjab", "pincode": "147001",
		},
		"items": []map[string]any{{"barcode": "891", "quantity": 1, "rate": 10}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}
	_, detail = call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	customer, _ = detail["customer"].(map[string]any)
	if customer["state"] != "Punjab" || customer["pincode"] != "147001" {
		t.Fatalf("the state and PIN were not stored: %v", customer)
	}

	// A PIN code that is not digits is refused rather than stored.
	status, body := call(t, http.MethodPost, "/api/orders", token, map[string]any{
		"clientRef": uuid("badpin"),
		"customer":  map[string]any{"name": "A", "phone": "1", "pincode": "14700A"},
		"items":     []map[string]any{{"barcode": "892", "quantity": 1, "rate": 10}},
	})
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_CUSTOMER" {
		t.Fatalf("a PIN code of letters: %d %v", status, body)
	}
}

// A blank rate is zero, not a missing value: the column is NOT NULL with a
// default, and the totals treat it as zero.
func TestBlankRateIsStoredAsZero(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	body := map[string]any{
		"clientRef": uuid("blankrate"),
		"customer":  map[string]any{"name": "A", "phone": "1", "address1": "x"},
		"items": []map[string]any{
			{"barcode": "890", "quantity": 2, "rate": nil},
			{"barcode": "891", "quantity": 3, "rate": 10},
		},
	}
	status, created := call(t, http.MethodPost, "/api/orders", token, body)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}

	status, detail := call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	if status != http.StatusOK {
		t.Fatalf("get: %d %v", status, detail)
	}
	items, _ := detail["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items: %v", items)
	}
	first, _ := items[0].(map[string]any)
	if first["rate"] != "0.00" {
		t.Fatalf("a blank rate was stored as %v, wanted 0.00", first["rate"])
	}
	totals, _ := detail["totals"].(map[string]any)
	if totals["totalValue"] != "30.00" || totals["totalQuantity"] != float64(5) || totals["itemCount"] != float64(2) {
		t.Fatalf("totals: %v", totals)
	}
}

// The shop list is the caller's own orders for one IST day.
func TestListOrdersShowsOnlyTheCallersOrders(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000001", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")

	if status, body := call(t, http.MethodPost, "/api/orders", ravi, orderBody(uuid("list01"), "890")); status != http.StatusCreated {
		t.Fatalf("ravi create: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, "/api/orders", neha, orderBody(uuid("list02"), "891")); status != http.StatusCreated {
		t.Fatalf("neha create: %d %v", status, body)
	}

	status, body := call(t, http.MethodGet, "/api/orders", ravi, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d %v", status, body)
	}
	orders, _ := body["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("ravi sees %d orders, wanted 1", len(orders))
	}
	row, _ := orders[0].(map[string]any)
	if row["orderNumber"] != float64(1) {
		t.Fatalf("row: %v", row)
	}
	totals, _ := body["totals"].(map[string]any)
	if totals["totalValue"] != "101.00" || totals["orders"] != float64(1) {
		t.Fatalf("day totals: %v", totals)
	}
}

// Editing an order replaces the customer and the whole item list, and deleting
// removes it. Both are only for an order that has no bill.
func TestEditAndDeleteOrder(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("edit01"), "890"))
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}
	id := created["id"].(string)

	status, updated := call(t, http.MethodPut, "/api/orders/"+id, token, map[string]any{
		"customer": map[string]any{"name": "Ravi K", "phone": "99999", "address1": "New address"},
		"items": []map[string]any{
			{"barcode": "777", "quantity": 5, "rate": 2},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("update: %d %v", status, updated)
	}
	if updated["orderNumber"] != created["orderNumber"] {
		t.Fatalf("the order number changed on edit: %v then %v", created["orderNumber"], updated["orderNumber"])
	}
	items, _ := updated["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items after replace: %v", items)
	}
	customer, _ := updated["customer"].(map[string]any)
	if customer["address1"] != "New address" {
		t.Fatalf("customer was not replaced: %v", customer)
	}

	if status, body := call(t, http.MethodDelete, "/api/orders/"+id, token, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d %v", status, body)
	}
	if status, body := call(t, http.MethodGet, "/api/orders/"+id, token, nil); status != http.StatusNotFound {
		t.Fatalf("a deleted order is still readable: %d %v", status, body)
	}

	// The next order takes the next number: a deletion leaves a gap on purpose.
	status, next := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("edit02"), "891"))
	if status != http.StatusCreated || next["orderNumber"] != float64(2) {
		t.Fatalf("number after a deletion: %d %v", status, next)
	}
}

// The address is three lines of at most 125 characters: a line of exactly 125 is
// stored, an empty line comes back empty, and a longer line is refused with a
// message that names the line instead of failing in the database.
func TestAddressIsThreeLinesOfOneHundredTwentyFiveCharacters(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	exact := strings.Repeat("a", 125)
	body := map[string]any{
		"clientRef": uuid("addr01"),
		"customer": map[string]any{
			"name": "Ravi Kumar", "phone": "98765 43210",
			"address1": exact, "address3": "Patiala 147001",
		},
		"items": []map[string]any{{"barcode": "890", "quantity": 1, "rate": 10}},
	}
	status, created := call(t, http.MethodPost, "/api/orders", token, body)
	if status != http.StatusCreated {
		t.Fatalf("a line of exactly 125 characters was refused: %d %v", status, created)
	}

	status, detail := call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	if status != http.StatusOK {
		t.Fatalf("get: %d %v", status, detail)
	}
	customer, _ := detail["customer"].(map[string]any)
	if customer["address1"] != exact || customer["address2"] != "" || customer["address3"] != "Patiala 147001" {
		t.Fatalf("the three address lines did not round-trip: %v", customer)
	}

	// One character more is refused by the API, not by the column.
	body["clientRef"] = uuid("addr02")
	body["customer"].(map[string]any)["address2"] = strings.Repeat("b", 126)
	status, refused := call(t, http.MethodPost, "/api/orders", token, body)
	if status != http.StatusBadRequest || errorCode(refused) != "INVALID_CUSTOMER" {
		t.Fatalf("a line of 126 characters: %d %v", status, refused)
	}
	failure, _ := refused["error"].(map[string]any)
	if message, _ := failure["message"].(string); !strings.Contains(message, "address line 2") {
		t.Fatalf("the refusal does not say which line is too long: %v", refused)
	}
}
