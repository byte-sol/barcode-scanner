package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The billing partner's own namespace. It reads orders and never writes
// anything, it takes the shared bill token instead of a login, and every answer
// is scoped to the company key in the query. Keeping it under /api/billing means
// it can never be mistaken for a route the shop's own app uses, and it can be
// closed or reshaped without touching them.

// handleBillingOrders lists one company's orders for the billing software. It is
// the only route in this namespace: orderNumber narrows it to one order, so
// there is no second shape to keep in step.
//
//	GET /api/orders?companyKey=SHOP000001&date=2026-12-25  (with the bill token)
func (s *Server) handleBillingOrders(w http.ResponseWriter, r *http.Request) {
	if !s.billTokenMatches(r.Header.Get("Authorization")) {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "missing or wrong bill token")
		return
	}
	s.billingOrdersRead(w, r)
}

// handlePublicBillingOrders is the same read with no token at all, for a
// billing integration that cannot send a header:
//
//	GET /api/public/orders?companyKey=SHOP000001&date=2026-12-25
//
// Nothing else changes: the same filters, the same answer, the same company
// key. The key is now the only thing that scopes the answer, so whoever knows a
// shop's key can read that shop's orders. That is the trade the open route
// makes, and it is why the token route is still there for callers that can send
// one.
func (s *Server) handlePublicBillingOrders(w http.ResponseWriter, r *http.Request) {
	s.billingOrdersRead(w, r)
}

// billingOrdersRead is the read both routes share: the token route arrives here
// once the token has matched, the public route straight from the router.
func (s *Server) billingOrdersRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	// The company key is compared exactly as it is stored: "sharma" and
	// "SHARMA" are two different shops, so the case is never rewritten here.
	companyKey := strings.TrimSpace(q.Get("companyKey"))
	if companyKey == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "companyKey is required")
		return
	}

	// The business day, the same one the shop's own Today list uses: midnight to
	// midnight in the shop's timezone. A date wins over a range when both are
	// sent. With neither, nothing bounds the dates and the list is every order
	// the company has; page and pageSize keep that answer finite.
	var from, to time.Time
	if q.Get("date") != "" || q.Get("dateFrom") != "" || q.Get("dateTo") != "" {
		var err error
		from, to, err = dateRange(q.Get("date"), q.Get("dateFrom"), q.Get("dateTo"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_DATE", "dates must be YYYY-MM-DD")
			return
		}
	}

	billStatus, ok := billingBillStatus(q.Get("billStatus"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_BILL_STATUS", "billStatus must be pending or billed")
		return
	}

	filter := billingQuery{
		companyKey: companyKey,
		from:       from,
		to:         to,
		billStatus: billStatus,
		phone:      strings.TrimSpace(q.Get("customerPhone")),
	}

	if raw := strings.TrimSpace(q.Get("orderNumber")); raw != "" {
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || number <= 0 {
			writeError(w, http.StatusBadRequest, "INVALID_ORDER_NUMBER", "orderNumber must be a whole number above zero")
			return
		}
		filter.orderNumber = &number
	}

	filter.page, filter.pageSize = billingPageParams(q.Get("page"), q.Get("pageSize"))

	orders, total, err := s.billingOrders(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the orders")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orders":   orders,
		"total":    total,
		"page":     filter.page,
		"pageSize": filter.pageSize,
	})
}

// billingQuery is one page of one company's orders. A zero from or to means
// that side is not bounded.
type billingQuery struct {
	companyKey  string
	from, to    time.Time
	orderNumber *int64
	billStatus  string
	phone       string
	page        int
	pageSize    int
}

// billingBillStatus turns the partner's word into the one this service stores.
// The column and every response say "pending" or "generated"; the partner is
// offered "pending" and "billed", and "generated" is accepted too, so a caller
// that copied the word out of a response is not punished for it.
func billingBillStatus(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case "pending":
		return "pending", true
	case "billed", "generated":
		return "generated", true
	default:
		return "", false
	}
}

// billingPageParams reads page and pageSize for this namespace: fifty a page by
// default, never more than two hundred.
func billingPageParams(pageParam, sizeParam string) (int, int) {
	page := atoiDefault(pageParam, 1)
	if page < 1 {
		page = 1
	}
	size := atoiDefault(sizeParam, 50)
	if size < 1 {
		size = 50
	}
	if size > 200 {
		size = 200
	}
	return page, size
}

