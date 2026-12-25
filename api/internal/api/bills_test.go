package api

import (
	"fmt"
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

// A bill freezes the order, customer details included: the shop's software has
// been given the bill, so changing who it was for would leave two records that
// disagree. The same details stay editable while the order is pending.
func TestTheBillFreezesTheCustomer(t *testing.T) {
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
	if status != http.StatusConflict || errorCode(body) != "ORDER_LOCKED" {
		t.Fatalf("customer after the bill: %d %v", status, body)
	}

	// The order is exactly as it was: same customer, same bill, same items.
	status, body = call(t, http.MethodGet, "/api/orders/"+id, token, nil)
	if status != http.StatusOK {
		t.Fatalf("read the order: %d %v", status, body)
	}
	customer, _ := body["customer"].(map[string]any)
	if customer["name"] != "Ravi Kumar" {
		t.Fatalf("the customer changed anyway: %v", customer)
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

	// While the order is pending the customer is editable, and a name is still
	// required, so an empty one is refused.
	_, pending := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("bill06"), "891"))
	pendingID := pending["id"].(string)
	status, body = call(t, http.MethodPatch, "/api/orders/"+pendingID+"/customer", token, map[string]any{
		"customer": map[string]any{"name": "  ", "phone": "98765 43210"},
	})
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_CUSTOMER" {
		t.Fatalf("a blank name on a pending order: %d %v", status, body)
	}
	status, body = call(t, http.MethodPatch, "/api/orders/"+pendingID+"/customer", token, map[string]any{
		"customer": map[string]any{
			"name": "Sunita Devi", "phone": "98765 43210",
			"address1": "12, Model Town", "state": "Delhi", "pincode": "110009",
		},
	})
	if status != http.StatusOK {
		t.Fatalf("customer while pending: %d %v", status, body)
	}
	if saved, _ := body["customer"].(map[string]any); saved["name"] != "Sunita Devi" || saved["pincode"] != "110009" {
		t.Fatalf("the pending customer was not saved: %v", saved)
	}
}

// The call the shop's billing software makes: the company and the order number
// in the body, no id, and the shared secret as a bearer token instead of a login.
// The number is unique within the company for good, so it names one order
// without a date.
func TestSetBillByShopNumber(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("shop01"), "890"))
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}
	number := created["orderNumber"].(float64)

	status, body := callWith(t, http.MethodPut, "/api/orders/bill",
		map[string]string{"Authorization": "Bearer test-bill-token"},
		map[string]any{
			"companyKey":  "SHOP000001",
			"orderNumber": number,
			"billNumber":  "BL/2026/00021",
			"billAmount":  286.5,
		})
	if status != http.StatusOK {
		t.Fatalf("set bill by number: %d %v", status, body)
	}
	if body["billStatus"] != "generated" || body["billNumber"] != "BL/2026/00021" || body["billAmount"] != "286.50" {
		t.Fatalf("bill answer: %v", body)
	}

	// The same order, read by its id, carries the bill.
	_, detail := call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	bill, _ := detail["bill"].(map[string]any)
	if bill["status"] != "generated" || bill["number"] != "BL/2026/00021" || bill["amount"] != "286.50" {
		t.Fatalf("stored bill: %v", bill)
	}

	// The id route still works on the same order, with its bearer token.
	status, body = call(t, http.MethodPut, "/api/orders/"+created["id"].(string)+"/bill", token,
		map[string]any{"billNumber": "BL/2026/00021-A", "billAmount": 280})
	if status != http.StatusOK || body["billNumber"] != "BL/2026/00021-A" {
		t.Fatalf("the id route: %d %v", status, body)
	}
}

// Without the shared secret the call is refused before anything else happens,
// and a wrong secret is refused exactly like a missing one, so neither says
// whether the company or the order is real.
func TestSetBillByShopNumberNeedsTheToken(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	_, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("shop02"), "890"))
	number := created["orderNumber"].(float64)

	body := map[string]any{"companyKey": "SHOP000001", "orderNumber": number, "billNumber": "17", "billAmount": 10}

	missing, missingBody := callWith(t, http.MethodPut, "/api/orders/bill", nil, body)
	wrong, wrongBody := callWith(t, http.MethodPut, "/api/orders/bill",
		map[string]string{"Authorization": "Bearer not-the-token"}, body)
	if missing != http.StatusUnauthorized || wrong != http.StatusUnauthorized {
		t.Fatalf("missing %d %v, wrong %d %v", missing, missingBody, wrong, wrongBody)
	}
	if fmt.Sprint(missingBody) != fmt.Sprint(wrongBody) {
		t.Fatalf("a missing token and a wrong one answered differently: %v vs %v", missingBody, wrongBody)
	}

	// A login token is not the shared secret, so it is refused here.
	status, answer := call(t, http.MethodPut, "/api/orders/bill", token, body)
	if status != http.StatusUnauthorized {
		t.Fatalf("a login token was accepted: %d %v", status, answer)
	}

	// And nothing was written.
	_, detail := call(t, http.MethodGet, "/api/orders/"+created["id"].(string), token, nil)
	if bill, _ := detail["bill"].(map[string]any); bill["status"] != "pending" {
		t.Fatalf("a refused call wrote a bill: %v", bill)
	}
}

