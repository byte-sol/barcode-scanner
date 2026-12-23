package api

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
)

// dummyHash is compared against when the username does not exist, so a login
// attempt costs the same whether or not the account is real.
const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

// handleLogin takes a username and a password. The username is unique across the
// whole application, so it alone decides the tenant: no company key is typed.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.loginLimiter.allow(ip) {
		writeError(w, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", "too many login attempts, wait a minute")
		return
	}

	var req loginRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "username and password are required")
		return
	}

	// Company users first.
	var (
		id, fullName, role, companyKey, companyName, hash string
		active                                            bool
	)
	err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT u.id, u.full_name, u.role, u.company_key, c.name, u.password_hash, u.is_active
		   FROM users u JOIN companies c ON c.company_key = u.company_key
		  WHERE u.username = $1`, username).
		Scan(&id, &fullName, &role, &companyKey, &companyName, &hash, &active)
	kind := auth.KindUser
	if errors.Is(err, pgx.ErrNoRows) {
		// Then platform operators.
		err = s.DB.Pool.QueryRow(r.Context(),
			`SELECT id, username, password_hash, is_active FROM superadmins WHERE username = $1`, username).
			Scan(&id, &fullName, &hash, &active)
		kind = auth.KindSuperadmin
		role = "superadmin"
		companyKey, companyName = "", ""
	}
	if err != nil {
		auth.CheckPassword(dummyHash, req.Password)
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "username or password is wrong")
		return
	}
	if !auth.CheckPassword(hash, req.Password) {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "username or password is wrong")
		return
	}
	if !active {
		writeError(w, http.StatusForbidden, "ACCOUNT_DISABLED", "this account is disabled")
		return
	}

	var tokenVersion int
	if kind == auth.KindUser {
		err = s.DB.Pool.QueryRow(r.Context(),
			`UPDATE users SET last_login_at = now() WHERE id = $1 RETURNING token_version`, id).Scan(&tokenVersion)
	} else {
		err = s.DB.Pool.QueryRow(r.Context(),
			`UPDATE superadmins SET last_login_at = now() WHERE id = $1 RETURNING token_version`, id).Scan(&tokenVersion)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not complete the login")
		return
	}

	expiresAt := time.Now().Add(s.Cfg.TokenTTL)
	token, err := auth.Sign(s.Cfg.JWTSecret, auth.Claims{
		Subject:      id,
		Kind:         kind,
		TokenVersion: tokenVersion,
		ExpiresAt:    expiresAt.Unix(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not sign the token")
		return
	}

	writeJSON(w, http.StatusOK, loginResponse{
		Token:     token,
		ExpiresAt: expiresAt.UTC().Format(time.RFC3339),
		User: userJSON{
			ID: id, FullName: fullName, Username: username, Role: role,
			CompanyKey: companyKey, CompanyName: companyName, IsActive: active,
		},
	})
}

// handleMe returns the caller, which is how the frontend decides the screen
// after a reload.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	acct := accountFrom(r)
	user := userJSON{
		ID: acct.ID, FullName: acct.FullName, Username: acct.Username,
		Role: acct.Role, CompanyKey: acct.CompanyKey, IsActive: true,
	}
	if acct.Kind == auth.KindUser {
		if err := s.DB.Pool.QueryRow(r.Context(),
			`SELECT c.name FROM companies c WHERE c.company_key = $1`, acct.CompanyKey).
			Scan(&user.CompanyName); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the company")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// handleChangePassword is someone changing their own password. The current
// password proves it is them, the new one replaces it, and the token version
// moves on, which signs that account out of every other device. The answer
// carries a fresh token so the device that made the change stays signed in.
//
// A wrong current password is a 400, not a 401: a 401 tells the app the session
// is over and signs the person out of the screen they are typing on.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	acct := accountFrom(r)
	if acct.Kind != auth.KindUser {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "a platform account changes its password in the console")
		return
	}
	var req changePasswordRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if req.CurrentPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the current password is required")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password must be at least 8 characters")
		return
	}
	if len(req.NewPassword) > 72 {
		// bcrypt only reads the first 72 bytes; refusing is clearer than truncating.
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password must be at most 72 characters")
		return
	}
	if req.NewPassword == req.CurrentPassword {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the new password is the same as the current one")
		return
	}

	var currentHash string
	if err := s.DB.Pool.QueryRow(r.Context(),
		`SELECT password_hash FROM users WHERE id = $1`, acct.ID).Scan(&currentHash); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the account")
		return
	}
	if !auth.CheckPassword(currentHash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "INVALID_PASSWORD", "the current password is wrong")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not hash the password")
		return
	}
	var tokenVersion int
	if err := s.DB.Pool.QueryRow(r.Context(),
		`UPDATE users SET password_hash = $2, token_version = token_version + 1, updated_at = now()
		  WHERE id = $1 RETURNING token_version`, acct.ID, newHash).Scan(&tokenVersion); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save the password")
		return
	}

	expiresAt := time.Now().Add(s.Cfg.TokenTTL)
	token, err := auth.Sign(s.Cfg.JWTSecret, auth.Claims{
		Subject:      acct.ID,
		Kind:         auth.KindUser,
		TokenVersion: tokenVersion,
		ExpiresAt:    expiresAt.Unix(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not sign the token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":     token,
		"expiresAt": expiresAt.UTC().Format(time.RFC3339),
	})
}

// clientIP is the address the rate limiter counts. The API has no published
// port, so the only thing that can reach it is Caddy, which sets
// X-Forwarded-For; without reading that, every login on the internet would share
// Caddy's address and one busy shop would lock everybody out.
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
		if first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
