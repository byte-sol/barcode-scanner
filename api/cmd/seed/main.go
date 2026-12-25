// Command seed creates the first superadmin, the one account that cannot be
// created through the API. Run it once after the migrations:
//
//	SUPERADMIN_USERNAME=owner SUPERADMIN_PASSWORD=... go run ./cmd/seed
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/byte-sol/barcode-scanner/api/internal/auth"
	"github.com/byte-sol/barcode-scanner/api/internal/config"
	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	username := strings.ToLower(strings.TrimSpace(os.Getenv("SUPERADMIN_USERNAME")))
	password := os.Getenv("SUPERADMIN_PASSWORD")
	if username == "" || password == "" {
		log.Fatal("SUPERADMIN_USERNAME and SUPERADMIN_PASSWORD are required")
	}
	if len(password) > 72 {
		log.Fatal("SUPERADMIN_PASSWORD must be at most 72 bytes: bcrypt cannot hash past that")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()
	if err := database.Migrate(ctx, cfg.MigrationsDir); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatalf("hash: %v", err)
	}
	var id string
	err = database.Pool.QueryRow(ctx,
		`INSERT INTO superadmins (username, password_hash) VALUES ($1, $2)
		 ON CONFLICT DO NOTHING RETURNING id`, username, hash).Scan(&id)
	if err != nil {
		log.Fatalf("insert: %v", err)
	}
	fmt.Printf("superadmin %s created (%s)\n", username, id)
}
