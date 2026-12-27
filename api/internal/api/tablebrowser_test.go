package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// The console shows a timestamp with time zone as the shop's wall clock with
// the zone beside it, and a day picked in its filter is the shop's day. Both
// cut at Asia/Kolkata midnight, so the cell and the filter never disagree.
func TestTableBrowserShowsTimestampsInShopTime(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")

	// 19:19:42 UTC on the 25th is 00:49:42 on the 26th in the shop.
	if _, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE companies SET created_at = '2026-12-25T19:19:42Z', updated_at = '2026-12-25T19:19:42Z'
		  WHERE company_key = 'SHOP000001'`); err != nil {
		t.Fatalf("set created_at: %v", err)
	}

	status, body := call(t, http.MethodGet, "/api/superadmin/tables/companies", owner, nil)
	if status != http.StatusOK {
		t.Fatalf("browse companies: %d %v", status, body)
	}
	rows, _ := body["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("wanted one company, got %d: %v", len(rows), body)
	}
	row, _ := rows[0].(map[string]any)
	if got := fmt.Sprint(row["created_at"]); got != "2026-12-26 00:49:42 IST" {
		t.Fatalf("created_at on screen is %q, wanted the shop's clock", got)
	}
	if got := fmt.Sprint(row["updated_at"]); got != "2026-12-26 00:49:42 IST" {
		t.Fatalf("updated_at on screen is %q, wanted the shop's clock", got)
	}

	// The same instant, filtered by the shop's day: the 26th keeps it and the
	// 25th does not, even though the stored instant is on the 25th in UTC.
	kept := func(date string) int {
		status, body := call(t, http.MethodGet,
			"/api/superadmin/tables/companies?f.created_at.from="+date+"&f.created_at.to="+date, owner, nil)
		if status != http.StatusOK {
			t.Fatalf("browse companies on %s: %d %v", date, status, body)
		}
		rows, _ := body["rows"].([]any)
		return len(rows)
	}
	if got := kept("2026-12-26"); got != 1 {
		t.Fatalf("the shop's 26th kept %d rows, wanted 1", got)
	}
	if got := kept("2026-12-25"); got != 0 {
		t.Fatalf("the shop's 25th kept %d rows, wanted 0", got)
	}
}

// The search box matches every column, not only the text ones. An id, an order
// number, a company key and a timestamp are all things a superadmin pastes in,
// and a timestamp is matched the way the grid shows it, in the shop's time.
func TestTableBrowserSearchMatchesEveryColumn(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	userToken := login(t, "ravi", "password123")

	status, created := call(t, http.MethodPost, "/api/orders", userToken,
		orderBody(uuid("search01"), "8901234567890"))
	if status != http.StatusCreated {
		t.Fatalf("create the order to search for: %d %v", status, created)
	}
	orderID, _ := created["id"].(string)
	// A known instant, and an order number that stands out from the barcodes.
	if _, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE orders SET created_at = '2026-12-25T19:19:42Z', order_number = 777 WHERE id = $1`,
		orderID); err != nil {
		t.Fatalf("set the order's instant: %v", err)
	}

	// A second order, so a hit has to be the right row and not just any row.
	status, second := call(t, http.MethodPost, "/api/orders", userToken,
		orderBody(uuid("search02"), "8901234567891"))
	if status != http.StatusCreated {
		t.Fatalf("create the second order: %d %v", status, second)
	}
	secondID, _ := second["id"].(string)

	search := func(table, q string) []any {
		t.Helper()
		status, body := call(t, http.MethodGet,
			"/api/superadmin/tables/"+table+"?q="+url.QueryEscape(q), owner, nil)
		if status != http.StatusOK {
			t.Fatalf("search %s for %q: %d %v", table, q, status, body)
		}
		rows, _ := body["rows"].([]any)
		return rows
	}
	ids := func(rows []any) []string {
		found := make([]string, 0, len(rows))
		for _, row := range rows {
			record, _ := row.(map[string]any)
			id, _ := record["id"].(string)
			found = append(found, id)
		}
		return found
	}

	// By the order's uuid: the case that started this.
	if got := ids(search("orders", orderID)); len(got) != 1 || got[0] != orderID {
		t.Fatalf("searching the order's uuid found %v, wanted just %s", got, orderID)
	}
	// And it is that row, not the other one.
	if got := ids(search("orders", secondID)); len(got) != 1 || got[0] != secondID {
		t.Fatalf("searching the second order's uuid found %v, wanted just %s", got, secondID)
	}
	// By a company's key, which is a varchar column.
	if rows := search("companies", "SHOP000001"); len(rows) != 1 {
		t.Fatalf("searching the company key found %d rows, wanted 1", len(rows))
	}
	// By the order number, which is a number column.
	if got := ids(search("orders", "777")); len(got) != 1 || got[0] != orderID {
		t.Fatalf("searching the order number found %v, wanted just %s", got, orderID)
	}
	// By the day the grid shows, which is the shop's day and not the UTC one.
	if got := ids(search("orders", "2026-12-26")); len(got) != 1 || got[0] != orderID {
		t.Fatalf("searching the shop's day found %v, wanted just %s", got, orderID)
	}
	if got := search("orders", "2026-12-25"); len(got) != 0 {
		t.Fatalf("the UTC date found %d rows, wanted none: %v", len(got), ids(got))
	}
	// A typed wildcard is a character, not a pattern.
	if got := search("orders", "%"); len(got) != 0 {
		t.Fatalf("a %% matched %d rows, wanted none", len(got))
	}
	// And nothing matches nothing.
	if got := search("orders", "nothing-is-this"); len(got) != 0 {
		t.Fatalf("a word that is nowhere matched %d rows", len(got))
	}
}
