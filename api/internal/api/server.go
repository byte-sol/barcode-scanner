// Package api is the HTTP layer: routes, middleware, and one file per area
// (auth, orders, bills, admin, superadmin, table browser).
package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/config"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

type Server struct {
	DB           *db.DB
	Cfg          config.Config
	loginLimiter *rateLimiter
	tables       []tableInfo // whitelist for the superadmin table browser, read from the catalogue at startup
}

func NewServer(database *db.DB, cfg config.Config) *Server {
	return &Server{
		DB:           database,
		Cfg:          cfg,
		loginLimiter: newRateLimiter(cfg.LoginAttempts, time.Minute),
	}
}

// LoadTables reads the table whitelist and column metadata once at startup, so
// the table browser never takes a table or column name from the browser.
func (s *Server) LoadTables(ctx context.Context) error {
	tables, err := loadTableInfo(ctx, s.DB)
	if err != nil {
		return err
	}
	s.tables = tables
	return nil
}

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DB.Pool.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "DB_DOWN", "database is not reachable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/auth/me", s.authed(s.handleMe))
	mux.HandleFunc("POST /api/auth/password", s.authed(s.handleChangePassword))

	mux.HandleFunc("POST /api/orders", s.authed(s.handleCreateOrder))
	// One read route, two callers: a signed-in shop user, or the shop's billing
	// software holding the shared token. The handler decides which.
	mux.HandleFunc("GET /api/orders", s.handleOrdersRead)
	mux.HandleFunc("GET /api/orders/{id}", s.authed(s.handleGetOrder))
	mux.HandleFunc("PUT /api/orders/{id}", s.authed(s.handleUpdateOrder))
	mux.HandleFunc("DELETE /api/orders/{id}", s.authed(s.handleDeleteOrder))
	mux.HandleFunc("PATCH /api/orders/{id}/customer", s.authed(s.handleUpdateCustomer))
	// The shop's billing software names the company and the order number in the
	// body and sends the shared secret as a bearer token, so it needs no login.
	mux.HandleFunc("PUT /api/orders/bill", s.handleSetBillByNumber)
	mux.HandleFunc("PUT /api/orders/{id}/bill", s.authed(s.handleSetBill))

	// The same two operations again, with no token at all, for a billing
	// integration that cannot send a header. Same base URL, /api/public/ in front
	// of the path, and nothing else differs: the company key in the query or the
	// body is what scopes the call. These are the only routes in the service that
	// ask for no credential, and they can be closed again by deleting these two
	// lines.
	mux.HandleFunc("GET /api/public/orders", s.handlePublicBillingOrders)
	mux.HandleFunc("PUT /api/public/orders/bill", s.handlePublicSetBillByNumber)

	mux.HandleFunc("GET /api/admin/orders", s.authed(s.handleAdminOrders))
	mux.HandleFunc("GET /api/admin/users", s.authed(s.handleAdminListUsers))
	mux.HandleFunc("POST /api/admin/users", s.authed(s.handleAdminCreateUser))
	mux.HandleFunc("PATCH /api/admin/users/{id}", s.authed(s.handleAdminUpdateUser))
	mux.HandleFunc("POST /api/admin/users/{id}/reset-password", s.authed(s.handleAdminResetPassword))

	mux.HandleFunc("POST /api/superadmin/companies", s.authed(s.handleCreateCompany))
	mux.HandleFunc("GET /api/superadmin/companies", s.authed(s.handleListCompanies))
	mux.HandleFunc("PATCH /api/superadmin/companies/{key}", s.authed(s.handleUpdateCompany))
	mux.HandleFunc("GET /api/superadmin/tables", s.authed(s.handleListTables))
	mux.HandleFunc("GET /api/superadmin/tables/{table}", s.authed(s.handleBrowseTable))
	mux.HandleFunc("POST /api/superadmin/tables/{table}", s.authed(s.handleInsertRow))
	mux.HandleFunc("PATCH /api/superadmin/tables/{table}", s.authed(s.handleUpdateRow))
	mux.HandleFunc("DELETE /api/superadmin/tables/{table}", s.authed(s.handleDeleteRow))

	// The console's account routes: a platform account can make and repair
	// accounts in any company, and make and repair other platform accounts.
	mux.HandleFunc("POST /api/superadmin/users", s.authed(s.handleSuperadminCreateUser))
	mux.HandleFunc("PATCH /api/superadmin/users/{id}", s.authed(s.handleSuperadminUpdateUser))
	mux.HandleFunc("POST /api/superadmin/users/{id}/reset-password", s.authed(s.handleSuperadminResetUserPassword))
	mux.HandleFunc("POST /api/superadmin/superadmins", s.authed(s.handleSuperadminCreateSuperadmin))
	mux.HandleFunc("PATCH /api/superadmin/superadmins/{id}", s.authed(s.handleSuperadminUpdate))
	mux.HandleFunc("POST /api/superadmin/superadmins/{id}/reset-password", s.authed(s.handleSuperadminResetSuperadminPassword))
	mux.HandleFunc("POST /api/superadmin/orders", s.authed(s.handleSuperadminCreateOrder))

	return s.recoverPanic(s.cors(s.logRequests(mux)))
}

