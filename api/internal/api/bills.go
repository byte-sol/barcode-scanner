package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// handleSetBill is the only bill endpoint. Another piece of software works out
// the bill number, so this service never makes one up and never checks its
// shape: it stores what it is given, sets the amount, and flips the order from
// pending to generated.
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
	billNumber := strings.TrimSpace(req.BillNumber)
	if billNumber == "" {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billNumber is required")
		return
	}
	if len(billNumber) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billNumber is longer than 64 characters")
		return
	}
	amount := req.BillAmount.String()
	if amount == "" {
		amount = "0"
	}
	if !decimalPattern.MatchString(amount) || strings.HasPrefix(amount, "-") {
		writeError(w, http.StatusBadRequest, "INVALID_BILL", "billAmount must be zero or more")
		return
	}

	id := r.PathValue("id")
	var (
		status       int
		code         string
		msg          string
		storedNumber string
		storedAmount string
	)
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var billStatus string
		var creator *string
		err := tx.QueryRow(r.Context(),
			`SELECT o.bill_status, u.id
			   FROM orders o
			   LEFT JOIN order_users ou ON ou.order_id = o.id
			   LEFT JOIN users u ON u.id = ou.user_id
			  WHERE o.id = $1 AND o.company_key = $2
			  FOR UPDATE OF o`, id, acct.CompanyKey).Scan(&billStatus, &creator)
		if errors.Is(err, pgx.ErrNoRows) {
			status, code, msg = http.StatusNotFound, "NOT_FOUND", "order not found"
			return errStop
		}
		if err != nil {
			return err
		}
		if creator == nil || !canSeeOrder(acct, *creator) {
			status, code, msg = http.StatusNotFound, "NOT_FOUND", "order not found"
			return errStop
		}
		return tx.QueryRow(r.Context(),
			`UPDATE orders
			    SET bill_status = 'generated', bill_number = $2, bill_amount = $3::numeric, updated_at = now()
			  WHERE id = $1
			 RETURNING bill_number, bill_amount::text`, id, billNumber, amount).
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

// errStop ends a transaction body early after the handler has already decided
// which HTTP answer to send.
var errStop = errors.New("stop")
