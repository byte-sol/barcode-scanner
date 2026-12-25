package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// The login form has two fields: a username and a password. The username alone
// resolves the tenant, so the answer carries the company.
func TestLoginTakesAUsernameAndPassword(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")

	status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "password123",
	})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, body)
	}
	user, _ := body["user"].(map[string]any)
	if user["companyKey"] != "SHOP000001" || user["role"] != "user" {
		t.Fatalf("login answer lost the tenant or the role: %v", user)
	}
	if body["expiresAt"] == nil {
		t.Fatal("login answer has no expiresAt")
	}

	// The username is matched case-insensitively, because it is stored lower case.
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "RAVI", "password": "password123",
	}); status != http.StatusOK {
		t.Fatalf("login with upper case username: %d %v", status, body)
	}

	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "wrong-password",
	}); status != http.StatusUnauthorized || errorCode(body) != "INVALID_CREDENTIALS" {
		t.Fatalf("wrong password: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "nobody", "password": "password123",
	}); status != http.StatusUnauthorized || errorCode(body) != "INVALID_CREDENTIALS" {
		t.Fatalf("unknown username: %d %v", status, body)
	}
}

// A superadmin signs in through the same form and comes back without a company.
func TestSuperadminLoginHasNoCompany(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")

	status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "owner", "password": "password123",
	})
	if status != http.StatusOK {
		t.Fatalf("superadmin login: %d %v", status, body)
	}
	user, _ := body["user"].(map[string]any)
	if user["role"] != "superadmin" {
		t.Fatalf("role: %v", user["role"])
	}
	if _, present := user["companyKey"]; present {
		t.Fatalf("a superadmin answer carried a company: %v", user)
	}
}

// Deactivation has to bite on the very next request, not in thirty days: the
// middleware reloads the user row every time.
func TestDeactivatedUserTokenStopsWorking(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	userID := createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	if status, body := call(t, http.MethodGet, "/api/auth/me", token, nil); status != http.StatusOK {
		t.Fatalf("me before deactivation: %d %v", status, body)
	}

	if _, err := testDatabase.Pool.Exec(context.Background(),
		`UPDATE users SET is_active = FALSE WHERE id = $1`, userID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	status, body := call(t, http.MethodGet, "/api/auth/me", token, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("a deactivated user's token still worked: %d %v", status, body)
	}
	// And they cannot sign in again either.
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "password123",
	}); status != http.StatusForbidden || errorCode(body) != "ACCOUNT_DISABLED" {
		t.Fatalf("disabled login: %d %v", status, body)
	}
}

// A password reset bumps token_version, so every token that person holds dies.
func TestPasswordResetRevokesExistingTokens(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "boss", "password123", "admin")
	userID := createUser(t, "SHOP000001", "ravi", "password123", "user")

	adminToken := login(t, "boss", "password123")
	userToken := login(t, "ravi", "password123")

	status, body := call(t, http.MethodPost, "/api/admin/users/"+userID+"/reset-password", adminToken,
		map[string]any{"newPassword": "newpassword456"})
	if status != http.StatusNoContent {
		t.Fatalf("reset password: %d %v", status, body)
	}

	status, body = call(t, http.MethodGet, "/api/auth/me", userToken, nil)
	if status != http.StatusUnauthorized || errorCode(body) != "TOKEN_REVOKED" {
		t.Fatalf("the old token still worked: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "newpassword456",
	}); status != http.StatusOK {
		t.Fatalf("login with the new password: %d %v", status, body)
	}
}

// Someone changes their own password: the old one stops working, the new one
// signs in, and the answer carries a fresh token so the device that made the
// change stays signed in. Every other device is signed out.
func TestUserChangesOwnPassword(t *testing.T) {
	reset(t)
	createCompany(t, "SHOP000001", "Sharma Kirana")
	createUser(t, "SHOP000001", "ravi", "password123", "user")
	token := login(t, "ravi", "password123")

	// A wrong current password is a 400, not a 401: a 401 would sign the person
	// out of the screen they are typing on.
	status, body := call(t, http.MethodPost, "/api/auth/password", token, map[string]any{
		"currentPassword": "not-the-password", "newPassword": "newpassword1",
	})
	if status != http.StatusBadRequest || errorCode(body) != "INVALID_PASSWORD" {
		t.Fatalf("wrong current password: %d %v", status, body)
	}

	// Empty is refused; there is no other length rule. A one-character password
	// is fine, and the same password again is still refused.
	if status, body := call(t, http.MethodPost, "/api/auth/password", token, map[string]any{
		"currentPassword": "password123", "newPassword": "",
	}); status != http.StatusBadRequest || errorCode(body) != "INVALID_PASSWORD" {
		t.Fatalf("an empty new password: %d %v", status, body)
	}

	// The same password again is refused, because nothing would change.
	if status, body := call(t, http.MethodPost, "/api/auth/password", token, map[string]any{
		"currentPassword": "password123", "newPassword": "password123",
	}); status != http.StatusBadRequest || errorCode(body) != "INVALID_PASSWORD" {
		t.Fatalf("the same password: %d %v", status, body)
	}

	status, body = call(t, http.MethodPost, "/api/auth/password", token, map[string]any{
		"currentPassword": "password123", "newPassword": "newpassword1",
	})
	if status != http.StatusOK {
		t.Fatalf("change password: %d %v", status, body)
	}
	fresh, _ := body["token"].(string)
	if fresh == "" {
		t.Fatalf("the answer carries no token: %v", body)
	}

	// The token from before the change is dead; the one in the answer works.
	if status, body := call(t, http.MethodGet, "/api/auth/me", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("the old token still works: %d %v", status, body)
	}
	if status, body := call(t, http.MethodGet, "/api/auth/me", fresh, nil); status != http.StatusOK {
		t.Fatalf("the new token does not work: %d %v", status, body)
	}

	// And the password that is stored is the new one.
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "password123",
	}); status != http.StatusUnauthorized {
		t.Fatalf("the old password still signs in: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "ravi", "password": "newpassword1",
	}); status != http.StatusOK {
		t.Fatalf("the new password does not sign in: %d %v", status, body)
	}
}