// account is the caller, loaded from the database on every request. Nothing
// about the tenant or the role is taken from the token or the request body.
type account struct {
	ID           string
	Kind         string // auth.KindUser or auth.KindSuperadmin
	CompanyKey   string
	Role         string // admin or user; empty for a superadmin
	FullName     string
	Username     string
	TokenVersion int
}

type contextKey string

const accountKey contextKey = "account"

func accountFrom(r *http.Request) account {
	acct, _ := r.Context().Value(accountKey).(account)
	return acct
}

// authed wraps a handler with token verification and the per-request user load.
func (s *Server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "missing bearer token")
			return
		}
		claims, err := auth.Parse(s.Cfg.JWTSecret, strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "invalid or expired token")
			return
		}
		acct, err := s.loadAccount(r.Context(), claims)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "account no longer exists")
			return
		}
		if acct.TokenVersion != claims.TokenVersion {
			// Password changed or the account was reset: old tokens are dead.
			writeError(w, http.StatusUnauthorized, "TOKEN_REVOKED", "token is no longer valid")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), accountKey, acct)))
	}
}

// loadAccount reads the caller's row. A deactivated account is refused here, so
// deactivation takes effect on the next request, not in thirty days.
func (s *Server) loadAccount(ctx context.Context, claims auth.Claims) (account, error) {
	acct := account{ID: claims.Subject, Kind: claims.Kind}
	if claims.Kind == auth.KindSuperadmin {
		var active bool
		err := s.DB.Pool.QueryRow(ctx,
			`SELECT username, is_active, token_version FROM superadmins WHERE id = $1`,
			claims.Subject).Scan(&acct.Username, &active, &acct.TokenVersion)
		if err != nil {
			return acct, err
		}
		if !active {
			return acct, errors.New("account disabled")
		}
		acct.Role = "superadmin"
		return acct, nil
	}
	var active bool
	err := s.DB.Pool.QueryRow(ctx,
		`SELECT company_key, username, full_name, role, is_active, token_version
		   FROM users WHERE id = $1`,
		claims.Subject).Scan(&acct.CompanyKey, &acct.Username, &acct.FullName, &acct.Role, &active, &acct.TokenVersion)
	if err != nil {
		return acct, err
	}
	if !active {
		return acct, errors.New("account disabled")
	}
	return acct, nil
}

// requireCompany refuses a superadmin on the shop endpoints.
func (s *Server) requireCompany(w http.ResponseWriter, r *http.Request) (account, bool) {
	acct := accountFrom(r)
	if acct.Kind != auth.KindUser {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "this endpoint is for company users")
		return acct, false
	}
	return acct, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (account, bool) {
	acct, ok := s.requireCompany(w, r)
	if !ok {
		return acct, false
	}
	if acct.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin only")
		return acct, false
	}
	return acct, true
}

func (s *Server) requireSuperadmin(w http.ResponseWriter, r *http.Request) (account, bool) {
	acct := accountFrom(r)
	if acct.Kind != auth.KindSuperadmin {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "superadmin only")
		return acct, false
	}
	return acct, true
}

// canSeeOrder decides who may read, edit or delete one order: an admin of the
// order's company, or the user who created it. Everyone else gets 404, so the
// API never tells company A that company B's order exists.
func canSeeOrder(acct account, creatorID string) bool {
	if acct.Role == "admin" {
		return true
	}
	return creatorID == acct.ID
}

func (s *Server) cors(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range s.Cfg.AllowedOrigins {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				writeError(w, http.StatusInternalServerError, "INTERNAL", "something went wrong")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// rateLimiter is a small in-memory limiter for the login endpoint: a fixed
// number of attempts per key (the client IP) per window.
type rateLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	attempts map[string][]time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, attempts: map[string][]time.Time{}}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-l.window)
	kept := l.attempts[key][:0]
	for _, t := range l.attempts[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.attempts[key] = kept
		return false
	}
	l.attempts[key] = append(kept, time.Now())
	return true
}
