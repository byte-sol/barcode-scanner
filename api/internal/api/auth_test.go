package api

import (
	"context"
	"net/http"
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

	// Too short is refused, the same rule the admin's reset follows.
	if status, body := call(t, http.MethodPost, "/api/auth/password", token, map[string]any{
		"currentPassword": "password123", "newPassword": "short",
	}); status != http.StatusBadRequest || errorCode(body) != "INVALID_PASSWORD" {
		t.Fatalf("a short new password: %d %v", status, body)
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
