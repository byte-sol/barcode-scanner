package api

import (
	"net/http"
	"testing"
)

// A GST number is optional, and when one is typed it has to look like a GSTIN.
// The shape is checked on the way in, and the value is stored in capitals.
func TestGSTNumberIsOptionalAndChecked(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	withGST := func(seed, gstin string) map[string]any {
		body := orderBody(uuid(seed), "8901234567890")
		body["customer"] = map[string]any{
			"name": "Ravi Kumar", "phone": "98765 43210", "address1": "12, Model Town",
			"state": "Punjab", "pincode": "147001", "gstin": gstin,
		}
		return body
	}

	// Blank is always fine, and comes back blank.
	status, body := call(t, http.MethodPost, "/api/orders", token, withGST("gstblank", ""))
	if status != http.StatusCreated {
		t.Fatalf("an order without a GST number: %d %v", status, body)
	}
	id, _ := body["id"].(string)
	status, detail := call(t, http.MethodGet, "/api/orders/"+id, token, nil)
	if status != http.StatusOK {
		t.Fatalf("read the order: %d %v", status, detail)
	}
	if got := customerField(detail, "gstin"); got != "" {
		t.Fatalf("a blank GST number came back as %q", got)
	}

	// A real one is kept, in capitals even when it was typed in small letters.
	status, body = call(t, http.MethodPost, "/api/orders", token, withGST("gstgood", "22aaaaa0000a1z5"))
	if status != http.StatusCreated {
		t.Fatalf("an order with a GST number: %d %v", status, body)
	}
	id, _ = body["id"].(string)
	status, detail = call(t, http.MethodGet, "/api/orders/"+id, token, nil)
	if status != http.StatusOK {
		t.Fatalf("read the order: %d %v", status, detail)
	}
	if got := customerField(detail, "gstin"); got != "22AAAAA0000A1Z5" {
		t.Fatalf("the GST number came back as %q, wanted it in capitals", got)
	}

	// Everything that is not a GSTIN is refused, with the reason.
	for _, bad := range []string{
		"22AAAAA0000A1Z",    // fourteen characters
		"22AAAAA0000A1Z55",  // sixteen
		"AA5AAAA0000A1Z5",   // letters in the state code
		"22AAAA0000A1Z5",    // the PAN is one letter short
		"22AAAAA0000A1Y5",   // the Z position is not a Z
		"22AAAAA0000A1Z-",   // a character a GSTIN never has
		"27AAPFU0939F1ZV ",  // a valid one, but the trailing space is trimmed and it stands
	} {
		status, body := call(t, http.MethodPost, "/api/orders", token, withGST("bad"+bad, bad))
		want := http.StatusBadRequest
		if bad == "27AAPFU0939F1ZV " {
			want = http.StatusCreated
		}
		if status != want {
			t.Fatalf("GST number %q answered %d, wanted %d: %v", bad, status, want, body)
		}
		if want == http.StatusBadRequest && errorCode(body) != "INVALID_CUSTOMER" {
			t.Fatalf("GST number %q was refused as %s, wanted INVALID_CUSTOMER", bad, errorCode(body))
		}
	}
}

// The shop's own dashboard reads the day's quantity and value from the list, for
// a user and for an admin alike.
func TestDayTotalsCarryQuantityAndValue(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000001", "neha", "password123", "admin")
	userToken := login(t, "ravi", "password123")
	adminToken := login(t, "neha", "password123")

	// Two orders: 2 x 50.50 and 3 x 10, so eleven items worth 131.
	for _, order := range []struct {
		seed     string
		barcode  string
		quantity int
		rate     float64
	}{
		{"total1", "8900000000001", 2, 50.5},
		{"total2", "8900000000002", 3, 10},
	} {
		body := map[string]any{
			"clientRef": uuid(order.seed),
			"customer":  map[string]any{"name": "Ravi Kumar", "phone": "98765 43210"},
			"items": []map[string]any{
				{"barcode": order.barcode, "quantity": order.quantity, "rate": order.rate},
			},
		}
		if status, answer := call(t, http.MethodPost, "/api/orders", userToken, body); status != http.StatusCreated {
			t.Fatalf("create %s: %d %v", order.seed, status, answer)
		}
	}

	status, day := call(t, http.MethodGet, "/api/orders", userToken, nil)
	if status != http.StatusOK {
		t.Fatalf("the day list: %d %v", status, day)
	}
	totals, _ := day["totals"].(map[string]any)
	if got := totals["totalQuantity"]; got != float64(5) {
		t.Fatalf("the day's quantity is %v, wanted 5 (%v)", got, totals)
	}
	if got := totals["totalValue"]; got != "131.00" {
		t.Fatalf("the day's value is %v, wanted 131.00 (%v)", got, totals)
	}
	if got := totals["orders"]; got != float64(2) {
		t.Fatalf("the day's order count is %v, wanted 2", got)
	}

	status, page := call(t, http.MethodGet, "/api/admin/orders", adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("the admin list: %d %v", status, page)
	}
	adminTotals, _ := page["totals"].(map[string]any)
	if got := adminTotals["totalQuantity"]; got != float64(5) {
		t.Fatalf("the admin day's quantity is %v, wanted 5 (%v)", got, adminTotals)
	}
	if got := adminTotals["totalValue"]; got != "131.00" {
		t.Fatalf("the admin day's value is %v, wanted 131.00 (%v)", got, adminTotals)
	}
}

// customerField reads one field of an order detail's customer.
func customerField(detail map[string]any, name string) string {
	customer, _ := detail["customer"].(map[string]any)
	value, _ := customer[name].(string)
	return value
}
