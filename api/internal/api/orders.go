package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

// ist is the shop's timezone. Order dates on every screen are IST days. The
// tzdata import keeps the zone inside the binary, so a slim container image
// does not need the system timezone package.
var ist = mustLoadLocation("Asia/Kolkata")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// line is one validated order line, ready for the insert.
type line struct {
	barcode  string
	quantity int
	rate     string // decimal as text, never a float
}

// createOrderResponse is what POST /api/orders answers, on a fresh create and on
// a replay of the same clientRef alike.
type createOrderResponse struct {
	ID          string     `json:"id"`
	OrderNumber int64      `json:"orderNumber"`
	CreatedAt   string     `json:"createdAt"`
	Totals      totalsJSON `json:"totals"`
}

// handleCreateOrder creates one order: the number, the order, its items and the
// creator link, all in one transaction. The same clientRef twice returns the
// order that already exists instead of making a second one.
func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	var req createOrderRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	clientRef := strings.TrimSpace(req.ClientRef)
	if !isUUID(clientRef) {
		writeError(w, http.StatusBadRequest, "INVALID_CLIENT_REF", "clientRef must be a UUID")
		return
	}
	if msg := validateCustomer(req.Customer); msg != "" {
		writeError(w, http.StatusBadRequest, "INVALID_CUSTOMER", msg)
		return
	}
	customer := req.Customer.cleaned()
	lines, status, code, msg := validateItems(req.Items)
	if status != 0 {
		writeError(w, status, code, msg)
		return
	}

	var (
		orderID     string
		orderNumber int64
		createdAt   time.Time
		replayed    bool
	)
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		// A repeated submit of the same draft carries the same clientRef. If an
		// order with it exists, that order is the answer.
		var existing string
		err := tx.QueryRow(r.Context(),
			`SELECT id FROM orders WHERE company_key = $1 AND client_ref = $2`,
			acct.CompanyKey, clientRef).Scan(&existing)
		if err == nil {
			replayed = true
			return loadCreateResult(r.Context(), tx, existing, &orderID, &orderNumber, &createdAt)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// One statement takes the company's counter row and holds it until commit,
		// so a second cashier waits and gets the next number. It rolls back with
		// the transaction, so a failed submit never burns a number.
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO counters (company_key, kind, last_value) VALUES ($1, 'order', 1)
			 ON CONFLICT (company_key, kind)
			 DO UPDATE SET last_value = counters.last_value + 1, updated_at = now()
			 RETURNING last_value`, acct.CompanyKey).Scan(&orderNumber); err != nil {
			return err
		}

		if err := tx.QueryRow(r.Context(),
			`INSERT INTO orders (company_key, order_number, client_ref, customer_name, customer_phone,
			                     customer_address1, customer_address2, customer_address3,
			                     customer_state, customer_pincode, customer_gstin)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			 RETURNING id, created_at`,
			acct.CompanyKey, orderNumber, clientRef,
			customer.Name, customer.Phone,
			customer.Address1, customer.Address2, customer.Address3,
			customer.State, customer.Pincode, customer.GSTIN).Scan(&orderID, &createdAt); err != nil {
			return err
		}

		if err := insertItems(r.Context(), tx, orderID, acct.CompanyKey, lines); err != nil {
			return err
		}

		// Who created it, with its own date and time in IST.
		if _, err := tx.Exec(r.Context(),
			`INSERT INTO order_users (order_id, user_id, company_key, created_date, created_time)
			 VALUES ($1, $2, $3, (now() AT TIME ZONE 'Asia/Kolkata')::date,
			                      (now() AT TIME ZONE 'Asia/Kolkata')::time)`,
			orderID, acct.ID, acct.CompanyKey); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		// Two identical submits at the same instant: the loser of the unique
		// (company_key, client_ref) race answers with the winner's order.
		if db.IsUnique(err) {
			var existing string
			if qerr := s.DB.Pool.QueryRow(r.Context(),
				`SELECT id FROM orders WHERE company_key = $1 AND client_ref = $2`,
				acct.CompanyKey, clientRef).Scan(&existing); qerr == nil {
				if loadErr := loadCreateResult(r.Context(), s.DB.Pool, existing, &orderID, &orderNumber, &createdAt); loadErr == nil {
					replayed = true
					err = nil
				}
			}
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save the order")
		return
	}

	totals, err := totalsFor(r.Context(), s.DB.Pool, orderID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the order totals")
		return
	}
	httpStatus := http.StatusCreated
	if replayed {
		httpStatus = http.StatusOK
	}
	writeJSON(w, httpStatus, createOrderResponse{
		ID: orderID, OrderNumber: orderNumber,
		CreatedAt: createdAt.In(time.UTC).Format(time.RFC3339),
		Totals:    totals,
	})
}

// querier is the little bit of pgx the read helpers need, so they work with a
// pool or with a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadCreateResult(ctx context.Context, q querier, orderID string, id *string, number *int64, createdAt *time.Time) error {
	return q.QueryRow(ctx,
		`SELECT id, order_number, created_at FROM orders WHERE id = $1`, orderID).
		Scan(id, number, createdAt)
}

func insertItems(ctx context.Context, tx pgx.Tx, orderID, companyKey string, lines []line) error {
	barcodes := make([]string, len(lines))
	quantities := make([]int32, len(lines))
	rates := make([]string, len(lines))
	for i, l := range lines {
		barcodes[i] = l.barcode
		quantities[i] = int32(l.quantity)
		rates[i] = l.rate
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO order_items (order_id, company_key, barcode, quantity, rate)
		 SELECT $1, $2, b.barcode, b.quantity, b.rate
		   FROM unnest($3::text[], $4::int[], $5::numeric[]) AS b(barcode, quantity, rate)`,
		orderID, companyKey, barcodes, quantities, rates)
	return err
}

