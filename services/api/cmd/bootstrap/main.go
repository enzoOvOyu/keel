package main

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"os"
	"strings"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "bootstrap failed:", e)
		os.Exit(1)
	}
}
func run() error {
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return e
	}
	defer pool.Close()
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(71001)`); e != nil {
		return e
	}
	var complete bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.bootstrap_guard)`).Scan(&complete); e != nil {
		return e
	}
	if complete {
		fmt.Println("bootstrap already completed; credentials unchanged")
		return nil
	}
	name, password := strings.ToLower(os.Getenv("KEEL_BOOTSTRAP_USERNAME")), os.Getenv("KEEL_BOOTSTRAP_PASSWORD")
	if name == "" || len(password) < 12 {
		return fmt.Errorf("bootstrap credentials are required")
	}
	id := uuid.New()
	_, e = tx.Exec(ctx, `INSERT INTO iam.app_user(user_id,username,display_name,email,password_hash,must_change_password) VALUES($1,$2,'Administrator','', $3,true)`, id, name, iam.HashPassword(password))
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND name='Platform Admin' AND scope='platform'`, uuid.New(), id)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO iam.bootstrap_guard DEFAULT VALUES`); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
