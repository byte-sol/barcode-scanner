// Package db opens the connection pool, applies the SQL migrations, and runs
// one function inside a transaction.
package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB wraps the pool so handlers have one thing to call.
type DB struct {
	Pool *pgxpool.Pool
}

func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	// Every connection gets a short lock and statement timeout. A stuck request
	// must not sit on a company's counter row and block the other cashiers.
	cfg.MaxConns = 10
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET lock_timeout = '5s'; SET statement_timeout = '15s'")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{Pool: pool}, nil
}

func (d *DB) Close() { d.Pool.Close() }

// WithTx runs fn inside one transaction: commit when it returns nil, roll back
// on any error. Every write in the API goes through here.
func (d *DB) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after a commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Migrate applies every .sql file in dir once, in file-name order, recording
// each one in schema_migrations.
func (d *DB) Migrate(ctx context.Context, dir string) error {
	_, err := d.Pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT        PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		version := filepath.Base(file)
		var exists bool
		if err := d.Pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sql, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		err = d.WithTx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", version, err)
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// IsUnique reports whether err is a unique violation. pgx exposes the SQLSTATE
// as a *pgconn.PgError, but checking the code keeps this file free of imports
// the handlers would have to repeat.
func IsUnique(err error) bool { return sqlState(err) == "23505" }

// IsForeignKey reports a foreign key violation.
func IsForeignKey(err error) bool { return sqlState(err) == "23503" }

// IsCheck reports a check constraint violation.
func IsCheck(err error) bool { return sqlState(err) == "23514" }

func sqlState(err error) string {
	if err == nil {
		return ""
	}
	if pgErr, ok := err.(interface{ SQLState() string }); ok {
		return pgErr.SQLState()
	}
	return ""
}

// Describe returns the database's own message, which is what the superadmin
// table browser shows when a constraint refuses an edit.
func Describe(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}
