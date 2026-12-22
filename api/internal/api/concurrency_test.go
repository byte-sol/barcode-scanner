package api

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

// Two cashiers submitting at the same instant get consecutive numbers, with no
// gap and no duplicate. Both requests run over real connections from the pool.
func TestConcurrentCreatesGetConsecutiveNumbers(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	createUser(t, "SHOP000001", "neha", "password123", "user")
	ravi := login(t, "ravi", "password123")
	neha := login(t, "neha", "password123")

	type result struct {
		number float64
		status int
	}
	results := make([]result, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, token := range []string{ravi, neha} {
		wg.Add(1)
		go func(i int, token string) {
			defer wg.Done()
			<-start // both leave the gate together
			status, body := call(t, http.MethodPost, "/api/orders", token,
				orderBody(uuid("conc0"+string(rune('1'+i))), "890123456789"+string(rune('0'+i))))
			number, _ := body["orderNumber"].(float64)
			results[i] = result{number: number, status: status}
		}(i, token)
	}
	close(start)
	wg.Wait()

	for i, r := range results {
		if r.status != http.StatusCreated {
			t.Fatalf("request %d: status %d", i, r.status)
		}
	}
	first, second := results[0].number, results[1].number
	if first == second {
		t.Fatalf("both requests got number %v", first)
	}
	low, high := first, second
	if low > high {
		low, high = high, low
	}
	if low != 1 || high != 2 {
		t.Fatalf("numbers were %v and %v, wanted 1 and 2", first, second)
	}

	var stored int
	if err := testDatabase.Pool.QueryRow(context.Background(),
		`SELECT count(DISTINCT order_number) FROM orders WHERE company_key = 'SHOP000001'`).Scan(&stored); err != nil {
		t.Fatalf("count: %v", err)
	}
	if stored != 2 {
		t.Fatalf("%d distinct numbers were stored, wanted 2", stored)
	}
}

// The proof that the number comes from a row lock: while one connection holds
// the counter row, a create waits, and then takes the next number.
func TestCreateWaitsForTheCounterRow(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	ctx := context.Background()
	held, err := testDatabase.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	var heldNumber int64
	if err := held.QueryRow(ctx,
		`UPDATE counters SET last_value = last_value + 1
		  WHERE company_key = 'SHOP000001' AND kind = 'order'
		  RETURNING last_value`).Scan(&heldNumber); err != nil {
		t.Fatalf("hold the counter: %v", err)
	}
	if heldNumber != 1 {
		t.Fatalf("the held transaction took %d, wanted 1", heldNumber)
	}

	type answer struct {
		status int
		number float64
	}
	done := make(chan answer, 1)
	go func() {
		status, body := call(t, http.MethodPost, "/api/orders", token, orderBody(uuid("wait01"), "890"))
		number, _ := body["orderNumber"].(float64)
		done <- answer{status: status, number: number}
	}()

	// While the row is held the create cannot finish: it is waiting on the lock.
	select {
	case got := <-done:
		t.Fatalf("the create finished while the counter row was held: %+v", got)
	case <-time.After(400 * time.Millisecond):
	}

	if err := held.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	select {
	case got := <-done:
		if got.status != http.StatusCreated || got.number != 2 {
			t.Fatalf("after the lock was released: %+v, wanted 201 and number 2", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the create never finished after the lock was released")
	}
}
