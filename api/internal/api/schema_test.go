package api

import (
	"context"
	"strings"
	"testing"
)

// The company key is the tenancy root. It is one to ten characters of A to Z, a
// to z and 0 to 9, stored exactly as typed, and the database refuses anything
// else.
func TestCompanyKeyIsOneToTenLettersAndDigits(t *testing.T) {
	reset(t)
	ctx := context.Background()

	bad := map[string]string{
		"":           "empty",
		"   ":        "only spaces",
		"SHOP 00001": "a space",
		"SHOP00000!": "a symbol",
	}
	for key, why := range bad {
		_, err := testDatabase.Pool.Exec(ctx,
			`INSERT INTO companies (company_key, name) VALUES ($1, 'x')`, key)
		if err == nil {
			t.Fatalf("the database accepted %q (%s)", key, why)
		}
		if !strings.Contains(err.Error(), "companies_key_format") {
			t.Fatalf("%q was refused by the wrong rule: %v", key, err)
		}
	}

	// Eleven characters never even reach the CHECK: the column is VARCHAR(10).
	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO companies (company_key, name) VALUES ('SHOP0000001', 'x')`); err == nil {
		t.Fatal("an eleven-character key was accepted")
	}

	// One character and ten characters both fit the rule, and so does lower case.
	for _, key := range []string{"S", "SHOP000001", "sharma"} {
		if _, err := testDatabase.Pool.Exec(ctx,
			`INSERT INTO companies (company_key, name) VALUES ($1, 'Sharma Kirana')`, key); err != nil {
			t.Fatalf("the key %q was refused: %v", key, err)
		}
	}

	// Case is part of the key: "SHARMA" is a second shop, not the same one.
	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO companies (company_key, name) VALUES ('SHARMA', 'Sharma Kirana')`); err != nil {
		t.Fatalf("an upper case key beside its lower case twin: %v", err)
	}
	var count int
	if err := testDatabase.Pool.QueryRow(ctx,
		`SELECT count(*) FROM companies WHERE company_key IN ('sharma', 'SHARMA')`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 2 {
		t.Fatalf("the two spellings share one row: %d", count)
	}
}

// The trigger is the guarantee that a tenant never changes its key, not only the
// API's refusal to accept one.
func TestCompanyKeyCannotBeUpdated(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")

	_, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE companies SET company_key = 'SHOP000009' WHERE company_key = 'SHOP000001'`)
	if err == nil {
		t.Fatal("the trigger let the company key change")
	}
	if !strings.Contains(err.Error(), "immutable") {
		t.Fatalf("refused by something else: %v", err)
	}

	// The name still updates normally.
	if _, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE companies SET name = 'Sharma Kirana and Sons' WHERE company_key = 'SHOP000001'`); err != nil {
		t.Fatalf("renaming the company failed: %v", err)
	}
}

// One login page means one namespace: the same username cannot exist in two
// companies, or in users and superadmins at once.
func TestUsernameIsUniqueAcrossTheApplication(t *testing.T) {
	reset(t)
	ctx := context.Background()
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")

	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO users (company_key, username, full_name, password_hash, role)
		 VALUES ('SHOP000002', 'ravi', 'Other Ravi', 'x', 'user')`); err == nil {
		t.Fatal("a second company reused the username ravi")
	}
	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO superadmins (username, password_hash) VALUES ('ravi', 'x')`); err == nil {
		t.Fatal("a superadmin reused a company user's username")
	}
}

// The composite foreign key is what stops an item being attached to another
// company's order, even with a bug in a handler.
func TestItemCannotJoinAnotherCompanysOrder(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createCompany(t, "SHOP000002", "Verma Traders")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	status, body := call(t, "POST", "/api/orders", token, orderBody(uuid("order1"), "8901234567890"))
	if status != 201 {
		t.Fatalf("create order: %d %v", status, body)
	}
	orderID, _ := body["id"].(string)

	_, err := testDatabase.Pool.Exec(context.Background(),
		`INSERT INTO order_items (order_id, company_key, barcode, quantity)
		 VALUES ($1, 'SHOP000002', '111', 1)`, orderID)
	if err == nil {
		t.Fatal("an item from company B was attached to company A's order")
	}
	if !strings.Contains(err.Error(), "order_items_order_fk") {
		t.Fatalf("refused by something else: %v", err)
	}
}

// Each address column is VARCHAR(125), so the database refuses a longer line
// even if a handler ever lets one through. An empty address is allowed: only
// the name and the phone are required on an order.
func TestAddressColumnsAreLimitedToOneHundredTwentyFiveCharacters(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	ctx := context.Background()

	// Each attempt takes its own order number, so a stored row does not collide
	// with the next attempt.
	insert := func(number int, address1, address2 string) error {
		_, err := testDatabase.Pool.Exec(ctx,
			`INSERT INTO orders (company_key, order_number, client_ref, customer_name, customer_phone,
			                     customer_address1, customer_address2)
			 VALUES ('SHOP000001', $3, gen_random_uuid(), 'Ravi', '1', $1, $2)`, address1, address2, number)
		return err
	}

	err := insert(1, strings.Repeat("a", 126), "")
	if err == nil {
		t.Fatal("a 126-character first address line was stored")
	}
	if !strings.Contains(err.Error(), "varying(125)") {
		t.Fatalf("refused by something else: %v", err)
	}

	if err := insert(2, "12, Model Town", strings.Repeat("b", 126)); err == nil {
		t.Fatal("a 126-character second address line was stored")
	}

	// An order with no address at all is fine now: the blank first line is stored.
	if err := insert(3, "   ", ""); err != nil {
		t.Fatalf("a blank first address line was refused: %v", err)
	}

	// A full line and an empty optional line are both fine.
	if err := insert(4, strings.Repeat("a", 125), ""); err != nil {
		t.Fatalf("a valid order was refused: %v", err)
	}
}
