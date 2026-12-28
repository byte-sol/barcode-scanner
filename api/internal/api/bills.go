package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// handleSetBill writes a bill on the order named by its id. Another piece of
// software works out the bill number, so this service never makes one up and
// never checks its shape: it stores what it is given, sets the amount, and
// flips the order from pending to generated.
//
// On an order that already has a bill the same call only replaces the bill
// number and the amount, which is the one edit allowed after generation.
func (s *Server) handleSetBill(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return
	}
	var req billRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	s.applyBill(w, r, billCaller{companyKey: acct.CompanyKey, account: acct, signedIn: true},
		orderRef{id: r.PathValue("id")}, req.BillNumber, req.BillAmount)
}

// billByShopNumber is the bill call the shop's own billing software makes: it
// knows the shop and the order number it printed, and nothing else about this
// service.
type billByShopNumber struct {
	CompanyKey  string      `json:"companyKey"`
	OrderNumber json.Number `json:"orderNumber"`
	BillNumber  string      `json:"billNumber"`
	BillAmount  json.Number `json:"billAmount"`
}

// handleSetBillByNumber writes a bill on the order named by the company and the
// order number the shop sees. That pair names one order for good: the counter
// only goes up, and (company_key, order_number) is unique, so no date is
// needed.
//
// It takes no login: the shop's billing software sends the one shared secret as
// a bearer token instead of a user's, so it never has to hold a password. A
// missing or wrong token is refused before the body is read, and every other
// miss - an unknown company, an unknown number, an order that is not that
// company's - is the same 404, so this endpoint never tells one shop that
// another shop's order exists.
func (s *Server) handleSetBillByNumber(w http.ResponseWriter, r *http.Request) {
	if !s.billTokenMatches(r.Header.Get("Authorization")) {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "missing or wrong bill token")
		return
	}
	s.setBillByShopNumber(w, r)
}

// handlePublicSetBillByNumber writes the same bill with no token at all, for a
// billing integration that cannot send a header:
//
//	PUT /api/public/orders/bill
//
// The body, the checks and the answer are identical to the token route. What
// the token used to establish - that the caller is this service's billing
// partner - the company key now carries alone, so anyone who knows a shop's key
// can write bills on that shop's orders. The app's own users are unaffected:
// they still go through a login on PUT /api/orders/{id}/bill.
func (s *Server) handlePublicSetBillByNumber(w http.ResponseWriter, r *http.Request) {
	s.setBillByShopNumber(w, r)
}

// setBillByShopNumber is the write both routes share: the token route arrives
// here once the token has matched, the public route straight from the router.
func (s *Server) setBillByShopNumber(w http.ResponseWriter, r *http.Request) {
	var req billByShopNumber
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	// The key is the company's own, exactly as it is stored: "sharma" is not
	// "SHARMA". Trim what was sent, then compare as it is.
	companyKey := strings.TrimSpace(req.CompanyKey)
	if companyKey == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "companyKey is required")
		return
	}
	number, err := wholeNumber(req.OrderNumber)
	if err != nil || number <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ORDER_NUMBER", "orderNumber must be a whole number above zero")
		return
	}
	s.applyBill(w, r, billCaller{companyKey: companyKey},
		orderRef{number: number, byNumber: true}, req.BillNumber, req.BillAmount)
}

// billCaller is who a bill call is acting for: a signed-in company user on the
// id route, or the shop's billing software naming its company in the body.
type billCaller struct {
	companyKey string
	account    account
	signedIn   bool
}

// mayWrite says whether this caller may write the bill of an order taken by
// creatorID. A signed-in user is bound by the same rule as everywhere else: an
// admin of the company, or the user who took the order. The billing software
// holds the shared token and acts for the company as a whole, and the company
// is the one in its body.
func (c billCaller) mayWrite(creatorID string) bool {
	if !c.signedIn {
		return true
	}
	return canSeeOrder(c.account, creatorID)
}