// A company key that is not the order's company finds nothing, and the same
// answer covers an unknown number, so the endpoint never confirms that another
// shop's order exists.
func TestSetBillByShopNumberRefusesAnotherCompanysKey(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")

	_, mine := call(t, http.MethodPost, "/api/orders", ravi, orderBody(uuid("shop03"), "890"))
	_, theirs := call(t, http.MethodPost, "/api/orders", neha, orderBody(uuid("shop04"), "891"))
	if mine["orderNumber"] != theirs["orderNumber"] {
		t.Fatalf("the two shops do not both have order 1: %v %v", mine["orderNumber"], theirs["orderNumber"])
	}

	// Shop one's key with shop two's order number: shop one has no order 2, so
	// this is a miss, not a write on shop two's order.
	status, body := callWith(t, http.MethodPut, "/api/orders/bill",
		map[string]string{"Authorization": "Bearer test-bill-token"},
		map[string]any{"companyKey": "SHOP000001", "orderNumber": 2, "billNumber": "17", "billAmount": 10})
	if status != http.StatusNotFound || errorCode(body) != "NOT_FOUND" {
		t.Fatalf("a key with no such order: %d %v", status, body)
	}

	// Neither order was touched.
	for _, pair := range []struct {
		token string
		id    string
	}{{ravi, mine["id"].(string)}, {neha, theirs["id"].(string)}} {
		_, detail := call(t, http.MethodGet, "/api/orders/"+pair.id, pair.token, nil)
		bill, _ := detail["bill"].(map[string]any)
		if bill["status"] != "pending" {
			t.Fatalf("order %s was billed by the refused call: %v", pair.id, bill)
		}
	}

	// Each shop writes its own order 1 with its own key.
	for _, key := range []string{"SHOP000001", "SHOP000002"} {
		status, body := callWith(t, http.MethodPut, "/api/orders/bill",
			map[string]string{"Authorization": "Bearer test-bill-token"},
			map[string]any{"companyKey": key, "orderNumber": 1, "billNumber": "1", "billAmount": 5})
		if status != http.StatusOK || body["billNumber"] != "1" {
			t.Fatalf("%s could not bill its own order 1: %d %v", key, status, body)
		}
	}
}

// The body is checked before anything is written.
func TestSetBillByShopNumberValidatesTheBody(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")
	_, created := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("shop05"), "890"))
	number := created["orderNumber"].(float64)

	headers := map[string]string{"Authorization": "Bearer test-bill-token"}
	cases := []struct {
		body   map[string]any
		status int
		code   string
	}{
		{map[string]any{"orderNumber": number, "billNumber": "17"}, http.StatusBadRequest, "INVALID_COMPANY_KEY"},
		{map[string]any{"companyKey": "SHOP000001", "billNumber": "17"}, http.StatusBadRequest, "INVALID_ORDER_NUMBER"},
		{map[string]any{"companyKey": "SHOP000001", "orderNumber": 0, "billNumber": "17"}, http.StatusBadRequest, "INVALID_ORDER_NUMBER"},
		{map[string]any{"companyKey": "SHOP000001", "orderNumber": 1.5, "billNumber": "17"}, http.StatusBadRequest, "INVALID_ORDER_NUMBER"},
		{map[string]any{"companyKey": "SHOP000001", "orderNumber": 99, "billNumber": "17"}, http.StatusNotFound, "NOT_FOUND"},
		{map[string]any{"companyKey": "SHOP000001", "orderNumber": number, "billNumber": "  "}, http.StatusBadRequest, "INVALID_BILL"},
		{map[string]any{"companyKey": "SHOP000001", "orderNumber": number, "billNumber": "17", "billAmount": -1}, http.StatusBadRequest, "INVALID_BILL"},
	}
	for _, c := range cases {
		status, body := callWith(t, http.MethodPut, "/api/orders/bill", headers, c.body)
		if status != c.status || errorCode(body) != c.code {
			t.Fatalf("%v: got %d %v, wanted %d %s", c.body, status, body, c.status, c.code)
		}
	}

	// The id route keeps its login token: the shared bill secret does not open
	// it.
	status, answer := callWith(t, http.MethodPut, "/api/orders/"+created["id"].(string)+"/bill",
		headers, map[string]any{"billNumber": "17", "billAmount": 1})
	if status != http.StatusUnauthorized {
		t.Fatalf("the id route accepted the bill token: %d %v", status, answer)
	}
}
