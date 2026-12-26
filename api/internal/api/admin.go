package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

// handleAdminOrders is the company's whole order book, with filters.
func (s *Server) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	from, to, err := dateRange(query.Get("date"), query.Get("from"), query.Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_DATE", "dates must be YYYY-MM-DD")
		return
	}
	filter := listFilter{
		companyKey: acct.CompanyKey,
		from:       from,
		to:         to,
		userID:     strings.TrimSpace(query.Get("userId")),
		billStatus: strings.TrimSpace(query.Get("billStatus")),
	}
	filter.page, filter.pageSize = pageParams(r)

	orders, err := s.queryOrders(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the orders")
		return
	}
	total, err := s.countOrders(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not count the orders")
		return
	}
	value, quantity, err := s.dayTotal(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the day total")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"page":     filter.page,
		"pageSize": filter.pageSize,
		"total":    total,
		"orders":   orders,
		"totals":   map[string]any{"orders": total, "totalQuantity": quantity, "totalValue": value},
	})
}

// dateRange turns a single date, or a from and to pair, into the half-open IST
// window the queries use. With nothing given it means today.
func dateRange(date, fromParam, toParam string) (time.Time, time.Time, error) {
	parse := func(value string) (time.Time, error) {
		return time.ParseInLocation("2006-01-02", value, ist)
	}
	if date != "" {
		day, err := parse(date)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		return day, day.AddDate(0, 0, 1), nil
	}
	if fromParam != "" || toParam != "" {
		start := time.Now().In(ist)
		end := start
		if fromParam != "" {
			parsed, err := parse(fromParam)
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			start = parsed
		}
		if toParam != "" {
			parsed, err := parse(toParam)
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			end = parsed
		}
		return start, end.AddDate(0, 0, 1), nil
	}
	now := time.Now().In(ist)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ist)
	return start, start.AddDate(0, 0, 1), nil
}

func (s *Server) countOrders(ctx context.Context, f listFilter) (int, error) {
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
	var total int
	err := s.DB.Pool.QueryRow(ctx,
		`SELECT count(*) FROM orders o JOIN order_users ou ON ou.order_id = o.id WHERE `+where,
		args...).Scan(&total)
	return total, err
}

// handleAdminListUsers shows the company's admins and users.
func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	rows, err := s.DB.Pool.Query(r.Context(),
		`SELECT id, full_name, username, role, is_active, last_login_at
		   FROM users WHERE company_key = $1 ORDER BY role, full_name`, acct.CompanyKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the users")
		return
	}
	defer rows.Close()
	users := []map[string]any{}
	for rows.Next() {
		var id, fullName, username, role string
		var active bool
		var lastLogin *time.Time
		if err := rows.Scan(&id, &fullName, &username, &role, &active, &lastLogin); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the users")
			return
		}
		user := map[string]any{
			"id": id, "fullName": fullName, "username": username,
			"role": role, "isActive": active,
		}
		if lastLogin != nil {
			user["lastLoginAt"] = lastLogin.In(time.UTC).Format(time.RFC3339)
		}
		users = append(users, user)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

