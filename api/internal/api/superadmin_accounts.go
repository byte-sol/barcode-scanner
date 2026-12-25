package api

// Superadmin-side account management. A platform account runs the console, so it
// has to be able to make and repair accounts that the company routes cannot
// touch: a user in any company, and another platform account. The company admin
// routes refuse a superadmin, so these exist next to them rather than inside
// them.
//
// Two rules hold everywhere in this file, the same ones the rest of the app
// follows: every password is hashed with auth.HashPassword before it is stored
// and is never echoed back, and every route starts with requireSuperadmin, so a
// missing token is 401 and a company user or shop admin is 403.

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

type superadminCreateUserRequest struct {
	CompanyKey string `json:"companyKey"`
	FullName   string `json:"fullName"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Role       string `json:"role"`
}

// handleSuperadminCreateUser adds an admin or a user to any company.
func (s *Server) handleSuperadminCreateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req superadminCreateUserRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	// The company key is stored exactly as typed, so it is trimmed and nothing
	// else: a key of the wrong case names a company that does not exist.
	companyKey := strings.TrimSpace(req.CompanyKey)
	if companyKey == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "companyKey is required")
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
	var id, createdAt string
	err = s.DB.Pool.QueryRow(r.Context(),
		`INSERT INTO users (company_key, username, full_name, password_hash, role)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, created_at::text`,
		companyKey, strings.ToLower(strings.TrimSpace(req.Username)),
		strings.TrimSpace(req.FullName), hash, req.Role).Scan(&id, &createdAt)
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "USERNAME_TAKEN", "that username is already taken")
		return
	}
	if db.IsForeignKey(err) {
		writeError(w, http.StatusConflict, "NO_SUCH_COMPANY", "no company has that key")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not create the user")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": map[string]any{
		"id": id, "companyKey": companyKey,
		"fullName": strings.TrimSpace(req.FullName),
		"username": strings.ToLower(strings.TrimSpace(req.Username)),
		"role":     req.Role, "isActive": true, "createdAt": createdAt,
	}})
}

// handleSuperadminResetUserPassword sets a new password for a user in any
// company and signs them out of every device.
func (s *Server) handleSuperadminResetUserPassword(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req resetPasswordRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password is required")
		return
	}
	if len(req.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password must be at most 72 bytes")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE users SET password_hash = $2, token_version = token_version + 1, updated_at = now()
		  WHERE id = $1`, r.PathValue("id"), hash)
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

type superadminAccountRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleSuperadminCreateSuperadmin adds another platform account.
func (s *Server) handleSuperadminCreateSuperadmin(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req superadminAccountRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if !validUsername(username) {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "username must be 3 to 32 characters of a-z, 0-9, dot, dash or underscore")
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "password is required")
		return
	}
	if len(req.Password) > 72 {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "password must be at most 72 bytes")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	var id string
	err = s.DB.Pool.QueryRow(r.Context(),
		`INSERT INTO superadmins (username, password_hash) VALUES ($1, $2) RETURNING id`,
		username, hash).Scan(&id)
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "USERNAME_TAKEN", "that username is already taken")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not create the platform account")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"superadmin": map[string]any{
		"id": id, "username": username, "isActive": true,
	}})
}

type superadminUpdateRequest struct {
	Username *string `json:"username"`
	IsActive *bool   `json:"isActive"`
}

// handleSuperadminUpdate changes a platform account's username or active flag.
func (s *Server) handleSuperadminUpdate(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req superadminUpdateRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	var username *string
	if req.Username != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*req.Username))
		if !validUsername(trimmed) {
			writeError(w, http.StatusBadRequest, "INVALID_USER", "username must be 3 to 32 characters of a-z, 0-9, dot, dash or underscore")
			return
		}
		username = &trimmed
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE superadmins SET username = COALESCE($2::text, username),
		        is_active = COALESCE($3::boolean, is_active), updated_at = now()
		  WHERE id = $1`, r.PathValue("id"), username, req.IsActive)
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "USERNAME_TAKEN", "that username is already taken")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update the platform account")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "platform account not found")
		return
	}
	var id, name string
	var active bool
	if err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT id, username, is_active FROM superadmins WHERE id = $1`, r.PathValue("id")).
		Scan(&id, &name, &active); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the platform account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"superadmin": map[string]any{
		"id": id, "username": name, "isActive": active,
	}})
}