func totalsFor(ctx context.Context, q querier, orderID string) (totalsJSON, error) {
	var t totalsJSON
	var value string
	err := q.QueryRow(ctx,
		`SELECT count(*), COALESCE(sum(quantity), 0), COALESCE(sum(quantity * rate), 0)::text
		   FROM order_items WHERE order_id = $1`, orderID).
		Scan(&t.ItemCount, &t.TotalQuantity, &value)
	t.TotalValue = money(value)
	return t, err
}

var decimalPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// gstinPattern is the shape of a GSTIN: two digits of state code, the ten
// characters of a PAN (five letters, four digits, one letter), the entity
// number, a Z and the check character. A customer without one sends nothing.
var gstinPattern = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][0-9A-Z]Z[0-9A-Z]$`)

// addressLimit is the width of each address column in the database. A line is
// counted in characters, the way VARCHAR(125) counts them, so a name or street
// in a non-Latin script is measured the same on both sides.
const addressLimit = 125

// stateLimit is the width of the state column, and pinLimit the width of the PIN
// code column. A PIN code is six digits in India; the column takes ten so a
// longer code from elsewhere is stored rather than refused.
const (
	stateLimit = 64
	pinLimit   = 10
)

// cleaned is the customer as it is stored: every field trimmed. An empty
// optional field stays the empty string, never NULL.
func (c customerJSON) cleaned() customerJSON {
	return customerJSON{
		Name:     strings.TrimSpace(c.Name),
		Phone:    strings.TrimSpace(c.Phone),
		Address1: strings.TrimSpace(c.Address1),
		Address2: strings.TrimSpace(c.Address2),
		Address3: strings.TrimSpace(c.Address3),
		State:    strings.TrimSpace(c.State),
		Pincode:  strings.TrimSpace(c.Pincode),
		GSTIN:    strings.ToUpper(strings.TrimSpace(c.GSTIN)),
	}
}

// validateCustomer returns a message when a required customer field is blank or
// a field is too long. Only the name and the phone are required: the address,
// the state and the PIN code may all be left out.
func validateCustomer(c customerJSON) string {
	if strings.TrimSpace(c.Name) == "" {
		return "customer name is required"
	}
	if strings.TrimSpace(c.Phone) == "" {
		return "customer phone is required"
	}
	for i, line := range []string{c.Address1, c.Address2, c.Address3} {
		if utf8.RuneCountInString(strings.TrimSpace(line)) > addressLimit {
			return "address line " + strconv.Itoa(i+1) + " is longer than 125 characters"
		}
	}
	if utf8.RuneCountInString(strings.TrimSpace(c.State)) > stateLimit {
		return "state is longer than 64 characters"
	}
	pincode := strings.TrimSpace(c.Pincode)
	if len(pincode) > pinLimit {
		return "PIN code is longer than 10 characters"
	}
	for _, digit := range pincode {
		if digit < '0' || digit > '9' {
			return "PIN code must be digits only"
		}
	}
	// A GST number is optional, and blank is always fine. When one is typed it
	// has to look like a GSTIN, because a wrong one goes on the bill.
	if gstin := strings.ToUpper(strings.TrimSpace(c.GSTIN)); gstin != "" && !gstinPattern.MatchString(gstin) {
		return "GST number must be 15 characters, like 22AAAAA0000A1Z5"
	}
	return ""
}

// validateItems checks every line and returns them ready to insert. A blank
// barcode, a quantity of zero and a negative rate are refused here, and a
// barcode that appears twice in one order is a conflict.
func validateItems(items []itemInput) ([]line, int, string, string) {
	if len(items) == 0 {
		return nil, http.StatusBadRequest, "EMPTY_ORDER", "an order needs at least one item"
	}
	lines := make([]line, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		barcode := strings.TrimSpace(item.Barcode)
		if barcode == "" {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "barcode is required"
		}
		if len(barcode) > 64 {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "barcode is longer than 64 characters"
		}
		if seen[barcode] {
			return nil, http.StatusConflict, "DUPLICATE_BARCODE", "barcode " + barcode + " appears twice in this order"
		}
		seen[barcode] = true

		quantity, err := strconv.Atoi(item.Quantity.String())
		if err != nil {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "quantity must be a whole number"
		}
		if quantity <= 0 {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "quantity must be greater than zero"
		}

		// A blank rate is stored as zero.
		rate := item.Rate.String()
		if rate == "" {
			rate = "0"
		}
		if !decimalPattern.MatchString(rate) {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "rate must be a number"
		}
		if strings.HasPrefix(rate, "-") {
			return nil, http.StatusBadRequest, "INVALID_ITEM", "rate cannot be negative"
		}
		lines = append(lines, line{barcode: barcode, quantity: quantity, rate: rate})
	}
	return lines, 0, "", ""
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return false
			}
		}
	}
	return true
}

// handleListOrders is the shop home list: the caller's own orders for one IST
// day, newest first.
// handleOrdersRead is the one read route for orders. Two kinds of caller arrive
// here and they are answered differently:
//
//   - the shop's billing software, holding the shared BILL_TOKEN instead of a
//     login. It names the company in companyKey and gets the full orders, lines
//     and totals included, filtered the way it always was. The token can read
//     any company whose key it names.
//   - a signed-in shop user, whose company comes from their own row and who can
//     never read another company, whatever the query string says.
func (s *Server) handleOrdersRead(w http.ResponseWriter, r *http.Request) {
	if s.billTokenMatches(r.Header.Get("Authorization")) {
		s.handleBillingOrders(w, r)
		return
	}
	s.authed(s.handleListOrders)(w, r)
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	dateParam := strings.TrimSpace(r.URL.Query().Get("date"))
	day := time.Now().In(ist)
	if dateParam != "" {
		parsed, err := time.ParseInLocation("2006-01-02", dateParam, ist)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_DATE", "date must be YYYY-MM-DD")
			return
		}
		day = parsed
	}
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, ist)
	to := from.AddDate(0, 0, 1)

	filter := listFilter{
		companyKey: acct.CompanyKey,
		from:       from,
		to:         to,
		userID:     acct.ID,
	}
	orders, err := s.queryOrders(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the orders")
		return
	}
	total, quantity, err := s.dayTotal(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the day total")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"date":   from.Format("2006-01-02"),
		"totals": map[string]any{"orders": len(orders), "totalQuantity": quantity, "totalValue": total},
		"orders": orders,
	})
}

// listFilter is the one query behind the shop list and the admin list.
type listFilter struct {
	companyKey string
	from, to   time.Time
	userID     string
	billStatus string
	page       int // 0 means no paging
	pageSize   int
}

func (s *Server) queryOrders(ctx context.Context, f listFilter) ([]orderRowJSON, error) {
	args := []any{f.companyKey, f.from, f.to}
	where := `o.company_key = $1 AND o.created_at >= $2 AND o.created_at < $3`
	if f.userID != "" {
		args = append(args, f.userID)
		where += ` AND ou.user_id = $` + strconv.Itoa(len(args))
	}
	if f.billStatus != "" {
		args = append(args, f.billStatus)
		where += ` AND o.bill_status = $` + strconv.Itoa(len(args))
	}
	limit := ""
	if f.page > 0 {
		args = append(args, f.pageSize, (f.page-1)*f.pageSize)
		limit = ` LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	}
	sql := `SELECT o.id, o.order_number, o.customer_name, o.bill_status,
	               o.bill_number, o.bill_amount::text,
	               count(i.id), COALESCE(sum(i.quantity), 0),
	               COALESCE(sum(i.quantity * i.rate), 0)::text,
	               o.created_at, o.updated_at, u.id, u.full_name
	          FROM orders o
	          JOIN order_users ou ON ou.order_id = o.id
	          LEFT JOIN users u ON u.id = ou.user_id
	          LEFT JOIN order_items i ON i.order_id = o.id
	         WHERE ` + where + `
	         GROUP BY o.id, u.id, u.full_name
	         ORDER BY o.created_at DESC, o.order_number DESC` + limit

	rows, err := s.DB.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []orderRowJSON{}
	for rows.Next() {
		var row orderRowJSON
		var created, updated time.Time
		var creatorID, creatorName *string
		if err := rows.Scan(&row.ID, &row.OrderNumber, &row.CustomerName, &row.BillStatus,
			&row.BillNumber, &row.BillAmount, &row.ItemCount, &row.TotalQuantity, &row.TotalValue,
			&created, &updated, &creatorID, &creatorName); err != nil {
			return nil, err
		}
		row.TotalValue = money(row.TotalValue)
		row.CreatedAt = created.In(time.UTC).Format(time.RFC3339)
		row.UpdatedAt = updated.In(time.UTC).Format(time.RFC3339)
		if creatorID != nil && creatorName != nil {
			row.CreatedBy = &creatorJSON{ID: *creatorID, FullName: *creatorName}
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

// dayTotal is the value and the quantity of everything the filter covers,
// summed by Postgres so no money is ever added up in Go.
func (s *Server) dayTotal(ctx context.Context, f listFilter) (string, int, error) {
	args := []any{f.companyKey, f.from, f.to}
	where := `o.company_key = $1 AND o.created_at >= $2 AND o.created_at < $3`
	if f.userID != "" {
		args = append(args, f.userID)
		where += ` AND ou.user_id = $` + strconv.Itoa(len(args))
	}
	if f.billStatus != "" {
		args = append(args, f.billStatus)
		where += ` AND o.bill_status = $` + strconv.Itoa(len(args))
	}
	var value string
	var quantity int
	err := s.DB.Pool.QueryRow(ctx,
		`SELECT COALESCE(sum(i.quantity * i.rate), 0)::text, COALESCE(sum(i.quantity), 0)
		   FROM orders o
		   JOIN order_users ou ON ou.order_id = o.id
		   JOIN order_items i ON i.order_id = o.id
		  WHERE `+where, args...).Scan(&value, &quantity)
	return money(value), quantity, err
}

// handleGetOrder returns one order with its items, totals and creator.
func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	detail, status, code, msg := s.readOrder(r.Context(), acct, r.PathValue("id"))
	if status != 0 {
		writeError(w, status, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// readOrder loads one order, its items and its creator, and applies the
// visibility rule: an admin of the company, or the user who created it.
func (s *Server) readOrder(ctx context.Context, acct account, id string) (orderDetailJSON, int, string, string) {
	var detail orderDetailJSON
	var created, updated time.Time
	var creatorID, creatorName *string
	err := s.DB.Pool.QueryRow(ctx,
		`SELECT o.id, o.order_number, o.client_ref, o.customer_name, o.customer_phone,
		        o.customer_address1, o.customer_address2, o.customer_address3,
		        o.customer_state, o.customer_pincode, o.customer_gstin,
		        o.bill_status, o.bill_number, o.bill_amount::text, o.created_at, o.updated_at,
		        u.id, u.full_name
		   FROM orders o
		   LEFT JOIN order_users ou ON ou.order_id = o.id
		   LEFT JOIN users u ON u.id = ou.user_id
		  WHERE o.id = $1 AND o.company_key = $2`, id, acct.CompanyKey).
		Scan(&detail.ID, &detail.OrderNumber, &detail.ClientRef,
			&detail.Customer.Name, &detail.Customer.Phone,
			&detail.Customer.Address1, &detail.Customer.Address2, &detail.Customer.Address3,
			&detail.Customer.State, &detail.Customer.Pincode, &detail.Customer.GSTIN,
			&detail.Bill.Status, &detail.Bill.Number, &detail.Bill.Amount,
			&created, &updated, &creatorID, &creatorName)
	if errors.Is(err, pgx.ErrNoRows) {
		return detail, http.StatusNotFound, "NOT_FOUND", "order not found"
	}
	if err != nil {
		return detail, http.StatusInternalServerError, "INTERNAL", "could not read the order"
	}
	if creatorID != nil && !canSeeOrder(acct, *creatorID) {
		// Same answer as a missing order: company B learns nothing about company A.
		return detail, http.StatusNotFound, "NOT_FOUND", "order not found"
	}
	detail.CreatedAt = created.In(time.UTC).Format(time.RFC3339)
	detail.UpdatedAt = updated.In(time.UTC).Format(time.RFC3339)
	if detail.Bill.Amount != nil {
		amount := money(*detail.Bill.Amount)
		detail.Bill.Amount = &amount
	}
	if creatorID != nil && creatorName != nil {
		detail.CreatedBy = &creatorJSON{ID: *creatorID, FullName: *creatorName}
	}

	rows, err := s.DB.Pool.Query(ctx,
		`SELECT id, barcode, quantity, rate::text, (quantity * rate)::text
		   FROM order_items WHERE order_id = $1 ORDER BY barcode`, id)
	if err != nil {
		return detail, http.StatusInternalServerError, "INTERNAL", "could not read the items"
	}
	defer rows.Close()
	detail.Items = []itemJSON{}
	for rows.Next() {
		var item itemJSON
		if err := rows.Scan(&item.ID, &item.Barcode, &item.Quantity, &item.Rate, &item.Value); err != nil {
			return detail, http.StatusInternalServerError, "INTERNAL", "could not read the items"
		}
		item.Rate = money(item.Rate)
		item.Value = money(item.Value)
		detail.Items = append(detail.Items, item)
	}
	totals, err := totalsFor(ctx, s.DB.Pool, id)
	if err != nil {
		return detail, http.StatusInternalServerError, "INTERNAL", "could not read the order totals"
	}
	detail.Totals = totals
	return detail, 0, "", ""
}

// handleUpdateOrder replaces the customer and the whole item list in one
// transaction. An admin may edit any order of the company, a user only their
// own, and nobody may edit one whose bill exists.
func (s *Server) handleUpdateOrder(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	var req updateOrderRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if msg := validateCustomer(req.Customer); msg != "" {
		writeError(w, http.StatusBadRequest, "INVALID_CUSTOMER", msg)
		return
	}
	lines, status, code, msg := validateItems(req.Items)
	if status != 0 {
		writeError(w, status, code, msg)
		return
	}
	customer := req.Customer.cleaned()
	id := r.PathValue("id")

	status, code, msg = s.lockOrder(r.Context(), acct, id, true)
	if status != 0 {
		writeError(w, status, code, msg)
		return
	}
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var billStatus string
		var creator *string
		if err := tx.QueryRow(r.Context(),
			`SELECT o.bill_status, u.id
			   FROM orders o
			   LEFT JOIN order_users ou ON ou.order_id = o.id
			   LEFT JOIN users u ON u.id = ou.user_id
			  WHERE o.id = $1 AND o.company_key = $2
			  FOR UPDATE OF o`, id, acct.CompanyKey).Scan(&billStatus, &creator); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(),
			`UPDATE orders SET customer_name = $2, customer_phone = $3,
			        customer_address1 = $4, customer_address2 = $5, customer_address3 = $6,
			        customer_state = $7, customer_pincode = $8, customer_gstin = $9,
			        updated_at = now()
			  WHERE id = $1`,
			id, customer.Name, customer.Phone,
			customer.Address1, customer.Address2, customer.Address3,
			customer.State, customer.Pincode, customer.GSTIN); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM order_items WHERE order_id = $1`, id); err != nil {
			return err
		}
		if err := insertItems(r.Context(), tx, id, acct.CompanyKey, lines); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE order_users SET updated_at = now() WHERE order_id = $1`, id)
		return err
	})
	if err != nil {
		if db.IsUnique(err) {
			writeError(w, http.StatusConflict, "DUPLICATE_BARCODE", "barcode appears twice in this order")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save the order")
		return
	}
	detail, st, c, m := s.readOrder(r.Context(), acct, id)
	if st != 0 {
		writeError(w, st, c, m)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleUpdateCustomer changes who the order is for and nothing else. The items
// and the bill are left exactly as they are, so unlike a full edit this is
// allowed on an order that already has a bill: a misspelt name or a wrong phone
// number can still be fixed after the bill was written.
func (s *Server) handleUpdateCustomer(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	var req updateCustomerRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if msg := validateCustomer(req.Customer); msg != "" {
		writeError(w, http.StatusBadRequest, "INVALID_CUSTOMER", msg)
		return
	}
	id := r.PathValue("id")
	// A bill freezes the order, customer details included: once the shop's
	// software has been given the bill, changing who it was for would leave the
	// two records disagreeing.
	if status, code, msg := s.lockOrder(r.Context(), acct, id, true); status != 0 {
		writeError(w, status, code, msg)
		return
	}

	customer := req.Customer.cleaned()
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE orders SET customer_name = $3, customer_phone = $4,
		        customer_address1 = $5, customer_address2 = $6, customer_address3 = $7,
		        customer_state = $8, customer_pincode = $9, customer_gstin = $10, updated_at = now()
		  WHERE id = $1 AND company_key = $2`,
		id, acct.CompanyKey, customer.Name, customer.Phone,
		customer.Address1, customer.Address2, customer.Address3,
		customer.State, customer.Pincode, customer.GSTIN)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save the customer")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
		return
	}
	detail, status, code, msg := s.readOrder(r.Context(), acct, id)
	if status != 0 {
		writeError(w, status, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// lockOrder applies the rules that hold before any change: the order must exist
// in the caller's company, the caller must be allowed to touch it, and a
// generated bill locks the items. It runs outside the write transaction only to
// fail fast; the transaction locks the row again before changing anything.
func (s *Server) lockOrder(ctx context.Context, acct account, id string, requirePending bool) (int, string, string) {
	var billStatus string
	var creator *string
	err := s.DB.Pool.QueryRow(ctx,
		`SELECT o.bill_status, u.id
		   FROM orders o
		   LEFT JOIN order_users ou ON ou.order_id = o.id
		   LEFT JOIN users u ON u.id = ou.user_id
		  WHERE o.id = $1 AND o.company_key = $2`, id, acct.CompanyKey).Scan(&billStatus, &creator)
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "NOT_FOUND", "order not found"
	}
	if err != nil {
		return http.StatusInternalServerError, "INTERNAL", "could not read the order"
	}
	if creator == nil || !canSeeOrder(acct, *creator) {
		return http.StatusNotFound, "NOT_FOUND", "order not found"
	}
	if requirePending && billStatus != "pending" {
		return http.StatusConflict, "ORDER_LOCKED", "this order already has a bill, only the bill number and amount can change"
	}
	return 0, "", ""
}

// handleDeleteOrder removes an order that has no bill yet. The order number is
// not returned to the pool: a gap can only come from a deletion.
func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if status, code, msg := s.lockOrder(r.Context(), acct, id, true); status != 0 {
		writeError(w, status, code, msg)
		return
	}
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var billStatus string
		if err := tx.QueryRow(r.Context(),
			`SELECT bill_status FROM orders WHERE id = $1 AND company_key = $2 FOR UPDATE`,
			id, acct.CompanyKey).Scan(&billStatus); err != nil {
			return err
		}
		if billStatus != "pending" {
			return errOrderLocked
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM order_users WHERE order_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM order_items WHERE order_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `DELETE FROM orders WHERE id = $1 AND company_key = $2`, id, acct.CompanyKey)
		return err
	})
	if errors.Is(err, errOrderLocked) {
		writeError(w, http.StatusConflict, "ORDER_LOCKED", "this order already has a bill, only the bill number and amount can change")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not delete the order")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errOrderLocked = errors.New("order locked")
