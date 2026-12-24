// Package config reads the handful of settings the service needs from the
// environment. Nothing else in the program reads os.Getenv.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr           string        // ":8080"
	DatabaseURL    string        // postgres://...
	JWTSecret      []byte        // signs the tokens
	TokenTTL       time.Duration // 30 days
	AllowedOrigins []string      // exact origins allowed by CORS
	MigrationsDir  string        // folder of numbered .sql files
	LoginAttempts  int           // login attempts per minute per IP
	BillToken      string        // the shared X-Bill-Token the billing software sends
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	c := Config{
		Addr:          env("ADDR", ":8080"),
		DatabaseURL:   env("DATABASE_URL", ""),
		JWTSecret:     []byte(env("JWT_SECRET", "")),
		TokenTTL:      30 * 24 * time.Hour,
		MigrationsDir: env("MIGRATIONS_DIR", "migrations"),
		LoginAttempts: atoiDefault(env("LOGIN_ATTEMPTS_PER_MINUTE", "10"), 10),
		// The one shared secret the billing software sends as X-Bill-Token. It
		// is read here so it can be changed without touching the code; the
		// default is the value the shop's software already uses.
		BillToken: env("BILL_TOKEN", "byte_solutions"),
	}
	for _, o := range strings.Split(env("ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required; set it in the .env file or environment")
	}
	if len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("JWT_SECRET must be at least 32 characters; set it in the .env file or environment")
	}
	return c, nil
}

func atoiDefault(s string, fallback int) int {
	n := 0
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n < 1 {
		return fallback
	}
	return n
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