// billingWhere builds the predicate every filter goes into, company key first.
// The count and the page both use it, so they can never disagree about what the
// filter means, and the company key is always one of the predicates: nothing
// from another company is read and then dropped in Go.
func billingWhere(q billingQuery) (string, []any) {
	args := []any{q.companyKey}
	where := `o.company_key = $1`
	if !q.from.IsZero() {
		args = append(args, q.from)
		where += ` AND o.created_at >= $` + strconv.Itoa(len(args))
	}
	if !q.to.IsZero() {
		args = append(args, q.to)
		where += ` AND o.created_at < $` + strconv.Itoa(len(args))
	}
	if q.orderNumber != nil {
		args = append(args, *q.orderNumber)
		where += ` AND o.order_number = $` + strconv.Itoa(len(args))
	}
	if q.billStatus != "" {
		args = append(args, q.billStatus)
		where += ` AND o.bill_status = $` + strconv.Itoa(len(args))
	}
	if q.phone != "" {
		// A phone is written by hand, so spaces and dashes are ignored and only
		// the digits have to match.
		args = append(args, q.phone)
		where += ` AND regexp_replace(o.customer_phone, '[^0-9]', '', 'g') = regexp_replace($` +
			strconv.Itoa(len(args)) + `, '[^0-9]', '', 'g')`
	}
	return where, args
}

// billingOrders reads one page of one company's orders and the total the filter
// matches, so the caller can page.
func (s *Server) billingOrders(ctx context.Context, q billingQuery) ([]orderDetailJSON, int, error) {
	where, args := billingWhere(q)

	// The count is its own statement. A window count over the page would come
	// back empty on a page past the end, and then an empty page would be
	// indistinguishable from an empty filter.
	var total int
	if err := s.DB.Pool.QueryRow(ctx,
		`SELECT count(DISTINCT o.id)
		   FROM orders o
		   LEFT JOIN order_users ou ON ou.order_id = o.id
		  WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []orderDetailJSON{}, 0, nil
	}

	sql := `SELECT o.id, o.order_number, o.client_ref, o.customer_name, o.customer_phone,
	               o.customer_address1, o.customer_address2, o.customer_address3,
	               o.customer_state, o.customer_pincode, o.customer_gstin,
	               o.bill_status, o.bill_number, o.bill_amount::text,
	               o.created_at, o.updated_at, u.id, u.full_name,
	               count(i.id), COALESCE(sum(i.quantity), 0),
	               COALESCE(sum(i.quantity * i.rate), 0)::text
	          FROM orders o
	          LEFT JOIN order_users ou ON ou.order_id = o.id
	          LEFT JOIN users u ON u.id = ou.user_id
	          LEFT JOIN order_items i ON i.order_id = o.id
	         WHERE ` + where + `
	         GROUP BY o.id, u.id, u.full_name
	         ORDER BY o.created_at DESC, o.order_number DESC`

	pageArgs := args
	if q.page > 0 {
		pageArgs = append(append([]any{}, args...), q.pageSize, (q.page-1)*q.pageSize)
		sql += ` LIMIT $` + strconv.Itoa(len(args)+1) + ` OFFSET $` + strconv.Itoa(len(args)+2)
	}

	rows, err := s.DB.Pool.Query(ctx, sql, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	orders := []orderDetailJSON{}
	ids := []string{}
	for rows.Next() {
		var detail orderDetailJSON
		var created, updated time.Time
		var creatorID, creatorName *string
		if err := rows.Scan(&detail.ID, &detail.OrderNumber, &detail.ClientRef,
			&detail.Customer.Name, &detail.Customer.Phone,
			&detail.Customer.Address1, &detail.Customer.Address2, &detail.Customer.Address3,
			&detail.Customer.State, &detail.Customer.Pincode, &detail.Customer.GSTIN,
			&detail.Bill.Status, &detail.Bill.Number, &detail.Bill.Amount,
			&created, &updated, &creatorID, &creatorName,
			&detail.Totals.ItemCount, &detail.Totals.TotalQuantity, &detail.Totals.TotalValue); err != nil {
			return nil, 0, err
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
		detail.Totals.TotalValue = money(detail.Totals.TotalValue)
		detail.Items = []itemJSON{}
		orders = append(orders, detail)
		ids = append(ids, detail.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(orders) == 0 {
		return orders, total, nil
	}

	// The items of the whole page in one query, so a page of fifty is two
	// statements and not fifty-one.
	items, err := s.billingItems(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for at := range orders {
		if found, ok := items[orders[at].ID]; ok {
			orders[at].Items = found
		}
	}
	return orders, total, nil
}

// billingItems reads the lines of every order on the page.
func (s *Server) billingItems(ctx context.Context, orderIDs []string) (map[string][]itemJSON, error) {
	rows, err := s.DB.Pool.Query(ctx,
		`SELECT order_id, id, barcode, quantity, rate::text, (quantity * rate)::text
		   FROM order_items WHERE order_id = ANY($1) ORDER BY barcode`, orderIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byOrder := map[string][]itemJSON{}
	for rows.Next() {
		var orderID string
		var item itemJSON
		if err := rows.Scan(&orderID, &item.ID, &item.Barcode, &item.Quantity, &item.Rate, &item.Value); err != nil {
			return nil, err
		}
		item.Rate = money(item.Rate)
		item.Value = money(item.Value)
		byOrder[orderID] = append(byOrder[orderID], item)
	}
	return byOrder, rows.Err()
}
