package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

var companyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)

type createCompanyRequest struct {
	CompanyKey string `json:"companyKey"`
	Name       string `json:"name"`
	Admin      struct {
		FullName string `json:"fullName"`
		Username string `json:"username"`
		Password string `json:"password"`
	} `json:"admin"`
}

// handleCreateCompany makes a tenant in one transaction: the company, its order
// counter and the first admin. A company never exists without a counter row and
// without somebody who can sign in.
func (s *Server) handleCreateCompany(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req createCompanyRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	// The key is stored exactly as it is typed: "sharma" and "SHARMA" are two
	// different companies, so nothing here changes its case.
	key := strings.TrimSpace(req.CompanyKey)
	// The column is VARCHAR(10), so a longer key is refused here instead of
	// coming back from the database as an internal error.
	if len(key) > 10 {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "the company key is at most 10 characters of A-Z, a-z and 0-9")
		return
	}
	if !companyKeyPattern.MatchString(key) {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "the company key must contain one or more characters of A-Z, a-z and 0-9")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY", "name is required")
		return
	}
	if status, code, msg := validateNewUser(req.Admin.FullName, req.Admin.Username, req.Admin.Password, "admin"); status != 0 {
		writeError(w, status, code, msg)
		return
	}
	hash, err := auth.HashPassword(req.Admin.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}

	var (
		companyID, adminID string
		createdAt          time.Time
	)
	err = s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO companies (company_key, name) VALUES ($1, $2)
			 RETURNING company_key, created_at`, key, strings.TrimSpace(req.Name)).
			Scan(&companyID, &createdAt); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(),
			`INSERT INTO counters (company_key, kind, last_value) VALUES ($1, 'order', 0)`, key); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(),
			`INSERT INTO users (company_key, username, full_name, password_hash, role)
			 VALUES ($1, $2, $3, $4, 'admin') RETURNING id`,
			key, strings.ToLower(strings.TrimSpace(req.Admin.Username)),
			strings.TrimSpace(req.Admin.FullName), hash).Scan(&adminID)
	})
	if db.IsUnique(err) {
		writeError(w, http.StatusConflict, "COMPANY_KEY_TAKEN", "that company key or username is already taken")
		return
	}
	if db.IsCheck(err) {
		writeError(w, http.StatusBadRequest, "INVALID_COMPANY_KEY", "the company key must contain one or more characters of A-Z, a-z and 0-9")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not create the company")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"company": map[string]any{
			"companyKey": companyID, "name": strings.TrimSpace(req.Name),
			"isActive": true, "createdAt": createdAt.In(time.UTC).Format(time.RFC3339),
		},
		"admin": map[string]any{
			"id": adminID, "fullName": strings.TrimSpace(req.Admin.FullName),
			"username": strings.ToLower(strings.TrimSpace(req.Admin.Username)),
		},
	})
}

// handleListCompanies shows every tenant with its counts.
func (s *Server) handleListCompanies(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	rows, err := s.DB.Pool.Query(r.Context(),
		`SELECT c.company_key, c.name, c.is_active, c.created_at,
		        (SELECT count(*) FROM users u WHERE u.company_key = c.company_key),
		        (SELECT count(*) FROM orders o WHERE o.company_key = c.company_key)
		   FROM companies c ORDER BY c.created_at DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the companies")
		return
	}
	defer rows.Close()
	companies := []map[string]any{}
	for rows.Next() {
		var key, name string
		var active bool
		var created time.Time
		var users, orders int
		if err := rows.Scan(&key, &name, &active, &created, &users, &orders); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the companies")
			return
		}
		companies = append(companies, map[string]any{
			"companyKey": key, "name": name, "isActive": active,
			"createdAt": created.In(time.UTC).Format(time.RFC3339),
			"userCount": users, "orderCount": orders,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"companies": companies})
}

type updateCompanyRequest struct {
	Name     *string `json:"name"`
	IsActive *bool   `json:"isActive"`
}

// handleUpdateCompany changes a company's name or active flag. The key is not
// accepted here, and the trigger in the database refuses it anyway.
func (s *Server) handleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	var req updateCompanyRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	// The key names the company exactly as it was stored, case and all: the
	// path is trimmed like every other place a key arrives, but never re-cased.
	key := strings.TrimSpace(r.PathValue("key"))
	tag, err := s.DB.Pool.Exec(r.Context(),
		`UPDATE companies SET name = COALESCE($2::text, name), is_active = COALESCE($3::boolean, is_active),
		        updated_at = now()
		  WHERE company_key = $1`, key, req.Name, req.IsActive)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update the company")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "company not found")
		return
	}
	var name string
	var active bool
	var created time.Time
	if err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT name, is_active, created_at FROM companies WHERE company_key = $1`, key).
		Scan(&name, &active, &created); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the company")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"company": map[string]any{
		"companyKey": key, "name": name, "isActive": active,
		"createdAt": created.In(time.UTC).Format(time.RFC3339),
	}})
}

var _ = errors.Is