type createUserRequest struct {
	FullName string `json:"fullName"`
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// handleAdminCreateUser adds an admin or a user to the caller's company. There
// is no email, so an admin sets the password and can reset it later.
func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	var req createUserRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if status, code, msg := validateNewUser(req.FullName, req.Username, req.Password, req.Role); status != 0 {
		writeError(w, status, code, msg)
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	var id string
	err = s.DB.Pool.QueryRow(r.Context(),
		`INSERT INTO users (company_key, username, full_name, password_hash, role)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		acct.CompanyKey, strings.ToLower(strings.TrimSpace(req.Username)),
		strings.TrimSpace(req.FullName), hash, req.Role).Scan(&id)
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "USERNAME_TAKEN", "that username is already taken")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not create the user")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": map[string]any{
		"id": id, "fullName": strings.TrimSpace(req.FullName),
		"username": strings.ToLower(strings.TrimSpace(req.Username)),
		"role":     req.Role, "isActive": true,
	}})
}

// validateNewUser holds the rules for a new account in one place.
func validateNewUser(fullName, username, password, role string) (int, string, string) {
	if strings.TrimSpace(fullName) == "" {
		return http.StatusBadRequest, "INVALID_USER", "fullName is required"
	}
	if !validUsername(strings.TrimSpace(username)) {
		return http.StatusBadRequest, "INVALID_USER", "username must be 3 to 32 characters of a-z, 0-9, dot, dash or underscore"
	}
	if password == "" {
		return http.StatusBadRequest, "INVALID_USER", "password is required"
	}
	if len(password) > 72 {
		// bcrypt cannot hash past 72 bytes; refusing is clearer than truncating.
		return http.StatusBadRequest, "INVALID_USER", "password must be at most 72 bytes"
	}
	if role != "admin" && role != "user" {
		return http.StatusBadRequest, "INVALID_USER", "role must be admin or user"
	}
	return 0, "", ""
}

func validUsername(username string) bool {
	if len(username) < 3 || len(username) > 32 {
		return false
	}
	for _, c := range username {
		ok := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

type updateUserRequest struct {
	FullName *string `json:"fullName"`
	Role     *string `json:"role"`
	IsActive *bool   `json:"isActive"`
}

// handleAdminUpdateUser changes a name, a role or the active flag. Two guards
// keep a company from locking itself out: an admin cannot demote or deactivate
// themselves, and the last active admin cannot be removed.
func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	var req updateUserRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if req.Role != nil && *req.Role != "admin" && *req.Role != "user" {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "role must be admin or user")
		return
	}
	id := r.PathValue("id")

	var status int
	var code, msg string
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var role string
		var active bool
		err := tx.QueryRow(r.Context(),
			`SELECT role, is_active FROM users WHERE id = $1 AND company_key = $2 FOR UPDATE`,
			id, acct.CompanyKey).Scan(&role, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			status, code, msg = http.StatusNotFound, "NOT_FOUND", "user not found"
			return errStop
		}
		if err != nil {
			return err
		}
		demoting := req.Role != nil && *req.Role == "user" && role == "admin"
		deactivating := req.IsActive != nil && !*req.IsActive && active
		if id == acct.ID && (demoting || deactivating) {
			status, code, msg = http.StatusConflict, "SELF_CHANGE", "an admin cannot demote or deactivate themselves"
			return errStop
		}
		if (demoting || deactivating) && role == "admin" {
			var others int
			if err := tx.QueryRow(r.Context(),
				`SELECT count(*) FROM users
				  WHERE company_key = $1 AND role = 'admin' AND is_active AND id <> $2`,
				acct.CompanyKey, id).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				status, code, msg = http.StatusConflict, "LAST_ADMIN", "the company needs one active admin"
				return errStop
			}
		}
		_, err = tx.Exec(r.Context(),
			`UPDATE users SET
			     full_name  = COALESCE($2::text, full_name),
			     role       = COALESCE($3::text, role),
			     is_active  = COALESCE($4::boolean, is_active),
			     token_version = token_version + CASE
			         WHEN $4::boolean IS FALSE OR ($3::text IS NOT NULL AND $3::text <> role) THEN 1 ELSE 0 END,
			     updated_at = now()
			   WHERE id = $1`,
			id, req.FullName, req.Role, req.IsActive)
		return err
	})
	if errors.Is(err, errStop) {
		writeError(w, status, code, msg)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update the user")
		return
	}
	s.writeUser(r, w, id, acct.CompanyKey)
}

type resetPasswordRequest struct {
	NewPassword string `json:"newPassword"`
}

// handleAdminResetPassword sets a new password and bumps token_version, which
// signs that person out of every device. Without email this is the only reset.
func (s *Server) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	acct, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	var req resetPasswordRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "password is required")
		return
	}
	if len(req.NewPassword) > 72 {
		// bcrypt cannot hash past 72 bytes; refusing is clearer than truncating.
		writeError(w, http.StatusBadRequest, "INVALID_USER", "password must be at most 72 bytes")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE users SET password_hash = $3, token_version = token_version + 1, updated_at = now()
		  WHERE id = $1 AND company_key = $2`, r.PathValue("id"), acct.CompanyKey, hash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not reset the password")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeUser answers with one user row after a change.
func (s *Server) writeUser(r *http.Request, w http.ResponseWriter, id, companyKey string) {
	var fullName, username, role string
	var active bool
	var lastLogin *time.Time
	err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT full_name, username, role, is_active, last_login_at FROM users
		  WHERE id = $1 AND company_key = $2`, id, companyKey).
		Scan(&fullName, &username, &role, &active, &lastLogin)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the user")
		return
	}
	user := map[string]any{
		"id": id, "fullName": fullName, "username": username, "role": role, "isActive": active,
	}
	if lastLogin != nil {
		user["lastLoginAt"] = lastLogin.In(time.UTC).Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