// There is no minimum length. Any password is accepted as long as it is not
// empty, and anything past 72 bytes is refused because bcrypt cannot hash it.
func TestPasswordsHaveNoMinimumLength(t *testing.T) {
	reset(t)
	createSuperadmin(t, "owner", "password123")
	owner := login(t, "owner", "password123")

	// A one-character password on a new company's first admin.
	status, body := call(t, http.MethodPost, "/api/superadmin/companies", owner, map[string]any{
		"companyKey": "tiny",
		"name":       "Tiny Shop",
		"admin":      map[string]any{"fullName": "Tiny Admin", "username": "tiny", "password": "x"},
	})
	if status != http.StatusCreated {
		t.Fatalf("a one-character password for the first admin: %d %v", status, body)
	}
	adminToken := login(t, "tiny", "x")

	// The admin adds a user with a one-character password, and that user signs in.
	status, body = call(t, http.MethodPost, "/api/admin/users", adminToken, map[string]any{
		"fullName": "Tiny User", "username": "tinyuser", "password": "y", "role": "user",
	})
	if status != http.StatusCreated {
		t.Fatalf("create user with a one-character password: %d %v", status, body)
	}
	user, _ := body["user"].(map[string]any)
	userID, _ := user["id"].(string)
	login(t, "tinyuser", "y")

	// A reset to one character works too, and signs the old password out.
	if status, body := call(t, http.MethodPost, "/api/admin/users/"+userID+"/reset-password", adminToken, map[string]any{
		"newPassword": "z",
	}); status != http.StatusNoContent {
		t.Fatalf("reset to one character: %d %v", status, body)
	}
	userToken := login(t, "tinyuser", "z")

	// So does changing your own password to one character.
	if status, body := call(t, http.MethodPost, "/api/auth/password", userToken, map[string]any{
		"currentPassword": "z", "newPassword": "q",
	}); status != http.StatusOK {
		t.Fatalf("change to one character: %d %v", status, body)
	}
	userToken = login(t, "tinyuser", "q")

	// Empty is refused at all three doors.
	empty := []struct {
		what string
		run  func() (int, map[string]any)
	}{
		{"create a user", func() (int, map[string]any) {
			return call(t, http.MethodPost, "/api/admin/users", adminToken, map[string]any{
				"fullName": "Nobody", "username": "nobody", "password": "", "role": "user"})
		}},
		{"reset a password", func() (int, map[string]any) {
			return call(t, http.MethodPost, "/api/admin/users/"+userID+"/reset-password", adminToken, map[string]any{"newPassword": ""})
		}},
		{"change my own", func() (int, map[string]any) {
			return call(t, http.MethodPost, "/api/auth/password", userToken, map[string]any{
				"currentPassword": "q", "newPassword": ""})
		}},
	}
	for _, door := range empty {
		if status, body := door.run(); status != http.StatusBadRequest {
			t.Fatalf("%s with an empty password: %d %v", door.what, status, body)
		}
	}

	// 73 bytes is over bcrypt's limit and is refused, with a message that says so.
	long := strings.Repeat("a", 73)
	if status, body := call(t, http.MethodPost, "/api/admin/users", adminToken, map[string]any{
		"fullName": "Long", "username": "longpass", "password": long, "role": "user",
	}); status != http.StatusBadRequest {
		t.Fatalf("a 73-byte password: %d %v", status, body)
	} else if message, _ := body["error"].(map[string]any); message != nil {
		if text, _ := message["message"].(string); !strings.Contains(text, "72") {
			t.Fatalf("the 73-byte refusal does not name the limit: %v", body)
		}
	}
	if status, body := call(t, http.MethodPost, "/api/auth/password", userToken, map[string]any{
		"currentPassword": "q", "newPassword": long,
	}); status != http.StatusBadRequest {
		t.Fatalf("a 73-byte new password: %d %v", status, body)
	}
}
