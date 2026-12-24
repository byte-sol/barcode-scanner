package api

// The tests run against a real Postgres. Nothing here is mocked: the database
// enforces the tenancy and the constraints, so the tests ask the database.
//
//	TEST_DATABASE_URL=postgres://postgres@127.0.0.1:5432/pos_test go test ./...

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/config"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

var (
	testDatabase *db.DB
	testServer   *Server
	testHTTP     *httptest.Server
)

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "TEST_DATABASE_URL is required, for example postgres://postgres@127.0.0.1:5432/pos_test")
		os.Exit(1)
	}
	ctx := context.Background()
	database, err := db.Open(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	// Start from an empty schema so the migrations run from scratch every time.
	if _, err := database.Pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		fmt.Fprintln(os.Stderr, "reset schema:", err)
		os.Exit(1)
	}
	if err := database.Migrate(ctx, "../../migrations"); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	testDatabase = database
	testServer = NewServer(database, config.Config{
		JWTSecret: []byte("test-secret-that-is-long-enough-for-hs256"),
		TokenTTL:  30 * 24 * time.Hour,
		// The tests all arrive from 127.0.0.1, so the production limit of ten
		// attempts a minute would throttle the suite itself.
		LoginAttempts: 100000,
		BillToken:     "test-bill-token",
	})
	if err := testServer.LoadTables(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "tables:", err)
		os.Exit(1)
	}
	testHTTP = httptest.NewServer(testServer.Handler())

	code := m.Run()
	testHTTP.Close()
	database.Close()
	os.Exit(code)
}

// reset empties every table before each test.
func reset(t *testing.T) {
	t.Helper()
	if _, err := testDatabase.Pool.Exec(context.Background(),
		`TRUNCATE companies, superadmins CASCADE`); err != nil {
		t.Fatalf("reset: %v", err)
	}
}

// createCompany inserts a tenant with its counter row, the way the superadmin
// endpoint does.
func createCompany(t *testing.T, key, name string) {
	t.Helper()
	ctx := context.Background()
	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO companies (company_key, name) VALUES ($1, $2)`, key, name); err != nil {
		t.Fatalf("create company %s: %v", key, err)
	}
	if _, err := testDatabase.Pool.Exec(ctx,
		`INSERT INTO counters (company_key, kind, last_value) VALUES ($1, 'order', 0)`, key); err != nil {
		t.Fatalf("create counter %s: %v", key, err)
	}
}

// createUser adds an account and returns its id.
func createUser(t *testing.T, companyKey, username, password, role string) string {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	var id string
	err = testDatabase.Pool.QueryRow(context.Background(),
		`INSERT INTO users (company_key, username, full_name, password_hash, role)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		companyKey, username, "Test "+username, hash, role).Scan(&id)
	if err != nil {
		t.Fatalf("create user %s: %v", username, err)
	}
	return id
}

func createSuperadmin(t *testing.T, username, password string) string {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	var id string
	err = testDatabase.Pool.QueryRow(context.Background(),
		`INSERT INTO superadmins (username, password_hash) VALUES ($1, $2) RETURNING id`,
		username, hash).Scan(&id)
	if err != nil {
		t.Fatalf("create superadmin: %v", err)
	}
	return id
}

// login signs in over HTTP and returns the token.
func login(t *testing.T, username, password string) string {
	t.Helper()
	status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": username, "password": password,
	})
	if status != http.StatusOK {
		t.Fatalf("login %s: status %d body %v", username, status, body)
	}
	token, _ := body["token"].(string)
	if token == "" {
		t.Fatalf("login %s: no token in %v", username, body)
	}
	return token
}

// call sends one request and decodes the JSON answer.
func call(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	return callAt(t, testHTTP, method, path, token, body)
}

// callWith sends one request with extra headers, for the calls that carry
// something other than a bearer token.
func callWith(t *testing.T, method, path string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	return doJSON(t, testHTTP, method, path, "", headers, body)
}

// callAt is the same against any server, for the tests that build their own.
func callAt(t *testing.T, server *httptest.Server, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	return doJSON(t, server, method, path, token, nil, body)
}

func doJSON(t *testing.T, server *httptest.Server, method, path, token string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, server.URL+path, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	decoded := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("%s %s: body is not JSON: %s", method, path, raw)
		}
	}
	return resp.StatusCode, decoded
}

// errorCode reads error.code out of an error body.
func errorCode(body map[string]any) string {
	detail, _ := body["error"].(map[string]any)
	code, _ := detail["code"].(string)
	return code
}

// orderBody builds a valid create request with one item and a two-line address.
func orderBody(clientRef, barcode string) map[string]any {
	return map[string]any{
		"clientRef": clientRef,
		"customer": map[string]any{
			"name": "Ravi Kumar", "phone": "98765 43210",
			"address1": "12, Model Town", "address2": "Near the bus stand",
		},
		"items": []map[string]any{
			{"barcode": barcode, "quantity": 2, "rate": 50.5},
		},
	}
}

func uuid(seed string) string {
	// A well-formed UUID derived from a readable seed, so the tests can name
	// their clientRefs instead of copying random ones.
	sum := md5.Sum([]byte(seed))
	hex := fmt.Sprintf("%x", sum)
	return hex[0:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:32]
}