// handleSuperadminResetSuperadminPassword sets a new password for a platform
// account and signs it out everywhere.
func (s *Server) handleSuperadminResetSuperadminPassword(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req resetPasswordRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password is required")
		return
	}
	if len(req.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password must be at most 72 bytes")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE superadmins SET password_hash = $2, token_version = token_version + 1, updated_at = now()
		  WHERE id = $1`, r.PathValue("id"), hash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not reset the password")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "platform account not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// superadminCreateOrderRequest is the console's order form: a company key, the
// customer, and the lines. The number always comes from the company's counter,
// in the same transaction as the rows, so the console and the shop cannot drift.
type superadminCreateOrderRequest struct {
	CompanyKey string       `json:"companyKey"`
	ClientRef  string       `json:"clientRef"`
	Customer   customerJSON `json:"customer"`
	Items      []itemInput  `json:"items"`
}

// handleSuperadminCreateOrder takes an order for any company. The shop endpoint
// cannot be used for this: it refuses a platform account, because an order
// belongs to a company user. The console is the shop here, so the order is
// written without an order_users row - nobody at the shop took it.
func (s *Server) handleSuperadminCreateOrder(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req superadminCreateOrderRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	companyKey := strings.TrimSpace(req.CompanyKey)
	if companyKey == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "companyKey is required")
		return
	}
	var exists bool
	if err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT EXISTS (SELECT 1 FROM companies WHERE company_key = $1)`, companyKey).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the company")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "NO_SUCH_COMPANY", "no company has that key")
		return
	}

	clientRef := strings.TrimSpace(req.ClientRef)
	if clientRef == "" {
		// A console submit has no draft to replay, so the reference is made here.
		if err := s.DB.Pool.QueryRow(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&clientRef); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not make a client reference")
			return
		}
	} else if !isUUID(clientRef) {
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
	)
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO counters (company_key, kind, last_value) VALUES ($1, 'order', 1)
			 ON CONFLICT (company_key, kind)
			 DO UPDATE SET last_value = counters.last_value + 1, updated_at = now()
			 RETURNING last_value`, companyKey).Scan(&orderNumber); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO orders (company_key, order_number, client_ref, customer_name, customer_phone,
			                     customer_address1, customer_address2, customer_address3,
			                     customer_state, customer_pincode)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			 RETURNING id, created_at`,
			companyKey, orderNumber, clientRef,
			customer.Name, customer.Phone,
			customer.Address1, customer.Address2, customer.Address3,
			customer.State, customer.Pincode).Scan(&orderID, &createdAt); err != nil {
			return err
		}
		return insertItems(r.Context(), tx, orderID, companyKey, lines)
	})
	if err != nil {
		writeConstraintError(w, err)
		return
	}
	totals, err := totalsFor(r.Context(), s.DB.Pool, orderID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the order totals")
		return
	}
	writeJSON(w, http.StatusCreated, createOrderResponse{
		ID: orderID, OrderNumber: orderNumber,
		CreatedAt: createdAt.In(time.UTC).Format(time.RFC3339),
		Totals:    totals,
	})
}

type superadminUpdateUserRequest struct {
	FullName *string `json:"fullName"`
	Username *string `json:"username"`
	Role     *string `json:"role"`
	IsActive *bool   `json:"isActive"`
}

// handleSuperadminUpdateUser changes a user in any company. The company admin
// route cannot do this for the console, because a platform account is refused
// there.
func (s *Server) handleSuperadminUpdateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req superadminUpdateUserRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	var fullName, username *string
	if req.FullName != nil {
		trimmed := strings.TrimSpace(*req.FullName)
		if trimmed == "" {
			writeError(w, http.StatusBadRequest, "INVALID_USER", "fullName is required")
			return
		}
		fullName = &trimmed
	}
	if req.Username != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*req.Username))
		if !validUsername(trimmed) {
			writeError(w, http.StatusBadRequest, "INVALID_USER", "username must be 3 to 32 characters of a-z, 0-9, dot, dash or underscore")
			return
		}
		username = &trimmed
	}
	if req.Role != nil && *req.Role != "admin" && *req.Role != "user" {
		writeError(w, http.StatusBadRequest, "INVALID_USER", "role must be admin or user")
		return
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE users SET full_name = COALESCE($2::text, full_name),
		        username = COALESCE($3::text, username),
		        role = COALESCE($4::text, role),
		        is_active = COALESCE($5::boolean, is_active), updated_at = now()
		  WHERE id = $1`, r.PathValue("id"), fullName, username, req.Role, req.IsActive)
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "USERNAME_TAKEN", "that username is already taken")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update the user")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	var id, key, name, uname, role string
	var active bool
	if err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT id, company_key, full_name, username, role, is_active FROM users WHERE id = $1`,
		r.PathValue("id")).Scan(&id, &key, &name, &uname, &role, &active); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": map[string]any{
		"id": id, "companyKey": key, "fullName": name, "username": uname,
		"role": role, "isActive": active,
	}})
}
