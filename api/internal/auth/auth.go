// Package auth hashes passwords and signs the login tokens.
//
// The token is a normal JWT: three base64url parts, the third is an HMAC-SHA256
// of the first two. It carries the account id, which table the account lives in,
// the token version and the expiry. Nothing else is trusted from it: every
// request reloads the row, so a deactivated user is out on their next request.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Kind says which table the account id belongs to.
const (
	KindUser       = "u"
	KindSuperadmin = "s"
)

type Claims struct {
	Subject      string `json:"sub"`
	Kind         string `json:"kind"`
	TokenVersion int    `json:"tv"`
	ExpiresAt    int64  `json:"exp"`
}

var ErrInvalidToken = errors.New("invalid token")

// HashPassword returns a bcrypt hash. bcrypt ignores anything past 72 bytes, so
// callers reject longer passwords instead of silently truncating them.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// Sign builds a token for one account.
func Sign(secret []byte, claims Claims) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	body := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + sign(secret, body), nil
}

// Parse checks the signature and the expiry and returns the claims.
func Parse(secret []byte, token string) (Claims, error) {
	var claims Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, ErrInvalidToken
	}
	body := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(sign(secret, body)), []byte(parts[2])) {
		return claims, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, ErrInvalidToken
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, ErrInvalidToken
	}
	if time.Now().Unix() >= claims.ExpiresAt {
		return claims, ErrInvalidToken
	}
	return claims, nil
}

func sign(secret []byte, body string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
