package api

import (
	"net/http"
	"testing"
)

// The bill endpoint takes the number another piece of software worked out, sets
// the amount, and flips the order from pending to generated. The service never
// invents a number and never checks its shape.
func TestSetBillFlipsTheOrderToGenerated(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("bill01"), "890"))
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}
	id := created["id"].(string)

	// The number is whatever the other software sends: here, an unusual shape.
	status, body := call(t, http.MethodPut, "/api/orders/"+id+"/bill", token,
		map[string]any{"billNumber": "BL/2026/00017", "billAmount": 95.5})
	if status != http.StatusOK {
		t.Fatalf("set bill: %d %v", status, body)
	}
	if body["billStatus"] != "generated" || body["billNumber"] != "BL/2026/00017" || body["billAmount"] != "95.50" {
		t.Fatalf("bill answer: %v", body)
	}

	status, detail := call(t, http.MethodGet, "/api/orders/"+id, token, nil)
	if status != http.StatusOK {
		t.Fatalf("get: %d %v", status, detail)
	}
	bill, _ := detail["bill"].(map[string]any)
	if bill["status"] != "generated" || bill["number"] != "BL/2026/00017" || bill["amount"] != "95.50" {
		t.Fatalf("stored bill: %v", bill)
	}
}

// A blank bill number is refused, and a negative amount is refused.
func TestSetBillValidatesTheNumberAndTheAmount(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	_, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("bill02"), "890"))
	id := created["id"].(string)

	for _, body := range []map[string]any{
		{"billNumber": "   ", "billAmount": 10},
		{"billAmount": 10},
		{"billNumber": "17", "billAmount": -1},
	} {
		if status, answer := call(t, http.MethodPut, "/api/orders/"+id+"/bill", token, body); status != http.StatusBadRequest {
			t.Fatalf("%v: got %d %v, wanted 400", body, status, answer)
		}
	}
}

// Once a bill exists the items are frozen. Only the bill number and amount may
// change, and the same endpoint is how they change.
func TestGeneratedBillLocksTheOrder(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000001", "boss", "password123", "admin")
	token := login(t, "ravi", "password123")
	admin := login(t, "boss", "password123")

	_, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("bill03"), "890"))
	id := created["id"].(string)
	if status, body := call(t, http.MethodPut, "/api/orders/"+id+"/bill", token,
		map[string]any{"billNumber": "17", "billAmount": 101}); status != http.StatusOK {
		t.Fatalf("set bill: %d %v", status, body)
	}

	status, body := call(t, http.MethodPut, "/api/orders/"+id, token, map[string]any{
		"customer": map[string]any{"name": "A", "phone": "1", "address1": "x"},
		"items":    []map[string]any{{"barcode": "890", "quantity": 9, "rate": 9}},
	})
	if status != http.StatusConflict || errorCode(body) != "ORDER_LOCKED" {
		t.Fatalf("items changed after the bill: %d %v", status, body)
	}

	// An admin is bound by the same rule.
	status, body = call(t, http.MethodPut, "/api/orders/"+id, admin, map[string]any{
		"customer": map[string]any{"name": "A", "phone": "1", "address1": "x"},
		"items":    []map[string]any{{"barcode": "890", "quantity": 9, "rate": 9}},
	})
	if status != http.StatusConflict || errorCode(body) != "ORDER_LOCKED" {
		t.Fatalf("an admin changed the items after the bill: %d %v", status, body)
	}

	// Neither can delete it.
	if status, body := call(t, http.MethodDelete, "/api/orders/"+id, admin, nil); status != http.StatusConflict {
		t.Fatalf("a billed order was deleted: %d %v", status, body)
	}

	// The bill number and amount still change, for a discount written by hand.
	status, body = call(t, http.MethodPut, "/api/orders/"+id+"/bill", token,
		map[string]any{"billNumber": "17-A", "billAmount": 90})
	if status != http.StatusOK || body["billNumber"] != "17-A" || body["billAmount"] != "90.00" {
		t.Fatalf("correcting the bill: %d %v", status, body)
	}

	// And the items are untouched.
	_, detail := call(t, http.MethodGet, "/api/orders/"+id, token, nil)
	items, _ := detail["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items after the bill edits: %v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["quantity"] != float64(2) || item["rate"] != "50.50" {
		t.Fatalf("the item changed: %v", item)
	}
}

// A user cannot set a bill on another company's order.
func TestBillOnAnotherCompanysOrderIsNotFound(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")

	_, created := call(t, http.MethodPost, "/api/orders", ravi, orderBody(uuid("bill04"), "890"))
	status, body := call(t, http.MethodPut, "/api/orders/"+created["id"].(string)+"/bill", neha,
		map[string]any{"billNumber": "1", "billAmount": 1})
	if status != http.StatusNotFound {
		t.Fatalf("company B set a bill on company A's order: %d %v", status, body)
	}
}

// A bill freezes the items, but who the order is for is not part of the bill, so
// the customer details can still be corrected once it has been written.
func TestCustomerDetailsStayEditableAfterTheBill(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	_, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("bill05"), "890"))
	id := created["id"].(string)
	if status, body := call(t, http.MethodPut, "/api/orders/"+id+"/bill", token,
		map[string]any{"billNumber": "18", "billAmount": 101}); status != http.StatusOK {
		t.Fatalf("set bill: %d %v", status, body)
	}

	status, body := call(t, http.MethodPatch, "/api/orders/"+id+"/customer", token, map[string]any{
		"customer": map[string]any{
			"name": "Sunita Devi", "phone": "98765 43210",
			"address1": "12, Model Town", "state": "Delhi", "pincode": "110009",
		},
	})
	if status != http.StatusOK {
		t.Fatalf("customer after the bill: %d %v", status, body)
	}
	customer, _ := body["customer"].(map[string]any)
	if customer["name"] != "Sunita Devi" || customer["state"] != "Delhi" || customer["pincode"] != "110009" {
		t.Fatalf("the customer was not saved: %v", customer)
	}

	// The bill and the items are exactly as they were.
	bill, _ := body["bill"].(map[string]any)
	if bill["status"] != "generated" || bill["number"] != "18" {
		t.Fatalf("the bill changed: %v", bill)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("the items changed: %v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["barcode"] != "890" || item["quantity"] != float64(2) {
		t.Fatalf("the item changed: %v", item)
	}

	// A name is still required, so an empty one is refused.
	status, body = call(t, http.MethodPatch, "/api/orders/"+id+"/customer", token, map[string]any{
		"customer": map[string]any{"name": "  ", "phone": "1"},
	})
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_CUSTOMER" {
		t.Fatalf("a blank name: %d %v", status, body)
	}
}
