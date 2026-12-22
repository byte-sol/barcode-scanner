package api

import (
	"context"
	"net/http"
	"testing"
)

// Company A can do nothing with company B's order. The answer is 404, the same
// answer a missing order gets, so the API never confirms that the order exists.
func TestAnotherCompanysOrderIsNotFound(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000002", "neha", "password123", "admin")
	tokenA := login(t, "ravi", "password123")
	tokenB := login(t, "neha", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", tokenA, orderBody(uuid("ten01"), "890"))
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, created)
	}
	id := created["id"].(string)

	checks := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/orders/" + id, nil},
		{http.MethodPut, "/api/orders/" + id, map[string]any{
			"customer": map[string]any{"name": "X", "phone": "1", "address1": "y"},
			"items":    []map[string]any{{"barcode": "1", "quantity": 1, "rate": 1}},
		}},
		{http.MethodDelete, "/api/orders/" + id, nil},
		{http.MethodPut, "/api/orders/" + id + "/bill", map[string]any{"billNumber": "1", "billAmount": 10}},
	}
	for _, check := range checks {
		status, body := call(t, check.method, check.path, tokenB, check.body)
		if status != http.StatusNotFound || errorCode(body) != "NOT_FOUND" {
			t.Fatalf("company B %s %s: got %d %s, wanted 404 NOT_FOUND (%v)",
				check.method, check.path, status, errorCode(body), body)
		}
	}

	// And company B's admin list never mentions it.
	status, listing := call(t, http.MethodGet, "/api/admin/orders", tokenB, nil)
	if status != http.StatusOK {
		t.Fatalf("admin list: %d %v", status, listing)
	}
	if orders, _ := listing["orders"].([]any); len(orders) != 0 {
		t.Fatalf("company B's admin list showed %d orders from company A", len(orders))
	}
}

// Inside one company an admin may edit and delete any order, while a plain user
// is limited to the orders they created.
func TestAdminsManageTheWholeCompanyUsersManageTheirOwn(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000001", "neha", "password123", "user")
	createUser(t, "SHOP000001", "boss", "password123", "admin")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")
	boss := login(t, "boss", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", ravi, orderBody(uuid("admin01"), "890"))
	if status != http.StatusCreated {
		t.Fatalf("ravi create: %d %v", status, created)
	}
	id := created["id"].(string)

	// Another user of the same company cannot touch it.
	if status, body := call(t, http.MethodGet, "/api/orders/"+id, neha, nil); status != http.StatusNotFound {
		t.Fatalf("a colleague read ravi's order: %d %v", status, body)
	}
	if status, body := call(t, http.MethodDelete, "/api/orders/"+id, neha, nil); status != http.StatusNotFound {
		t.Fatalf("a colleague deleted ravi's order: %d %v", status, body)
	}

	// The admin can read and edit it.
	if status, body := call(t, http.MethodGet, "/api/orders/"+id, boss, nil); status != http.StatusOK {
		t.Fatalf("admin read: %d %v", status, body)
	}
	status, updated := call(t, http.MethodPut, "/api/orders/"+id, boss, map[string]any{
		"customer": map[string]any{"name": "Ravi Kumar", "phone": "98765", "address1": "Edited by admin"},
		"items":    []map[string]any{{"barcode": "890", "quantity": 4, "rate": 25}},
	})
	if status != http.StatusOK {
		t.Fatalf("admin edit: %d %v", status, updated)
	}

	// The admin list carries who created each order.
	status, listing := call(t, http.MethodGet, "/api/admin/orders", boss, nil)
	if status != http.StatusOK {
		t.Fatalf("admin list: %d %v", status, listing)
	}
	orders, _ := listing["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("admin list: %v", listing)
	}
	row, _ := orders[0].(map[string]any)
	creator, _ := row["createdBy"].(map[string]any)
	if creator == nil || creator["fullName"] == nil {
		t.Fatalf("the admin row has no creator: %v", row)
	}

	// The admin can delete it too.
	if status, body := call(t, http.MethodDelete, "/api/orders/"+id, boss, nil); status != http.StatusNoContent {
		t.Fatalf("admin delete: %d %v", status, body)
	}
}

func TestAdminOrdersTotalsCoverAllPages(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "boss", "password123", "admin")
	admin := login(t, "boss", "password123")

	ctx := context.Background()
	if _, err := testDatabase.Pool.Exec(ctx, `
		INSERT INTO orders (company_key, order_number, client_ref, customer_name,
		                    customer_phone, customer_address1, created_at, updated_at)
		SELECT 'SHOP000001', n, gen_random_uuid(), 'Customer ' || n,
		       '9876543210', 'Address', '2026-12-22 12:00:00+05:30', '2026-12-22 12:00:00+05:30'
		  FROM generate_series(1, 51) AS n`); err != nil {
		t.Fatalf("seed orders: %v", err)
	}
	if _, err := testDatabase.Pool.Exec(ctx, `
		INSERT INTO order_users (order_id, user_id, company_key, created_date, created_time)
		SELECT id, (SELECT id FROM users WHERE username = 'boss'), company_key,
		       DATE '2026-12-22', TIME '12:00'
		  FROM orders WHERE company_key = 'SHOP000001'`); err != nil {
		t.Fatalf("seed order creators: %v", err)
	}
	if _, err := testDatabase.Pool.Exec(ctx, `
		INSERT INTO order_items (order_id, company_key, barcode, quantity, rate)
		SELECT id, company_key, 'barcode-' || order_number, 1, order_number::numeric
		  FROM orders WHERE company_key = 'SHOP000001'`); err != nil {
		t.Fatalf("seed order items: %v", err)
	}

	status, listing := call(t, http.MethodGet, "/api/admin/orders?date=2026-12-22", admin, nil)
	if status != http.StatusOK {
		t.Fatalf("admin list: %d %v", status, listing)
	}
	orders, _ := listing["orders"].([]any)
	if listing["page"] != float64(1) || listing["pageSize"] != float64(50) ||
		listing["total"] != float64(51) || len(orders) != 50 {
		t.Fatalf("admin page fields: %v, returned %d orders", listing, len(orders))
	}
	totals, _ := listing["totals"].(map[string]any)
	if totals == nil || totals["orders"] != float64(51) || totals["totalValue"] != "1326.00" {
		t.Fatalf("admin day totals: %v, wanted {orders: 51, totalValue: 1326.00}", totals)
	}
}

// A user cannot reach the admin endpoints, and a superadmin cannot use the shop
// endpoints.
func TestRoleGuards(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createSuperadmin(t, "owner", "password123")
	ravi := login(t, "ravi", "password123")
	owner := login(t, "owner", "password123")

	if status, body := call(t, http.MethodGet, "/api/admin/users", ravi, nil); status != http.StatusForbidden {
		t.Fatalf("a user reached the admin list: %d %v", status, body)
	}
	if status, body := call(t, http.MethodGet, "/api/orders", owner, nil); status != http.StatusForbidden {
		t.Fatalf("a superadmin used the shop list: %d %v", status, body)
	}
	if status, body := call(t, http.MethodGet, "/api/superadmin/tables", ravi, nil); status != http.StatusForbidden {
		t.Fatalf("a user reached the table browser: %d %v", status, body)
	}
}
