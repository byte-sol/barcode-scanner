package api

// The open routes: the same two billing operations with no token at all. What
// these tests hold down is that they are the same operations - the same
// filters, the same answer, the same tenancy - and that leaving the header off
// changes nothing about the result, only who is allowed to ask.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// A read with no Authorization header at all gets exactly what the token route
// answers, order for order.
func TestThePublicReadNeedsNoToken(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	ravi := login(t, "ravi", "password123")
	newOrder(t, ravi, "pub01", "Anita", "98765 43210")

	status, open := callWith(t, http.MethodGet, "/api/public/orders?companyKey=SHOP000001", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("the open read: %d %v", status, open)
	}
	status, closed := callWith(t, http.MethodGet, "/api/orders?companyKey=SHOP000001", billingHeader(), nil)
	if status != http.StatusOK {
		t.Fatalf("the token read: %d %v", status, closed)
	}

	openJSON, _ := json.Marshal(open)
	closedJSON, _ := json.Marshal(closed)
	if string(openJSON) != string(closedJSON) {
		t.Fatalf("the open route answered differently:\nopen   %s\nclosed %s", openJSON, closedJSON)
	}

	// A header that is not a token is not an error here either: the route never
	// looks at it.
	status, stray := callWith(t, http.MethodGet, "/api/public/orders?companyKey=SHOP000001",
		map[string]string{"Authorization": "Bearer not-the-token"}, nil)
	if status != http.StatusOK {
		t.Fatalf("a stray header on the open read: %d %v", status, stray)
	}
}

// The open read keeps every filter, and the company key still decides whose
// orders come back.
func TestThePublicReadIsScopedToOneCompany(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")
	newOrder(t, ravi, "pub02", "Anita Sharma", "98765 43210")
	newOrder(t, neha, "pub03", "Kavita Rani", "99887 76655")

	for _, pair := range []struct{ key, name string }{
		{"SHOP000001", "Anita Sharma"},
		{"SHOP000002", "Kavita Rani"},
	} {
		status, body := callWith(t, http.MethodGet, "/api/public/orders?companyKey="+pair.key, nil, nil)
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

	// A filter still filters: the pending/billed word from the docs, and the
	// order number.
	status, body := callWith(t, http.MethodGet,
		"/api/public/orders?companyKey=SHOP000001&billStatus=billed", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("billed filter: %d %v", status, body)
	}
	if body["total"] != float64(0) {
		t.Fatalf("a filter was ignored on the open route: %v", body)
	}
}

// A bill written with no header lands on the order, and both routes read it
// back.
func TestThePublicBillWriteNeedsNoToken(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	ravi := login(t, "ravi", "password123")
	_, created := call(t, http.MethodPost, "/api/orders", ravi, orderBody(uuid("pub04"), "890"))
	id, _ := created["id"].(string)
	number, _ := created["orderNumber"].(float64)
	if id == "" || number == 0 {
		t.Fatalf("create: %v", created)
	}

	status, body := callWith(t, http.MethodPut, "/api/public/orders/bill", nil, map[string]any{
		"companyKey":  "SHOP000001",
		"orderNumber": number,
		"billNumber":  "BL/2026/00021",
		"billAmount":  298.50,
	})
	if status != http.StatusOK {
		t.Fatalf("the open bill write: %d %v", status, body)
	}
	if body["billStatus"] != "generated" || body["billNumber"] != "BL/2026/00021" || body["billAmount"] != "298.50" {
		t.Fatalf("the open bill write answered %v", body)
	}

	// Read it back with no token, and through the token route, and through the
	// shop's own app: one bill, seen three ways.
	for _, read := range []struct {
		name    string
		path    string
		headers map[string]string
	}{
		{"open", fmt.Sprintf("/api/public/orders?companyKey=SHOP000001&orderNumber=%d", int64(number)), nil},
		{"token", fmt.Sprintf("/api/orders?companyKey=SHOP000001&orderNumber=%d", int64(number)), billingHeader()},
	} {
		status, list := callWith(t, http.MethodGet, read.path, read.headers, nil)
		if status != http.StatusOK {
			t.Fatalf("%s read: %d %v", read.name, status, list)
		}
		orders, _ := list["orders"].([]any)
		if len(orders) != 1 {
			t.Fatalf("%s read saw %v", read.name, list)
		}
		order, _ := orders[0].(map[string]any)
		bill, _ := order["bill"].(map[string]any)
		if bill["status"] != "generated" || bill["number"] != "BL/2026/00021" {
			t.Fatalf("%s read saw the bill as %v", read.name, bill)
		}
	}

	// The shop's own user sees the order locked, which is what a generated bill
	// means in the app.
	status, locked := call(t, http.MethodPut, "/api/orders/"+id, ravi, map[string]any{
		"customer": map[string]any{"name": "A", "phone": "1", "address1": "x"},
		"items":    []map[string]any{{"barcode": "890", "quantity": 9, "rate": 9}},
	})
	if status != http.StatusConflict || errorCode(locked) != "ORDER_LOCKED" {
		t.Fatalf("a billed order was still editable: %d %v", status, locked)
	}
}

// The open write is scoped by the company key like the token write is: another
// shop's key on this shop's order number is the same 404 as an order that does
// not exist.
func TestThePublicBillWriteRefusesAnotherCompanysOrder(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	ravi := login(t, "ravi", "password123")
	number := newOrder(t, ravi, "pub05", "Anita", "98765 43210")

	for _, key := range []string{"SHOP000002", "SHOP000009"} {
		status, body := callWith(t, http.MethodPut, "/api/public/orders/bill", nil, map[string]any{
			"companyKey":  key,
			"orderNumber": number,
			"billNumber":  "BL/2026/00022",
			"billAmount":  100,
		})
		if status != http.StatusNotFound || body["error"] == nil {
			t.Fatalf("%s on SHOP000001's order %v: %d %v", key, number, status, body)
		}
	}
}
