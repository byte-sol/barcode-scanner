package api

import (
	"context"
	"fmt"
	"net/http"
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