// orderRef is how the caller named the order: the id this API minted, or the
// serial number the shop knows it by.
type orderRef struct {
	id       string
	number   int64
	byNumber bool
}

// orderForBill reads the row a bill is about to be written on. The order is
// found either way by one of two fixed predicates; the company key is always
// the one the caller was allowed to name, so tenancy is never taken on trust
// from an unauthenticated caller beyond that check.
const orderForBill = `SELECT o.id, o.bill_status, u.id
		FROM orders o
		LEFT JOIN order_users ou ON ou.order_id = o.id
		LEFT JOIN users u ON u.id = ou.user_id
	 WHERE %s AND o.company_key = $2
	 FOR UPDATE OF o`

// applyBill validates the bill and writes it on the order ref names, whichever
// way that order was named.
func (s *Server) applyBill(w http.ResponseWriter, r *http.Request, caller billCaller, ref orderRef, rawNumber string, rawAmount json.Number) {
	billNumber := strings.TrimSpace(rawNumber)
	if billNumber == "" {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billNumber is required")
		return
	}
	if len(billNumber) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billNumber is longer than 64 characters")
		return
	}
	amount := rawAmount.String()
	if amount == "" {
		amount = "0"
	}
	if !decimalPattern.MatchString(amount) || strings.HasPrefix(amount, "-") {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billAmount must be zero or more")
		return
	}

	var (
		status       int
		code         string
		msg          string
		storedNumber string
		storedAmount string
	)
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var orderID, billStatus string
		var creator *string
		var row pgx.Row
		if ref.byNumber {
			row = tx.QueryRow(r.Context(), fmt.Sprintf(orderForBill, "o.order_number = $1"), ref.number, caller.companyKey)
		} else {
			row = tx.QueryRow(r.Context(), fmt.Sprintf(orderForBill, "o.id = $1"), ref.id, caller.companyKey)
		}
		err := row.Scan(&orderID, &billStatus, &creator)
		if errors.Is(err, pgx.ErrNoRows) {
			status, code, msg = http.StatusNotFound, "NOT_FOUND", "order not found"
			return errStop
		}
		if err != nil {
			return err
		}
		if creator == nil || !caller.mayWrite(*creator) {
			status, code, msg = http.StatusNotFound, "NOT_FOUND", "order not found"
			return errStop
		}
		return tx.QueryRow(r.Context(),
			`UPDATE orders
			    SET bill_status = 'generated', bill_number = $2, bill_amount = $3::numeric, updated_at = now()
			  WHERE id = $1
			 RETURNING bill_number, bill_amount::text`, orderID, billNumber, amount).
			Scan(&storedNumber, &storedAmount)
	})
	if errors.Is(err, errStop) {
		writeError(w, status, code, msg)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save the bill")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"billStatus": "generated",
		"billNumber": storedNumber,
		"billAmount": money(storedAmount),
	})
}

// billTokenMatches compares the Authorization header with the configured shared
// secret in constant time. The header has to be a bearer token; a login token
// sent here is simply a value that does not match. An unset secret refuses
// everything, so a missing BILL_TOKEN closes the endpoint rather than opening
// it.
func (s *Server) billTokenMatches(header string) bool {
	want := s.Cfg.BillToken
	if want == "" || !strings.HasPrefix(header, "Bearer ") {
		return false
	}
	given := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if given == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(given), []byte(want)) == 1
}

// wholeNumberPattern accepts a run of digits and nothing else, so an order
// number that arrives as 3.5 is refused rather than rounded.
var wholeNumberPattern = regexp.MustCompile(`^[0-9]+$`)

// wholeNumber reads an order number that arrived as a JSON number or as a
// string of digits.
func wholeNumber(n json.Number) (int64, error) {
	text := n.String()
	if !wholeNumberPattern.MatchString(text) {
		return 0, errors.New("not a whole number")
	}
	return strconv.ParseInt(text, 10, 64)
}

// errStop ends a transaction body early after the handler has already decided
// which HTTP answer to send.
var errStop = errors.New("stop")
